package plan

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/learn"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// In unbotch up, a new word is explained right under the line that used it, once.
func TestUpSayLearn(t *testing.T) {
	learn.Reset()
	learn.On = true
	defer func() { learn.On = false }()
	p := &UpPart{Part: &Part{Name: "api"}}
	out := testkit.CaptureStderr(t, func() {
		UpSay(p, "ready", "listening on port 3000")
		UpSay(p, "ready", "listening on port 3001")
	})
	if strings.Count(out, "port: a number") != 1 || !strings.Contains(out, "listening on port 3000\n             port: a number") {
		t.Errorf("up's notes:\n%s", out)
	}
	learn.On = false
	if out := testkit.CaptureStderr(t, func() { UpSay(p, "check", "PATH has no go") }); strings.Contains(out, "PATH:") {
		t.Errorf("a note without beginner mode:\n%s", out)
	}
}
