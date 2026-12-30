package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// "npm start" says little: what runs is the script in package.json, and a git pull can change it.
// So trusting a plan covers what its commands lead to, not only their names.

var (
	pmCommand = regexp.MustCompile(`\b(?:npm|pnpm|yarn|bun)(?:\s+run(?:-script)?)?\s+([\w:.@/-]+)`)
	// elsewhere is a command that reaches scripts in other folders of the project.
	elsewhere       = regexp.MustCompile(`(?:^|\s)(?:--prefix|--workspaces?|--filter|-w|-ws|-C|-F|--cwd|-r|cd)[\s=]|\b(?:turbo|nx|lerna|concurrently|npm-run-all|run-p|run-s)\b`)
	fileToRun       = regexp.MustCompile(`[\w./\\-]+\.(?:sh|bash|ps1|cmd|bat)\b|(?:\.\.?/)+(?:mvnw|gradlew)\b`)
	composerInstall = regexp.MustCompile(`\bcomposer\s+(?:install|i|update)\b`)
	makeRun         = regexp.MustCompile(`(?:^|[\s;&|(])make\b`)
)

// installHooks are the scripts an install runs by itself.
var installHooks = []string{"preinstall", "install", "postinstall", "prepublish", "preprepare", "prepare", "postprepare"}

// ledTo is what command, run in dir, leads to: script names with their text, and the content of
// shell scripts and makefiles by hash. Keys are for people; the whole map is what gets hashed.
func ledTo(root, dir, command string, into map[string]string) {
	add := func(where, name, body string) {
		key := filepath.ToSlash(where) + " " + name
		if _, seen := into[key]; seen || body == "" {
			return
		}
		into[key] = body
		ledTo(root, dir, body, into)
	}
	name := func(file string) string {
		if rel, err := filepath.Rel(root, file); err == nil {
			return rel
		}
		return file
	}
	pkgFile := filepath.Join(dir, "package.json")
	if pkg := ReadJSONPkg(pkgFile); pkg != nil {
		for _, m := range pmCommand.FindAllStringSubmatch(command, -1) {
			switch m[1] {
			case "install", "i", "ci", "add":
				for _, h := range installHooks {
					add(name(pkgFile), h, pkg.Scripts[h])
				}
			case "t":
				m[1] = "test"
			}
			for _, s := range []string{"pre" + m[1], m[1], "post" + m[1]} {
				add(name(pkgFile), s, pkg.Scripts[s])
			}
		}
	}
	if composerInstall.MatchString(command) {
		file := filepath.Join(dir, "composer.json")
		if b, err := os.ReadFile(file); err == nil {
			for h, body := range composerHooks(b) {
				add(name(file), h, body)
			}
		}
	}
	if runsTauriDev.MatchString(command) {
		for _, c := range tauriBefore(dir) {
			add(name(c[0]), "beforeDevCommand", c[1])
		}
	}
	if elsewhere.MatchString(command) { // which scripts isn't clear from here: take them all
		filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() {
				if p != root && (checks.NotTheApp[e.Name()] || strings.HasPrefix(e.Name(), ".")) {
					return filepath.SkipDir
				}
				return nil
			}
			if e.Name() == "package.json" {
				if pkg := ReadJSONPkg(p); pkg != nil {
					for s, body := range pkg.Scripts {
						if key := filepath.ToSlash(name(p)) + " " + s; into[key] == "" {
							into[key] = body
						}
					}
				}
			}
			return nil
		})
	}
	files := fileToRun.FindAllString(command, -1)
	if makeRun.MatchString(command) {
		files = append(files, "Makefile", "makefile", "GNUmakefile")
	}
	for _, f := range files {
		if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(strings.ReplaceAll(f, `\`, "/")))); err == nil {
			h := sha256.Sum256(b)
			into[filepath.ToSlash(name(filepath.Join(dir, f)))+" (file)"] = hex.EncodeToString(h[:8])
		}
	}
}

// commands are the ones up runs for a part.
func (p *Part) commands() []string {
	return append([]string{p.Install, p.Build, p.Test, p.Run}, p.Setup...)
}

// leadsTo is everything the plan's commands lead to, as "package.json dev" -> "node server.js".
func (pl *Plan) leadsTo(root string) map[string]string {
	m := map[string]string{}
	for _, p := range pl.Parts {
		for _, c := range p.commands() {
			if c != "" {
				ledTo(root, filepath.Join(root, p.Folder), c, m)
			}
		}
	}
	return m
}

// TrustHash is what a yes covers: the plan's text, and the scripts its commands lead to.
func TrustHash(folder, text string) string {
	pl, _ := ParseRunMD(text)
	if pl == nil {
		return PlanHash(text)
	}
	m := pl.leadsTo(folder)
	if len(m) == 0 {
		return PlanHash(text)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(text)
	for _, k := range keys {
		fmt.Fprintf(&b, "\n%q=%q", k, m[k])
	}
	return PlanHash(b.String())
}
