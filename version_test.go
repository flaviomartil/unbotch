package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Piped, unbotch -v prints what it always has: no Caddy, no colour codes.
func TestVersionPiped(t *testing.T) {
	out, err := exec.Command(testkit.Bin(), "-v").Output()
	if err != nil || strings.TrimSpace(string(out)) != "unbotch "+version {
		t.Errorf("%q %v", out, err)
	}
	help, _ := exec.Command(testkit.Bin(), "-h").Output()
	if string(help) != usage {
		t.Errorf("piped help changed:\n%s", help)
	}
}

// A bare unbotch in a folder with nothing to run shows the help on stdout and exits 0
// (winget's validator runs it like that). Real misuse still exits 2.
func TestBareInEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	c := exec.Command(testkit.Bin())
	c.Dir = dir
	var stderr strings.Builder
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil || !strings.HasSuffix(string(out), usage) || stderr.Len() != 0 {
		t.Errorf("bare unbotch: %v\nstdout:\n%s\nstderr:\n%s", err, out, stderr.String())
	}
	for _, args := range [][]string{{"--bogus"}, {"-n"}, {"PORT=3000"}, {"nosuch.py"}, {"port", "abc"}, {"report", "--bogus"}} {
		c := exec.Command(testkit.Bin(), args...)
		c.Dir = dir
		if b, _ := c.CombinedOutput(); c.ProcessState.ExitCode() != 2 {
			t.Errorf("unbotch %v: exit %d, want 2:\n%s", args, c.ProcessState.ExitCode(), b)
		}
	}
}
