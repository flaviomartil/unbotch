package services

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// unbotch services on containers labelled as unbotch's: listed, stopped by a part of the name,
// started again, and one it didn't make is never touched.
func TestRealServicesCommand(t *testing.T) {
	realDocker(t)
	name := "unbotch-cmdtest-memcached"
	t.Cleanup(func() {
		exec.Command("docker", "rm", "-f", name, "unbotch-cmdtest-other").Run()
	})
	if out, err := exec.Command("docker", "run", "-d", "--name", name, "--label", "made-by=unbotch", "memcached:1").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	exec.Command("docker", "run", "-d", "--name", "unbotch-cmdtest-other", "memcached:1").Run() // not labelled
	out := captureStdout(t, func() {
		if c := ServicesCommand(nil); c != 0 {
			t.Errorf("list: exit %d", c)
		}
	})
	if !strings.Contains(out, name) || strings.Contains(out, "unbotch-cmdtest-other") {
		t.Errorf("lists only what unbotch made:\n%s", out)
	}
	testkit.CaptureStderr(t, func() {
		if c := ServicesCommand([]string{"stop", "cmdtest-memcached"}); c != 0 {
			t.Errorf("stop: exit %d", c)
		}
	})
	if st := inspectState(name); !strings.HasPrefix(st, "exited") {
		t.Errorf("stopped, not removed: %q", st)
	}
	if st := inspectState("unbotch-cmdtest-other"); !strings.HasPrefix(st, "running") {
		t.Errorf("one it didn't make is left alone: %q", st)
	}
	testkit.CaptureStderr(t, func() { ServicesCommand([]string{"start", name}) })
	if st := inspectState(name); !strings.HasPrefix(st, "running") {
		t.Errorf("started again: %q", st)
	}
}

// captureStdout returns what fn prints on stdout: the list goes there, for scripts.
func captureStdout(t *testing.T, fn func()) string {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()
	defer func() { os.Stdout = old }()
	fn()
	os.Stdout = old
	w.Close()
	return <-done
}
