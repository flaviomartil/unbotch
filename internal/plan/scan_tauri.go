package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// A Tauri app is a web page in package.json's folder and a Rust program in src-tauri beside it.
// Its dev command starts both, so they're one part.

var runsTauriDev = regexp.MustCompile(`\btauri(?:\s+|:)dev\b`)

// hasTauri says whether dir holds Tauri's own settings.
func hasTauri(root, dir string) bool {
	for _, f := range []string{"tauri.conf.json", "tauri.conf.json5", "Tauri.toml"} {
		if ExistsIn(root, dir, f) {
			return true
		}
	}
	return false
}

// tauriScript is the package.json script that is Tauri's dev command, or "".
func tauriScript(pkg *nodePkg) string {
	for _, s := range append([]string{"dev", "start"}, checks.SortedKeys(pkg.Scripts)...) {
		if runsTauriDev.MatchString(pkg.Scripts[s]) {
			return s
		}
	}
	return ""
}

// tauriCLI says whether package.json can run Tauri.
func tauriCLI(pkg *nodePkg) bool {
	return tauriScript(pkg) != "" || pkg.Scripts["tauri"] == "tauri" || pkg.has("@tauri-apps/cli")
}

// tauriDev is the command that starts the Tauri app in dir with its page, and why, or "".
func tauriDev(root, dir string, pkg *nodePkg, tool string, run func(string) string) (string, string) {
	if !hasTauri(root, filepath.Join(dir, "src-tauri")) || !tauriCLI(pkg) {
		return "", ""
	}
	conf := "src-tauri has Tauri's settings"
	if s := tauriScript(pkg); s != "" {
		return run(s), fmt.Sprintf("package.json script %q; %s", s, conf)
	}
	if pkg.Scripts["tauri"] == "tauri" {
		return run("tauri") + " dev", `package.json script "tauri"; ` + conf
	}
	how := map[string]string{"npm": "npx", "pnpm": "pnpm exec", "yarn": "yarn", "bun": "bunx"}[tool]
	return how + " tauri dev", "package @tauri-apps/cli; " + conf
}

// RunsTauri says whether the command run, in dir, starts a Tauri app, which needs Rust.
func RunsTauri(dir, run string) bool {
	if runsTauriDev.MatchString(run) {
		return true
	}
	if !hasTauri(dir, "src-tauri") {
		return false
	}
	pkg := ReadJSONPkg(filepath.Join(dir, "package.json"))
	m := checks.Find(`^\w+ (?:run )?([\w:-]+)$`, run)
	return pkg != nil && m != nil && runsTauriDev.MatchString(pkg.Scripts[m[1]])
}

var (
	tauriURL       = regexp.MustCompile(`["']?(?:devUrl|devPath|dev-url|dev-path)["']?\s*[:=]\s*["']https?://[^/"']*:(\d{2,5})`)
	tauriBeforeDev = regexp.MustCompile(`["']?(?:beforeDevCommand|before-dev-command)["']?\s*[:=]\s*(?:"((?:[^"\\]|\\.)*)"|'([^']*)'|(\{[^}]*\}))`)
)

// tauriPort is where the page's dev server answers: Tauri's window waits for it.
func tauriPort(root, dir string) (int, string) {
	conf := filepath.ToSlash(filepath.Join(dir, "src-tauri", "tauri.conf.json"))
	if m := tauriURL.FindStringSubmatch(readIn(root, ".", conf)); m != nil {
		return checks.Atoi(m[1]), conf + " devUrl"
	}
	return 0, ""
}

// tauriBefore lists what Tauri runs before its dev command, as settings file and command. dir is
// the app's folder, or src-tauri itself. A file for one system, like tauri.windows.conf.json, counts too.
func tauriBefore(dir string) [][2]string {
	var found [][2]string
	for _, d := range []string{dir, filepath.Join(dir, "src-tauri")} {
		for _, glob := range []string{"tauri*.conf.json", "tauri*.conf.json5", "Tauri*.toml"} {
			files, _ := filepath.Glob(filepath.Join(d, glob))
			for _, f := range files {
				b, err := os.ReadFile(f)
				if err != nil {
					continue
				}
				if m := tauriBeforeDev.FindStringSubmatch(string(b)); m != nil {
					found = append(found, [2]string{f, m[1] + m[2] + m[3]})
				}
			}
		}
	}
	return found
}
