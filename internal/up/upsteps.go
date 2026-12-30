package up

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

// shellCmd runs a RUN.md command line, which may use && and quotes, through the system's shell.
func shellCmd(cmd string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/c", cmd)
	}
	return exec.Command("sh", "-c", cmd)
}

// stepCmd runs one of a part's commands in its folder. Its output is only shown if it fails.
func stepCmd(p *plan.UpPart, cmd string) error {
	_, err := stepOut(p, cmd)
	return err
}

// stepOut runs a step like stepCmd, and gives its output too.
func stepOut(p *plan.UpPart, cmd string) (string, error) { return stepOutAs(p, "", cmd) }

// marker is a file in the config folder that remembers something about a part: when it was
// last installed, or that a setup step was done. Never in the project.
func marker(p *plan.UpPart, what string) string {
	return filepath.Join(plan.ConfigDir(), "state", plan.PlanHash(plan.TrustKey(p.Dir) + "|" + what)[:24])
}

func mark(p *plan.UpPart, what string) {
	os.MkdirAll(filepath.Join(plan.ConfigDir(), "state"), 0o700)
	os.WriteFile(marker(p, what), []byte(plan.TrustKey(p.Dir)+"\n"+what+"\n"), 0o600)
}

// lockFile is the file whose change means the dependencies changed.
func lockFile(p *plan.UpPart) string {
	names := []string{"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb", "package.json"}
	switch p.Kind {
	case "go":
		names = []string{"go.sum", "go.mod"}
	case "ruby":
		names = []string{"Gemfile.lock", "Gemfile"}
	case "dotnet":
		names = []string{"packages.lock.json"}
		fs, _ := filepath.Glob(filepath.Join(p.Dir, "*.*proj"))
		for _, f := range fs {
			names = append(names, filepath.Base(f))
		}
	case "php":
		names = []string{"composer.lock", "composer.json"}
	case "elixir":
		names = []string{"mix.lock", "mix.exs"}
	case "dart":
		names = []string{"pubspec.lock", "pubspec.yaml"}
	case "clojure":
		names = []string{"project.clj", "deps.edn"}
	case "perl":
		names = []string{"cpanfile.snapshot", "cpanfile", "Makefile.PL"}
	case "r":
		names = []string{"renv.lock"}
	case "python":
		names = []string{"uv.lock", "poetry.lock", "Pipfile.lock", "Pipfile", "pyproject.toml", "setup.py"}
		if _, f, ok := strings.Cut(p.Install, "-r "); ok { // pip install -r requirements/dev.txt
			names = append([]string{strings.Fields(f + " x")[0]}, names...)
		}
	}
	for _, n := range names {
		if f := filepath.Join(p.Dir, n); checks.Exists(f) {
			return f
		}
	}
	return ""
}

// needsInstall: only when the lock file is newer than the last install, or nothing is installed.
func needsInstall(p *plan.UpPart) (bool, string) {
	if p.Kind == "node" && !checks.Exists(filepath.Join(p.Dir, "node_modules")) {
		return true, "node_modules is missing"
	}
	if p.Kind == "php" && !checks.Exists(filepath.Join(p.Dir, "vendor")) {
		return true, "vendor is missing"
	}
	if p.Kind == "elixir" && !checks.Exists(filepath.Join(p.Dir, "deps")) {
		return true, "deps is missing"
	}
	if p.Venv != "" && !checks.Exists(filepath.Join(p.Venv, "pyvenv.cfg")) {
		return true, "there's no virtual environment yet"
	}
	m, err := os.Stat(marker(p, "install"))
	if err != nil {
		return true, "not installed by unbotch up yet"
	}
	if lock := lockFile(p); lock != "" {
		if st, err := os.Stat(lock); err == nil && st.ModTime().After(m.ModTime()) {
			return true, filepath.Base(lock) + " changed since the last install"
		}
	}
	return false, "up to date"
}

// preparePart installs, runs setup steps, builds and tests a part. It returns false when the
// part can't run: the install or the build failed. A failing setup step or test only warns.
func preparePart(p *plan.UpPart) bool {
	if p.Install != "" {
		if need, why := needsInstall(p); !need {
			plan.UpSay(p, "install", term.Dim(why))
		} else {
			if !makeVenv(p) {
				return false
			}
			plan.UpSay(p, "install", p.Install+term.Dim("  ("+why+")"))
			if out, err := stepOutAs(p, "install", p.Install); err != nil && !installAgain(p, out) {
				plan.UpSay(p, "install", term.Red("failed, so it won't run"))
				return false
			}
			mark(p, "install")
		}
	}
	var waiting []string
	for _, s := range p.Setup {
		if !checks.Exists(marker(p, "setup "+s)) {
			waiting = append(waiting, s)
		}
	}
	all := setupAll(p, waiting)
	for _, s := range waiting {
		if !all && term.Questions.Confirm(p.Name+": run the one-time setup step "+s+"?") != term.Yes {
			plan.UpSay(p, "setup", term.Yellow("skipped: ")+s)
			continue
		}
		plan.UpSay(p, "setup", s)
		if stepCmd(p, s) != nil {
			// A one-time step is asked, and may be skipped: failing, it doesn't stop the part
			// either. It's asked again next time.
			plan.UpSay(p, "setup", term.Yellow("failed")+": it runs anyway; this step is asked again next time")
			continue
		}
		mark(p, "setup "+s)
	}
	if p.Build != "" {
		plan.UpSay(p, "build", p.Build)
		if out, err := stepOutAs(p, "build", p.Build); err != nil {
			if stepFailed(p, "build", out) {
				plan.UpSay(p, "build", term.Red("so it won't run"))
			} else {
				plan.UpSay(p, "build", term.Red("failed, so it won't run"))
			}
			return false
		}
	}
	if p.Test != "" {
		start := time.Now()
		if out, err := stepWithin(p, "test", p.Test, testLimit); errors.Is(err, errTooLong) {
			plan.UpSay(p, "test", term.Yellow("stopped after "+testLimit.String())+": the app doesn't wait for them. To run them all: "+p.Test)
		} else if err != nil {
			if stepFailed(p, "test", out) {
				plan.UpSay(p, "test", term.Yellow("it runs anyway"))
			} else {
				plan.UpSay(p, "test", term.Yellow("failed")+": it runs anyway")
			}
		} else {
			plan.UpSay(p, "test", "passed"+term.Dim("  ("+time.Since(start).Round(100*time.Millisecond).String()+")"))
		}
	}
	return true
}

// installAgain explains a failed install, and asks to take the manager's own way past it, with
// what it risks. It says whether the part's packages are installed now.
func installAgain(p *plan.UpPart, out string) bool {
	f := rules.InstallWhy(out, p.Install)
	if f == nil {
		return false
	}
	p.Found = append(p.Found, f.Cause)
	plan.UpSay(p, "install", term.Yellow("failed: ")+f.Cause)
	for _, c := range f.Checks {
		plan.UpSay(p, "install", term.Dim("  "+c))
	}
	for _, a := range f.Advice {
		plan.UpSay(p, "install", term.Dim("  "+a))
	}
	if f.Way == "" || term.Questions.Confirm(fmt.Sprintf("%s: install again with %s? It risks this: %s", p.Name, f.Way, f.Risk)) != term.Yes {
		return false
	}
	plan.UpSay(p, "install", f.Way)
	_, err := stepOutAs(p, "install", f.Way)
	return err == nil
}
