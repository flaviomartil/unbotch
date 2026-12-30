package checks

import (
	"os"
	"strings"
	"testing"
)

// A program that unbotch won't stop, because unbotch runs inside it, gets no command to kill it.
func TestNoKillAdviceForOurParent(t *testing.T) {
	d := &Diagnosis{}
	describeOwner(d, 8080, &owner{pid: os.Getppid(), name: "shell"}, nil)
	if len(d.Advice) > 0 || len(d.Fixes) > 0 || !strings.Contains(strings.Join(d.Checks, " "), "it started unbotch") {
		t.Errorf("%+v", d)
	}
}
