// Package setup is unbotch setup: it reads what a project needs (runtimes and their versions,
// tools like Maven or pnpm, Docker and databases), compares that with what this machine has,
// and installs what's missing through the system's package manager, after showing the exact
// commands and asking. It never runs anything from the project itself.
package setup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/doctor"
	"github.com/pritam-ago/unbotch/internal/learn"
	"github.com/pritam-ago/unbotch/internal/term"
)

// Have is what the machine has of one need.
type Have struct {
	Version string
	Broken  string // installed but not working, from unbotch doctor
	Fix     string // doctor's fix for Broken
	Stopped bool   // a service that's installed but not running
}

// Machine is how setup sees and changes the computer. Tests replace its parts.
type Machine struct {
	OS      string
	Root    bool // running as root (or admin): no sudo needed
	Look    func(string) string
	Run     func(name string, args ...string) (string, error) // to read versions, never to change anything
	Have    func(needs []Need) map[string]Have
	Install func(cmd []string) error // runs one install command, in the open
	Ask     func(q string) term.Answer
	Out     io.Writer
}

// Real is this computer.
func Real() *Machine {
	m := &Machine{OS: runtime.GOOS, Root: os.Geteuid() == 0, Look: checks.Lookable, Out: os.Stdout,
		Run: func(name string, args ...string) (string, error) {
			return checks.Quiet(20*time.Second, nil, name, args...)
		},
		Ask: term.Questions.Confirm}
	m.Have = m.realHave
	m.Install = func(c []string) error {
		fmt.Fprintln(os.Stderr, term.Dim("> "+shellLine(c)))
		cmd := exec.Command(c[0], c[1:]...)
		// Never from inside the project: an install run there could pick up its files.
		cmd.Dir = os.TempDir()
		if h, err := os.UserHomeDir(); err == nil {
			cmd.Dir = h
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
		return cmd.Run()
	}
	return m
}

// realHave asks unbotch doctor about the runtimes, and looks for the rest.
func (m *Machine) realHave(needs []Need) map[string]Have {
	h := map[string]Have{}
	byName := map[string]string{"Node.js": "node", "Python": "python", "Go": "go", "Java": "java", "Docker": "docker", "git": "git"}
	for _, it := range doctor.Check(doctor.Real()).Items {
		k := byName[it.Name]
		switch {
		case it.Name == "pip" || it.Name == "venv":
			if it.Status == doctor.Bad {
				h[it.Name] = Have{Broken: it.Detail, Fix: it.Fix}
			}
		case k == "":
		case it.Status == doctor.OK || it.Status == doctor.Warn && it.Version != "":
			if _, seen := h[k]; !seen {
				h[k] = Have{Version: it.Version}
			}
			if k == "docker" && strings.Contains(it.Detail, "not running") {
				h[k] = Have{Version: it.Version, Stopped: true}
			}
		case it.Status == doctor.Bad && it.Version == "":
			if _, seen := h[k]; !seen {
				h[k] = Have{Broken: it.Detail, Fix: it.Fix}
			}
		}
	}
	for k, t := range toolVersions {
		if p := m.Look(t.cmd); p != "" {
			out, _ := m.Run(p, t.arg)
			v := "?"
			if mm := t.re.FindStringSubmatch(out); mm != nil {
				v = mm[1]
			}
			h[k] = Have{Version: v}
		}
	}
	services := map[string]struct {
		port int
		bins []string
	}{"postgres": {5432, []string{"postgres", "pg_ctl", "psql"}}, "mysql": {3306, []string{"mysqld", "mysql"}},
		"redis": {6379, []string{"redis-server"}}, "mongodb": {27017, []string{"mongod"}}}
	for k, s := range services {
		if checks.Listening(fmt.Sprintf("127.0.0.1:%d", s.port)) {
			h[k] = Have{Version: "running"}
			continue
		}
		for _, b := range s.bins {
			if m.Look(b) != "" {
				h[k] = Have{Stopped: true}
				break
			}
		}
	}
	return h
}

// toolVersions are how to ask each tool its version. Java tools may print a "Picked up
// JAVA_TOOL_OPTIONS" line first, so the version is found by its own words.
var toolVersions = map[string]struct {
	cmd, arg string
	re       *regexp.Regexp
}{
	"maven":  {"mvn", "-v", regexp.MustCompile(`Apache Maven (\d+\.\d+(?:\.\d+)?)`)},
	"gradle": {"gradle", "-v", regexp.MustCompile(`(?m)^Gradle (\d+\.\d+(?:\.\d+)?)`)},
	"rust":   {"cargo", "--version", regexp.MustCompile(`cargo (\d+\.\d+\.\d+)`)},
	"pnpm":   {"pnpm", "--version", regexp.MustCompile(`(?m)^(\d+\.\d+\.\d+)\s*$`)},
	"yarn":   {"yarn", "--version", regexp.MustCompile(`(?m)^(\d+\.\d+\.\d+)\s*$`)},
}

// Manager finds the system's package manager: winget, then scoop, on Windows; Homebrew on
// macOS; apt or dnf on Linux. ok is false when there's none.
func (m *Machine) Manager() (Manager, bool) {
	var try []string
	switch m.OS {
	case "windows":
		try = []string{"winget", "scoop"}
	case "darwin":
		try = []string{"brew"}
	default:
		try = []string{"apt-get", "dnf"}
	}
	for _, t := range try {
		if m.Look(t) != "" {
			g := Manager{Name: strings.TrimSuffix(t, "-get")}
			if g.Name == "apt" || g.Name == "dnf" {
				g.Sudo = !m.Root
			}
			if g.Name == "apt" {
				g.Pre = []string{"apt-get", "update"}
				if g.Sudo {
					g.Pre = append([]string{"sudo"}, g.Pre...)
				}
			}
			return g, true
		}
	}
	return Manager{}, false
}

// Item is one line of setup's checklist.
type Item struct {
	Need   Need
	Have   Have
	State  string // "ok", "missing", "old", "broken", "stopped"
	Step   Step
	Reason string // why the state, in a few words
}

func satisfies(have string, n Need) bool {
	if n.Min == "" {
		return true
	}
	if n.Exact {
		f := strings.Split(n.Min, ".")
		h := strings.Split(strings.TrimPrefix(have, "v"), ".")
		for i := range f {
			if i >= len(h) || atoi(f[i]) != atoi(h[i]) {
				return false
			}
		}
		return true
	}
	return !newer(n.Min, have)
}

// Check compares the needs with the machine and works out how to get each missing one.
func (m *Machine) Check(needs []Need) ([]Item, Manager, bool) {
	have := m.Have(needs)
	mgr, ok := m.Manager()
	var items []Item
	for _, n := range needs {
		h, found := have[n.Key]
		it := Item{Need: n, Have: h}
		switch {
		case found && h.Broken != "":
			it.State, it.Reason = "broken", h.Broken
		case found && h.Stopped && h.Version == "":
			it.State, it.Reason = "stopped", "installed, but not running"
		case found && h.Stopped:
			it.State, it.Reason = "stopped", "installed, but not running"
		case found && h.Version == "running":
			it.State, it.Reason = "ok", "running"
		case found && satisfies(h.Version, n):
			it.State, it.Reason = "ok", "have "+h.Version
		case found && n.Exact && newer(h.Version, n.Min):
			it.State, it.Reason = "other", "have "+h.Version+", it pins "+n.Min
		case found:
			it.State, it.Reason = "old", "have "+h.Version
		default:
			it.State, it.Reason = "missing", "not installed"
		}
		if it.State == "missing" || it.State == "old" || it.State == "other" || it.State == "broken" {
			it.Step = StepFor(n, mgr, m.OS)
			if !ok {
				it.Step = Step{Key: n.Key, Label: it.Step.Label, Manual: noManager(m.OS, n)}
			}
			m.checkCandidate(&it, mgr)
		}
		if it.State == "stopped" {
			it.Step = Step{Key: n.Key, Label: label(n.Key), Manual: startHow(n.Key, m.OS)}
		}
		items = append(items, it)
		if n.Key == "python" && it.State == "ok" {
			for _, k := range []string{"pip", "venv"} {
				if b, bad := have[k]; bad && b.Broken != "" {
					st := Step{Key: k, Label: k, Manual: b.Fix}
					if strings.HasPrefix(b.Fix, "sudo apt install ") && ok && mgr.Name == "apt" {
						st = Step{Key: k, Label: k, Cmds: [][]string{mgr.install(strings.Fields(strings.TrimPrefix(b.Fix, "sudo apt install "))...)}}
					}
					items = append(items, Item{Need: Need{Key: k, From: []string{"Python " + h.Version}}, Have: b, State: "broken", Reason: b.Broken, Step: st})
				}
			}
		}
	}
	return items, mgr, ok
}

// checkCandidate stops an apt or dnf install that would bring a version still too old.
func (m *Machine) checkCandidate(it *Item, mgr Manager) {
	if it.Step.Check == "" || it.Need.Min == "" {
		return
	}
	var out string
	if mgr.Name == "apt" {
		out, _ = m.Run("apt-cache", "policy", it.Step.Check)
	} else {
		out, _ = m.Run("dnf", "info", "-q", it.Step.Check)
	}
	v, found := candidate(mgr.Name, out)
	switch {
	case !found: // maybe only until apt-get update has run: try it, and say what to do if it isn't there
		it.Step.After = fmt.Sprintf("if %s can't find %s, install %s from its own site or with a version manager", mgr.Name, it.Step.Check, it.Step.Label)
	case !satisfies(v, it.Need):
		it.Step.Cmds = nil
		it.Step.Manual = fmt.Sprintf("%s would install %s %s, and this project needs %s: install it with a version manager (like fnm for Node, pyenv for Python) or from its own site", mgr.Name, label(it.Need.Key), v, it.Step.Label[len(label(it.Need.Key))+1:])
	}
}

func noManager(goos string, n Need) string {
	switch goos {
	case "windows":
		return "there's no winget or scoop here. winget comes with App Installer from the Microsoft Store; then run unbotch setup again"
	case "darwin":
		return "there's no Homebrew here. Install it from brew.sh, then run unbotch setup again"
	}
	return "there's no apt-get or dnf here, so install " + label(n.Key) + " with your system's package manager"
}

func startHow(key, goos string) string {
	if key == "docker" {
		if goos == "linux" {
			return "start it: sudo systemctl start docker (or open Docker Desktop)"
		}
		return "start Docker Desktop and wait until it says it's running"
	}
	unit := map[string]string{"postgres": "postgresql", "mysql": "mysql", "redis": "redis-server", "mongodb": "mongod"}[key]
	switch goos {
	case "darwin":
		return "start it: brew services start " + map[string]string{"postgres": "postgresql@16", "mongodb": "mongodb-community", "mysql": "mysql", "redis": "redis"}[key]
	case "windows":
		return "start it from Services (Win+R, services.msc), or run it in Docker"
	}
	return "start it: sudo systemctl start " + unit
}

// Options are setup's flags.
type Options struct {
	Yes, Dry bool
}

// Command is unbotch setup [folder]. It exits 0 when nothing is missing, or everything chosen
// was installed; 1 when something is still missing; 2 for a wrong argument.
func Command(args []string, o Options) int {
	dir := "."
	for _, a := range args {
		switch {
		case a == "-y" || a == "--yes":
			o.Yes = true
		case a == "-n" || a == "--dry-run":
			o.Dry = true
		case a == "--learn":
			learn.On = true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "unknown setup option %s\n\nusage: unbotch setup [folder] [--yes] [--dry-run]\n", a)
			return 2
		default:
			dir = a
		}
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		fmt.Fprintln(os.Stderr, term.Red("unbotch: ")+"no folder called "+dir)
		return 2
	}
	abs, _ := filepath.Abs(dir)
	return Real().Setup(abs, o)
}

// Setup runs the whole of unbotch setup on dir.
func (m *Machine) Setup(dir string, o Options) int {
	paint := func(f func(string) string, s string) string {
		if m.Out == os.Stdout && term.StyledOut() {
			return f(s)
		}
		return s
	}
	w := m.Out
	repos := Repos(dir)
	if len(repos) == 0 {
		fmt.Fprintln(w, "I found no project in "+dir+": no package.json, go.mod, requirements.txt, pom.xml or the like, and no git repositories under it.")
		return 0
	}
	byRepo := map[string][]Need{}
	var needs []Need
	if len(repos) == 1 {
		needs = Scan(repos[0])
		fmt.Fprintln(w, paint(term.Bold, "unbotch setup")+": what "+filepath.Base(repos[0])+" needs, and what this machine has. I only read its files; nothing in it runs.")
	} else {
		var names []string
		for _, r := range repos {
			rel, _ := filepath.Rel(dir, r)
			byRepo[filepath.ToSlash(rel)] = Scan(r)
			names = append(names, filepath.ToSlash(rel))
		}
		needs = Merge(byRepo)
		fmt.Fprintf(w, "%s: %d projects under %s (%s). I only read their files; nothing in them runs.\n", paint(term.Bold, "unbotch setup"), len(repos), dir, listSome(names, 6))
	}
	if len(needs) == 0 {
		fmt.Fprintln(w, "\nI couldn't tell what it needs: there are no runtime or service files I know.")
		return 0
	}
	items, mgr, _ := m.Check(needs)
	fmt.Fprintln(w, paint(term.Dim, "setup is experimental: read the commands before you say yes."))
	fmt.Fprintln(w)
	tint := map[string]func(string) string{"ok": term.Mint, "missing": term.Red, "old": term.Yellow, "broken": term.Red, "stopped": term.Yellow, "other": term.Yellow}
	var said []string
	for _, it := range items {
		name := label(it.Need.Key)
		if it.Need.Min != "" {
			name += " " + it.Need.Min
			if !it.Need.Exact {
				name += "+"
			}
		}
		from := strings.Join(firstFew(it.Need.From, 2), ", ")
		if len(it.Need.Repos) > 1 {
			from = fmt.Sprintf("%d projects: %s", len(it.Need.Repos), listSome(it.Need.Repos, 3))
		}
		fmt.Fprintf(w, "  %s  %-16s %-27s %s\n", paint(tint[it.State], fmt.Sprintf("%-7s", it.State)), name, it.Reason, paint(term.Dim, from))
		said = append(said, name, it.Reason, from)
	}
	var todo, byHand []Item
	for _, it := range items {
		if it.State == "ok" {
			continue
		}
		if len(it.Step.Cmds) > 0 {
			todo = append(todo, it)
		} else if it.Step.Manual != "" {
			byHand = append(byHand, it)
		}
	}
	if len(byHand) > 0 {
		fmt.Fprintln(w, "\n"+paint(term.Bold, "Yours to do:"))
		for _, it := range byHand {
			fmt.Fprintf(w, "  %s: %s\n", label(it.Need.Key), it.Step.Manual)
			said = append(said, it.Step.Manual)
		}
	}
	if len(todo) == 0 {
		fmt.Fprintln(w)
		if len(byHand) == 0 {
			fmt.Fprintln(w, paint(term.Green, "Everything it needs is here.")+" Run it with unbotch, or unbotch up.")
			learn.Block(w, strings.Join(said, "\n"), func(s string) string { return paint(term.Dim, s) })
			return 0
		}
		learn.Block(w, strings.Join(said, "\n"), func(s string) string { return paint(term.Dim, s) })
		return 1
	}
	sudo := false
	fmt.Fprintf(w, "\n%s\n", paint(term.Bold, "To install, with "+mgr.Name+":"))
	var cmds [][]string
	if len(mgr.Pre) > 0 {
		cmds = append(cmds, mgr.Pre)
	}
	for _, it := range todo {
		cmds = append(cmds, it.Step.Cmds...)
	}
	for _, c := range cmds {
		fmt.Fprintln(w, "  "+shellLine(c))
		sudo = sudo || c[0] == "sudo"
	}
	for _, it := range todo {
		if it.Step.After != "" {
			fmt.Fprintf(w, "  %s\n", paint(term.Dim, "then, for "+label(it.Need.Key)+": "+it.Step.After))
		}
	}
	if sudo {
		fmt.Fprintln(w, paint(term.Yellow, "These use sudo to install for the whole system, so it may ask for your password."))
	}
	if mgr.Name == "winget" {
		fmt.Fprintln(w, paint(term.Dim, "winget may show its own agreement or a Windows prompt to allow the install: those are yours to answer."))
	}
	learn.Block(w, strings.Join(said, "\n"), func(s string) string { return paint(term.Dim, s) })
	if o.Dry {
		fmt.Fprintln(w, "\n"+paint(term.Dim, "Dry run: nothing was installed. Run unbotch setup without --dry-run to install."))
		return 1
	}
	chosen := todo
	if o.Yes && sudo { // the commands were worked out from the project's files, and change the whole system
		fmt.Fprintln(w, paint(term.Dim, "--yes doesn't answer for sudo, so this is asked."))
	}
	if !o.Yes || sudo {
		switch m.Ask(fmt.Sprintf("Run these %d commands?", len(cmds))) {
		case term.NoOne:
			noOne := "Nothing installed: there's no one to ask. Run unbotch setup in a terminal, or with --yes."
			if sudo {
				noOne = "Nothing installed: there's no one to ask, and sudo is always asked about. Run the commands above yourself, or unbotch setup in a terminal."
			}
			fmt.Fprintln(w, paint(term.Dim, noOne))
			return 1
		case term.No:
			chosen = nil
			if len(todo) > 1 {
				for _, it := range todo {
					if m.Ask("Install "+label(it.Need.Key)+"?") == term.Yes {
						chosen = append(chosen, it)
					}
				}
			}
			if len(chosen) == 0 {
				fmt.Fprintln(w, "Nothing installed.")
				return 1
			}
		}
	}
	failed := 0
	if len(mgr.Pre) > 0 {
		if err := m.Install(mgr.Pre); err != nil {
			fmt.Fprintln(w, paint(term.Yellow, "warn: ")+shellLine(mgr.Pre)+" failed ("+err.Error()+"); trying the installs anyway")
		}
	}
	for _, it := range chosen {
		for _, c := range it.Step.Cmds {
			if err := m.Install(c); err != nil {
				fmt.Fprintln(w, paint(term.Red, "failed: ")+label(it.Need.Key)+": "+shellLine(c)+": "+errText(err))
				failed++
				break
			}
		}
	}
	missing := len(todo) - len(chosen) + failed + len(byHand)
	fmt.Fprintln(w)
	if failed == 0 {
		fmt.Fprintf(w, "%s Open a new terminal, so it finds what was just installed.\n", paint(term.Green, fmt.Sprintf("Installed %d.", len(chosen))))
	}
	if missing > 0 {
		fmt.Fprintf(w, "%d still to do. Run unbotch setup again to check.\n", missing)
		return 1
	}
	return 0
}

func errText(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return fmt.Sprintf("exit %d", ee.ExitCode())
	}
	return err.Error()
}

func firstFew(s []string, n int) []string {
	if len(s) > n {
		return append(append([]string(nil), s[:n]...), fmt.Sprintf("+%d more", len(s)-n))
	}
	return s
}

func listSome(s []string, n int) string { return strings.Join(firstFew(s, n), ", ") }
