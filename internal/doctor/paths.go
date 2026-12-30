package doctor

import (
	"fmt"
	"strings"
)

// pathItems finds tool folders that have tools in them but aren't on PATH, so whatever was
// installed there ("go install", "npm install -g", "pip install --user") seems to vanish.
func pathItems(m *Machine) []Item {
	type folder struct{ dir, what string }
	var fs []folder
	if g := m.Look("go"); g != "" {
		dir := m.Env("GOBIN")
		if dir == "" {
			if out, err := m.Run(g, "env", "GOPATH"); err == nil && firstLine(out) != "" {
				dir = m.join(strings.Split(firstLine(out), m.listSep())[0], "bin")
			}
		}
		if dir != "" {
			fs = append(fs, folder{dir, "go install puts tools there"})
		}
	}
	if n := m.Look("npm"); n != "" {
		if out, err := m.Run(n, "prefix", "-g"); err == nil && firstLine(out) != "" {
			dir := firstLine(out)
			if m.OS != "windows" {
				dir = m.join(dir, "bin")
			}
			fs = append(fs, folder{dir, "npm install -g puts tools there"})
		}
	}
	switch m.OS {
	case "windows":
		for _, d := range m.Glob(m.join(m.Env("APPDATA"), "Python", "Python3*", "Scripts")) {
			fs = append(fs, folder{d, "pip install --user puts tools there"})
		}
	case "darwin":
		for _, d := range m.Glob(m.join(m.Home, "Library", "Python", "3.*", "bin")) {
			fs = append(fs, folder{d, "pip install --user puts tools there"})
		}
		fs = append(fs, folder{"/opt/homebrew/bin", "Homebrew puts everything it installs there"})
	default:
		fs = append(fs, folder{m.join(m.Home, ".local", "bin"), "pip install --user and pipx put tools there"})
	}
	if m.Home != "" {
		fs = append(fs, folder{m.join(m.Home, ".cargo", "bin"), "cargo install and rustup put tools there"})
	}
	var items []Item
	seen := map[string]bool{}
	for _, f := range fs {
		if seen[f.dir] || m.onPath(f.dir) || !m.hasFiles(f.dir) {
			continue
		}
		seen[f.dir] = true
		fix := m.addToPath(f.dir)
		if f.dir == "/opt/homebrew/bin" {
			fix = "add this line to ~/.zprofile, then open a new terminal: eval \"$(/opt/homebrew/bin/brew shellenv)\""
		}
		items = append(items, Item{Group: "path", Name: "PATH", Status: Warn, Path: f.dir,
			Detail: fmt.Sprintf("%s isn't on PATH, but %s: %s", f.dir, f.what, listSome(m.names(f.dir))), Fix: fix})
	}
	if len(items) == 0 {
		return []Item{{Group: "path", Name: "PATH", Status: OK, Detail: "no tools folder is missing from it"}}
	}
	return items
}

// names lists the programs in dir, without .exe, .cmd and the like.
func (m *Machine) names(dir string) []string {
	var ns []string
	for _, p := range m.Glob(m.join(dir, "*")) {
		b := m.base(p)
		for _, e := range []string{".exe", ".cmd", ".bat", ".ps1"} {
			b = strings.TrimSuffix(b, e)
		}
		ns = append(ns, b)
	}
	return sortedUnique(ns)
}

func listSome(ns []string) string {
	if len(ns) > 4 {
		return strings.Join(ns[:4], ", ") + fmt.Sprintf(" and %d more", len(ns)-4)
	}
	return strings.Join(ns, ", ")
}

// portItems says which of the usual ports are taken, and by what.
func portItems(m *Machine) []Item {
	var items []Item
	for _, p := range Ports {
		free, cause, facts := m.Port(p)
		if free {
			items = append(items, Item{Group: "ports", Name: fmt.Sprint(p), Port: p, Status: Free})
			continue
		}
		detail := cause
		if len(facts) > 0 {
			detail = facts[0]
		}
		items = append(items, Item{Group: "ports", Name: fmt.Sprint(p), Port: p, Status: InUse, Detail: detail})
	}
	return items
}
