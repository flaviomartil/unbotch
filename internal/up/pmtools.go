package up

import (
	"bytes"
	"errors"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

// nodeVersionNow is this machine's Node version; tests replace it.
var nodeVersionNow = rules.NodeVersion

// progressEvery is how often a long step says it's still running.
var progressEvery = 30 * time.Second

// stepBuf keeps a step's output as it comes, for its last line while it runs.
type stepBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *stepBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *stepBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// lastLine is the latest line with something on it, progress bars included (\r), short.
func (s *stepBuf) lastLine() string {
	lines := regexp.MustCompile(`[\r\n]+`).Split(checks.Ansi.ReplaceAllString(s.String(), ""), -1)
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			if len(l) > 100 {
				l = l[:100] + "..."
			}
			return l
		}
	}
	return ""
}

// stepOutAs runs one of a part's commands in its folder, and gives its output. Its output is
// only shown if it fails; while it runs long, it says so every progressEvery under label, with
// how long and its latest line.
func stepOutAs(p *plan.UpPart, label, cmd string) (string, error) {
	return stepWithin(p, label, cmd, 0)
}

// testLimit is how long a part's tests may hold it back. They never decide whether it runs.
var testLimit = time.Minute

var errTooLong = errors.New("it took too long")

// stepWithin is stepOutAs with a limit: past it the command is stopped, with errTooLong. 0 is none.
func stepWithin(p *plan.UpPart, label, cmd string, limit time.Duration) (string, error) {
	c := shellCmd(cmd)
	c.Dir = p.Dir
	c.Env = append(os.Environ(), p.Env...)
	var buf stepBuf
	c.Stdout, c.Stderr = &buf, &buf
	if err := c.Start(); err != nil {
		return "", err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	start := time.Now()
	tick := time.NewTicker(progressEvery)
	defer tick.Stop()
	var err error
	var over <-chan time.Time
	if limit > 0 {
		over = time.After(limit)
	}
wait:
	for {
		select {
		case err = <-done:
			break wait
		case <-over:
			checks.StopTree(c.Process.Pid)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
			}
			return buf.String(), errTooLong
		case <-tick.C:
			if label != "" {
				msg := "still running (" + time.Since(start).Round(time.Second).String() + ")"
				if l := buf.lastLine(); l != "" {
					msg += ": " + l
				}
				plan.UpSay(p, label, term.Dim(msg))
			}
		}
	}
	out := buf.String()
	if err != nil {
		lines := strings.Split(strings.TrimRight(strings.ReplaceAll(out, "\r\n", "\n"), "\n"), "\n")
		if len(lines) > 15 {
			lines = lines[len(lines)-15:]
		}
		for _, l := range lines {
			term.Say(term.Dim(p.Name+" | ") + l)
		}
	}
	return out, err
}

// stepFailed says why a step of p after the install failed, from its output: the same cause
// an earlier step found, said as that, or its own. It says whether it knew why; when it
// didn't, it says nothing, and the caller says "failed".
func stepFailed(p *plan.UpPart, label, out string) bool {
	cmd := map[string]string{"build": p.Build, "test": p.Test}[label]
	f := rules.InstallWhy(out, cmd)
	switch {
	case f == nil:
		return explainStep(p, label, cmd, out)
	case checks.Contains(p.Found, f.Cause):
		plan.UpSay(p, label, term.Red("failed: ")+"the same cause the install found: "+f.Cause)
	default:
		p.Found = append(p.Found, f.Cause)
		plan.UpSay(p, label, term.Red("failed: ")+f.Cause)
		for _, c := range f.Checks {
			plan.UpSay(p, label, term.Dim("  "+c))
		}
		for _, a := range f.Advice {
			plan.UpSay(p, label, term.Dim("  "+a))
		}
	}
	return true
}
