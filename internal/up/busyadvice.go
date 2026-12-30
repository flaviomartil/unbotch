package up

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// busyAdvice says what the user can do about a busy port that nothing was done about: how to
// free it, and which line of .env moves the part, with the parts that would need to follow.
func busyAdvice(p *plan.UpPart, all []*plan.UpPart, port int, main bool, d *checks.Diagnosis) {
	for _, a := range d.Advice {
		plan.UpSay(p, "fix", a)
	}
	if !main || checks.ParseEnvFile(filepath.Join(p.Dir, ".env"))["PORT"] != strconv.Itoa(port) {
		return
	}
	plan.UpSay(p, "fix", "or change PORT in "+filepath.ToSlash(filepath.Join(p.Folder, ".env")))
	for _, m := range pointsAt(p, all, port) {
		plan.UpSay(p, "fix", fmt.Sprintf("%s points at port %d, so change it there too", m, port))
	}
}
