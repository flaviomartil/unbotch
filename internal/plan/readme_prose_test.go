package plan

import (
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// A README shows what a command prints as well as commands. From 3YOURMIND/django-migration-linter,
// 2026-12-30: "Valid migrations: 4/8" was planned as a setup step.
func TestReadmeOutputIsNotSetup(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"manage.py": "", "requirements.txt": "django\n",
		"README.md": "```\n$ python manage.py lintmigrations\n\n(app_add_not_null_column, 0002)... ERR\nValid migrations: 4/8\n*** Summary ***\n```\n"})
	for _, p := range ScanProject(root).Parts {
		for _, s := range p.Setup {
			if s == "Valid migrations: 4/8" {
				t.Errorf("a line of output is a setup step: %q", p.Setup)
			}
		}
	}
}
