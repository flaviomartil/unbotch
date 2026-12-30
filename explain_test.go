package main

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/explain"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Every error the break test replays is real error text from a real issue. Pasted into
// unbotch explain with no program around it, each one with an error page (one unbotch fixed or
// explained in the scored run) must still be recognised, say a word a correct explanation has,
// and link to its own page.
func TestExplainReplayedErrors(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	n := 0
	for _, c := range breakCases(t) {
		js := c.files["app.js"]
		if c.real || !strings.HasPrefix(js, "process.stderr.write(") {
			continue
		}
		q := strings.TrimSuffix(strings.TrimPrefix(js, "process.stderr.write("), ")\nprocess.exit(1)\n")
		text, err := strconv.Unquote(q)
		if err != nil {
			t.Fatalf("problem %d: %v", c.n, err)
		}
		r := explain.Explain(text)
		if !hasPage(c.n) {
			continue // unbotch doesn't claim to know this one: the break test scores it
		}
		n++
		var b bytes.Buffer
		explain.Print(&b, r, false)
		out := strings.ToLower(b.String())
		if !r.Known {
			t.Errorf("problem %d isn't recognised:\n%s\n%s", c.n, text, out)
			continue
		}
		ok := false
		for _, w := range c.want {
			ok = ok || strings.Contains(out, strings.ToLower(w))
		}
		if !ok {
			t.Errorf("problem %d: the explanation has none of %q:\n%s", c.n, c.want, out)
		}
		if r.Page == nil || r.Page.Num() != c.n {
			got := 0
			if r.Page != nil {
				got = r.Page.Num()
			}
			t.Errorf("problem %d links to page %d, not its own", c.n, got)
		}
	}
	if n < 25 {
		t.Fatalf("only %d replayed errors found: has replay() changed?", n)
	}
}

func hasPage(n int) bool {
	for _, p := range explain.Pages() {
		if p == n {
			return true
		}
	}
	return false
}
