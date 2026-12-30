package up

import (
	"fmt"
	"os"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/explain"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

// explainStep says why a build or test failed, from the rules a failed run gets, asked in the
// folder where the step did its work. It says whether they knew.
func explainStep(p *plan.UpPart, label, cmd, out string) bool {
	wd, err := os.Getwd()
	in := plan.StepFolder(p.Dir, cmd)
	if err != nil || os.Chdir(in) != nil { // nothing else runs yet
		return false
	}
	defer os.Chdir(wd)
	d := explain.Explain(out).Diagnosis
	if d == nil {
		return false
	}
	p.Found = append(p.Found, d.Cause)
	plan.UpSay(p, label, term.Red("failed: ")+d.Cause)
	if rel := rules.RelSlash(p.Dir, in); rel != "." {
		plan.UpSay(p, label, term.Dim("  in "+rel))
	}
	if d.File != "" && checks.Exists(d.File) {
		plan.UpSay(p, label, term.Dim(fmt.Sprintf("  %s:%d", d.File, d.Line)))
	}
	for _, c := range d.Checks {
		plan.UpSay(p, label, term.Dim("  checked  "+c))
	}
	for _, a := range d.Advice {
		plan.UpSay(p, label, "  try      "+a)
	}
	for _, f := range d.Fixes {
		plan.UpSay(p, label, "  try      unbotch "+cmd+", which can do this: "+f.Desc)
	}
	return true
}
