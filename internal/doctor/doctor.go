// Package doctor checks the machine itself, with no project needed: the runtimes and tools a
// project usually wants, the PATH problems that hide them, and the ports dev servers fight over.
// It only looks. It never installs, starts, stops or changes anything.
package doctor

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/learn"
	"github.com/pritam-ago/unbotch/internal/services"
	"github.com/pritam-ago/unbotch/internal/term"
)

// Status says how an item stands. Only Bad makes doctor exit non-zero: a tool that is missing
// may simply not be needed here, and a busy port is often your own dev server.
type Status string

const (
	OK      Status = "ok"
	Warn    Status = "warn"    // works, but likely to trip someone up
	Bad     Status = "bad"     // installed, but broken
	Missing Status = "missing" // not installed, which is fine if you don't need it
	Free    Status = "free"    // a port nothing holds
	InUse   Status = "in use"  // a port something holds
)

// Item is one thing doctor looked at.
type Item struct {
	Group   string `json:"group"` // "tools", "path" or "ports"
	Name    string `json:"name"`
	Status  Status `json:"status"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Fix     string `json:"fix,omitempty"`
	Port    int    `json:"port,omitempty"`
}

// Report is everything doctor found.
type Report struct {
	OS       string `json:"os"`
	Items    []Item `json:"items"`
	Problems int    `json:"problems"`
	Warnings int    `json:"warnings"`
}

// Machine is how doctor sees the computer. Tests replace its parts with real tools' recorded output.
type Machine struct {
	OS         string
	Look       func(name string) string // the full path of a command on PATH, or ""
	Run        func(name string, args ...string) (string, error)
	Env        func(key string) string
	Glob       func(pattern string) []string
	Home       string
	DockerDown func() string // "" when Docker answers, else why not
	Port       func(port int) (free bool, cause string, facts []string)
}

// Real is this computer.
func Real() *Machine {
	home, _ := os.UserHomeDir()
	return &Machine{
		OS:   runtime.GOOS,
		Look: checks.Lookable,
		Run: func(name string, args ...string) (string, error) {
			return checks.Quiet(10*time.Second, nil, name, args...)
		},
		Env: os.Getenv,
		Glob: func(p string) []string {
			m, _ := filepath.Glob(p)
			return m
		},
		Home:       home,
		DockerDown: services.DockerDown,
		Port: func(port int) (bool, string, []string) {
			if checks.BindErr(port) == nil {
				return true, "", nil
			}
			d := checks.ExplainPort(port, nil)
			if d.Ok {
				return true, "", nil
			}
			return false, d.Cause, d.Checks
		},
	}
}

// Ports dev servers and databases most often want.
var Ports = []int{3000, 5173, 5432, 8000, 8080}

// Check looks at everything, each group at once, and keeps the order fixed.
func Check(m *Machine) Report {
	groups := []func(*Machine) []Item{gitItems, nodeItems, pythonItems, javaItems, goItems, dockerItems, pathItems, portItems}
	found := make([][]Item, len(groups))
	var wg sync.WaitGroup
	for i, g := range groups {
		wg.Add(1)
		go func(i int, g func(*Machine) []Item) {
			defer wg.Done()
			found[i] = g(m)
		}(i, g)
	}
	wg.Wait()
	r := Report{OS: m.OS, Items: []Item{}}
	for _, f := range found {
		r.Items = append(r.Items, f...)
	}
	for _, it := range r.Items {
		switch it.Status {
		case Bad:
			r.Problems++
		case Warn, InUse:
			r.Warnings++
		}
	}
	return r
}

// Command is unbotch doctor. It exits 1 when something installed is broken.
func Command(args []string) int {
	asJSON := false
	for _, a := range args {
		switch a {
		case "--json":
			asJSON = true
		case "--learn":
			learn.On = true
		default:
			fmt.Fprintf(os.Stderr, "unknown doctor option %s\n\nusage: unbotch doctor [--json] [--learn]\n", a)
			return 2
		}
	}
	r := Check(Real())
	if asJSON {
		WriteJSON(os.Stdout, r)
	} else {
		Print(os.Stdout, r, term.StyledOut())
	}
	if r.Problems > 0 {
		return 1
	}
	return 0
}

func WriteJSON(w io.Writer, r Report) {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	e.Encode(r)
}

// Print writes the report for people: one line per item, its fix under it.
func Print(w io.Writer, r Report, colour bool) {
	paint := func(f func(string) string, s string) string {
		if colour {
			return f(s)
		}
		return s
	}
	label := map[Status]string{OK: "ok", Warn: "warn", Bad: "problem", Missing: "-", Free: "free", InUse: "in use"}
	tint := map[Status]func(string) string{OK: term.Mint, Warn: term.Yellow, Bad: term.Red, Missing: term.Dim, Free: term.Mint, InUse: term.Yellow}
	fmt.Fprintln(w, paint(term.Bold, "unbotch doctor")+paint(term.Dim, ": this machine, no project needed. I only look, I change nothing."))
	titles := map[string]string{"tools": "Tools", "path": "PATH", "ports": "Ports"}
	group := ""
	var text []string
	var free []string
	flushFree := func() {
		if len(free) > 0 {
			fmt.Fprintf(w, "  %s  %s\n", paint(term.Mint, pad("free", 8)), strings.Join(free, " "))
			free = nil
		}
	}
	for _, it := range r.Items {
		if it.Group != group {
			flushFree()
			group = it.Group
			fmt.Fprintln(w, "\n"+paint(term.Bold, titles[group]))
			text = append(text, titles[group])
		}
		if it.Status == Free {
			free = append(free, fmt.Sprint(it.Port))
			continue
		}
		line := "  " + paint(tint[it.Status], pad(label[it.Status], 8)) + "  "
		switch group {
		case "tools":
			line += pad(it.Name, 8) + "  "
			if it.Version != "" {
				line += pad(it.Version, 9) + " "
			}
			line += it.Detail
		case "ports":
			line += fmt.Sprintf("%-5d  %s", it.Port, it.Detail)
		default:
			line += it.Detail
		}
		fmt.Fprintln(w, strings.TrimRight(line, " "))
		if it.Fix != "" {
			fmt.Fprintln(w, "            "+paint(term.Accent, "fix: "+it.Fix))
		}
		text = append(text, it.Name, it.Detail, it.Fix)
	}
	flushFree()
	fmt.Fprintln(w)
	switch {
	case r.Problems == 0 && r.Warnings == 0:
		fmt.Fprintln(w, paint(term.Green, "All good.")+" Nothing installed is broken.")
	case r.Problems == 0:
		fmt.Fprintf(w, "%s Nothing installed is broken, but %s.\n", paint(term.Green, "Mostly good."), plural(r.Warnings, "thing is worth a look", "things are worth a look"))
	default:
		fmt.Fprintf(w, "%s", paint(term.Red, plural(r.Problems, "problem", "problems")))
		if r.Warnings > 0 {
			fmt.Fprintf(w, " and %s", plural(r.Warnings, "warning", "warnings"))
		}
		fmt.Fprintln(w, ". Each has its fix under it.")
	}
	learn.Block(w, strings.Join(text, "\n"), func(s string) string { return paint(term.Dim, s) })
}

func pad(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// ---- helpers ----

func (m *Machine) exe(name string) string {
	if m.OS == "windows" && !strings.Contains(m.base(name), ".") {
		return name + ".exe"
	}
	return name
}

// Paths are the machine's, not this program's: tests check Windows from Linux.
func (m *Machine) sep() string {
	if m.OS == "windows" {
		return `\`
	}
	return "/"
}

func (m *Machine) listSep() string {
	if m.OS == "windows" {
		return ";"
	}
	return ":"
}

func (m *Machine) join(parts ...string) string {
	var keep []string
	for i, p := range parts {
		if i > 0 {
			p = strings.TrimLeft(p, `/\`)
		}
		if i < len(parts)-1 {
			p = strings.TrimRight(p, `/\`)
		}
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, m.sep())
}

func (m *Machine) dir(p string) string {
	i := strings.LastIndexAny(p, `/\`)
	if i <= 0 {
		return p
	}
	return p[:i]
}

func (m *Machine) base(p string) string { return p[strings.LastIndexAny(p, `/\`)+1:] }

// pathDirs is PATH, split.
func (m *Machine) pathDirs() []string {
	var ds []string
	for _, d := range strings.Split(m.Env("PATH"), m.listSep()) {
		if d = strings.TrimSpace(strings.Trim(d, `"`)); d != "" {
			ds = append(ds, d)
		}
	}
	return ds
}

// onPath says whether the folder dir is on PATH.
func (m *Machine) onPath(dir string) bool {
	clean := func(s string) string {
		s = strings.TrimRight(strings.ReplaceAll(s, `\`, "/"), "/")
		if m.OS == "windows" {
			s = strings.ToLower(s)
		}
		return s
	}
	for _, d := range m.pathDirs() {
		if clean(d) == clean(dir) {
			return true
		}
	}
	return false
}

// hasFiles says whether dir holds anything: a tools folder off PATH only matters when it has tools.
func (m *Machine) hasFiles(dir string) bool { return len(m.Glob(m.join(dir, "*"))) > 0 }

// addToPath says how to put dir on PATH on this system.
func (m *Machine) addToPath(dir string) string {
	switch m.OS {
	case "windows":
		return "add " + dir + " to your user Path (Start, search \"environment variables\", Edit, Path, New), then open a new terminal"
	case "darwin":
		return "add this line to ~/.zshrc, then open a new terminal: export PATH=\"$PATH:" + m.tilde(dir) + "\""
	}
	return "add this line to ~/.bashrc (or ~/.zshrc), then open a new terminal: export PATH=\"$PATH:" + m.tilde(dir) + "\""
}

// tilde writes a folder in the home folder as $HOME/..., for a shell line.
func (m *Machine) tilde(dir string) string {
	if m.Home != "" && strings.HasPrefix(dir, m.Home+"/") {
		return "$HOME" + dir[len(m.Home):]
	}
	return dir
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// version runs name with args and finds a version with re in what it prints.
func (m *Machine) version(re, name string, args ...string) (string, string, error) {
	out, err := m.Run(name, args...)
	if v := checks.Find(re, out); v != nil {
		return v[1], out, nil
	}
	if err == nil {
		err = fmt.Errorf("it printed no version")
	}
	return "", out, err
}

func major(v string) int {
	return checks.Atoi(strings.SplitN(strings.TrimPrefix(v, "v"), ".", 2)[0])
}

func sortedUnique(s []string) []string {
	sort.Strings(s)
	var out []string
	for i, x := range s {
		if i == 0 || x != s[i-1] {
			out = append(out, x)
		}
	}
	return out
}
