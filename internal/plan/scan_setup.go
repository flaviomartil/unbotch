package plan

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// installIn says how a Node package manager installs in another folder.
func installIn(install, folder string) string {
	switch {
	case strings.HasPrefix(install, "yarn"):
		return "--cwd " + folder
	case strings.HasPrefix(install, "pnpm"):
		return "--dir " + folder
	}
	return "--prefix " + folder
}

// startsAll is a runner that starts a script in every workspace.
var startsAll = regexp.MustCompile(`(?:^|[\s&;|"'])(?:turbo\s+(?:run\s+)?\w|nx run-many|lerna run|yarn workspaces|pnpm (?:[\w-]+ )*(?:-r|--recursive)\b)|--workspaces|\s-ws\b`)

// otherScript is a script that runs another script of the same package.
var otherScript = regexp.MustCompile(`(?:npm run|npm:|yarn run|yarn|pnpm run|pnpm|bun run|node --run|run-p|run-s|npm-run-all)\s*((?:[\w:.*-]+\s*)+)`)

// wholeScript is a package script with the scripts it runs, put together.
func wholeScript(pkg *nodePkg, name string, seen map[string]bool) string {
	if seen[name] || pkg.Scripts[name] == "" {
		return ""
	}
	seen[name] = true
	text := pkg.Scripts[name]
	out := text
	for _, m := range otherScript.FindAllStringSubmatch(text, -1) {
		for _, w := range strings.Fields(m[1]) {
			if prefix, all := strings.CutSuffix(w, "*"); all {
				for _, s := range checks.SortedKeys(pkg.Scripts) {
					if strings.HasPrefix(s, prefix) {
						out += "\n" + wholeScript(pkg, s, seen)
					}
				}
				continue
			}
			out += "\n" + wholeScript(pkg, w, seen)
		}
	}
	return out
}

// startsPart says whether script starts the part in folder, called name in its package.json.
func startsPart(script, folder, name string) bool {
	if regexp.MustCompile(`(?:^|[\s"'=/])` + regexp.QuoteMeta(folder) + `(?:$|[\s"'/&;])`).MatchString(script) {
		return true // --prefix client, cd client, --dir client, --filter=./client
	}
	byName := regexp.MustCompile(`(?:--filter[= ]|-F |-w |--workspace[= ]|workspace )["']?([@\w./*-]+)`).FindAllStringSubmatch(script, -1)
	for _, m := range byName {
		if m[1] == name || m[1] == filepath.Base(folder) {
			return true
		}
	}
	return len(byName) == 0 && startsAll.MatchString(script)
}

// Setup words in a README's commands: migrations, seed data, test data.
var setupWord = regexp.MustCompile(`(?i)\b(?:migrate|migrations?|seed|forge|testdata|initdb|init-db|load_initial_data|loaddata|data:import|db:setup|db upgrade|db init)\b`)

var (
	// A command: a program name and arguments, not a folder tree or prose.
	commandLike = regexp.MustCompile(`^[\w./-]+(?:\s+[^\s│├└─]+)*$`)
	// What a command prints, shown under it: "Valid migrations: 4/8".
	printedLine = regexp.MustCompile(`^[A-Z][a-z]+ .*:(?: |$)|^\w[\w ]*: `)
	// Never offered as setup: containers, and commands that undo, wipe or create migrations.
	notSetup = regexp.MustCompile(`(?i)--dry-run|docker|compose|kubectl|makemigrations|create-migration|make:migration|migrations add|migration:(?:create|generate)|\benv[= ]test\b|\b(?:down|reset|drop|rollback|destroy|fresh|new|remove|delete|undo)\b`)
)

// placeholder marks a command shown as an example, not a step: [email], {name}, YOUR_KEY, ...,
// a // comment, or the words example or e.g.
var placeholder = regexp.MustCompile(`(?i)\[[^\]]*\]|\{[^}]*\}|\byour[_-]|\.\.\.|//|\bexample\b|\be\.g\.`)

// runScript is npm, yarn or pnpm running one of the package's scripts.
var runScript = regexp.MustCompile(`^(?:npm run(?:-script)?|yarn(?: run)?|pnpm(?: run)?)\s+([\w:.-]+)`)

// scriptExists says whether cmd can run in the part's folder: a package script it names must be
// in that folder's package.json. Other commands aren't checked.
func scriptExists(root, folder, cmd string) bool {
	m := runScript.FindStringSubmatch(cmd)
	if m == nil {
		return true
	}
	pkg := ReadJSONPkg(filepath.Join(root, folder, "package.json"))
	return pkg != nil && pkg.Scripts[m[1]] != ""
}

// readmeSetup adds the setup commands a part's README shows, as commands in code blocks.
// Some only the README knows, like flask forge.
func readmeSetup(root string, pl *Plan) {
	for _, p := range pl.Parts {
		for _, name := range []string{"README.md", "readme.md", "README.rst", "README"} {
			text := readIn(root, p.Folder, name)
			if text == "" {
				continue
			}
			inCode := false
			for _, l := range strings.Split(text, "\n") {
				t := strings.TrimSpace(l)
				if strings.HasPrefix(t, "```") {
					inCode = !inCode
					continue
				}
				cmd := strings.TrimSpace(strings.TrimPrefix(t, "$"))
				if !(inCode || strings.HasPrefix(t, "$ ")) || !setupWord.MatchString(cmd) || !commandLike.MatchString(cmd) || printedLine.MatchString(cmd) ||
					strings.ContainsAny(cmd, "#<>") || notSetup.MatchString(cmd) || strings.HasPrefix(cmd, pl.Name+" ") || strings.HasPrefix(cmd, filepath.Base(root)+" ") || placeholder.MatchString(cmd) ||
					!setupWord.MatchString(cmd[strings.LastIndex(cmd, "&")+1:]) || // npx prisma migrate deploy && node server.js starts it
					!scriptExists(root, p.Folder, cmd) || sameSetup(p.Setup, cmd) {
					continue
				}
				p.Setup = append(p.Setup, cmd)
				if from := filepath.ToSlash(filepath.Join(p.Folder, name)); !strings.Contains(p.Why["setup"], from) {
					p.guess("setup", strings.TrimPrefix(p.Why["setup"]+"; ", "; ")+from)
				}
			}
			break
		}
	}
}

// sameSetup says whether a setup step is already there, written another way: ./manage.py migrate,
// python3 manage.py migrate and uv run python manage.py migrate are one step.
func sameSetup(have []string, cmd string) bool {
	norm := func(c string) string {
		c = regexp.MustCompile(`^(?:uv run|poetry run|pipenv run)\s+`).ReplaceAllString(c, "")
		c = regexp.MustCompile(`^python[\d.]*\s+`).ReplaceAllString(c, "")
		c = regexp.MustCompile(`^(npm|yarn|pnpm|bun) run\s+`).ReplaceAllString(c, "$1 ")
		return strings.TrimPrefix(c, "./")
	}
	for _, h := range have {
		if norm(h) == norm(cmd) {
			return true
		}
	}
	return false
}

func workspacesOrLock(root string, pkg *nodePkg) bool {
	return len(pkg.Workspaces) > 0 || ExistsIn(root, ".", "pnpm-workspace.yaml")
}

// rootStartsAll: when the root's run script starts the other Node parts itself (concurrently,
// turbo, workspaces), that script is the way to run the project, and the parts aren't listed twice.
func rootStartsAll(root string, pl *Plan) {
	pkg := ReadJSONPkg(filepath.Join(root, "package.json"))
	var top *Part
	for _, p := range pl.Parts {
		if p.Folder == "." && p.script != "" {
			top = p
		}
	}
	if pkg == nil || top == nil {
		return
	}
	script := wholeScript(pkg, top.script, map[string]bool{})
	workspaces := workspacesOrLock(root, pkg)
	var keep []*Part
	var folded, also []string
	builds := false // a part it starts runs built files
	for _, p := range pl.Parts {
		name := ""
		if sub := ReadJSONPkg(filepath.Join(root, p.Folder, "package.json")); sub != nil {
			name = sub.Name
		}
		if p == top || p.script == "" || !startsPart(script, p.Folder, name) { // only Node parts are started by a Node script
			keep = append(keep, p)
			continue
		}
		folded = append(folded, p.Folder)
		builds = builds || p.Build != ""
		if top.Port > 0 && p.Port > 0 && strings.HasSuffix(top.Why["port"], "'s default") && !devServer.MatchString(pkg.Scripts[top.script]) {
			top.Port = 0 // the root script only passes on: the port is the part's
		}
		for _, n := range append([]int{p.Port}, p.MorePorts...) { // the root script starts it, so its ports are the root's too
			if n > 0 && n != top.Port && !checks.ContainsInt(top.MorePorts, n) {
				if top.Port == 0 {
					top.Port = n
					top.guess("port", p.Why["port"])
					continue
				}
				top.MorePorts = append(top.MorePorts, n)
				top.guess("port", top.Why["port"]+fmt.Sprintf("; %d from %s (%s)", n, p.Folder, p.Why["port"]))
			}
		}
		if !workspaces && p.Install != "" { // without workspaces, each folder installs on its own
			top.Install += " && " + strings.Replace(p.Install, " install", " install "+installIn(p.Install, p.Folder), 1)
			top.guess("install", top.Why["install"]+", and "+p.Folder+" has its own package.json")
		}
		for _, n := range p.Needs {
			if p.pkgOnly[n] != "" {
				top.needPkg(n, p.pkgOnly[n]+" in "+p.Folder)
			} else {
				top.needFrom(n, p.Folder+" needs it")
			}
		}
	}
	if len(folded) == 0 { // the root is the app itself: a package it keeps beside it isn't started with it
		keep = nil
		for _, p := range pl.Parts {
			if p != top && p.script != "" && regexp.MustCompile(`^(?:packages|libs?)/`).MatchString(p.Folder) && workspacesOrLock(root, pkg) {
				also = append(also, p.Folder)
				continue
			}
			keep = append(keep, p)
		}
	} else if workspaces { // the project's own dev script starts some of its workspaces: the others are extras
		var rest []*Part
		for _, p := range keep {
			if p != top && p.script != "" {
				also = append(also, p.Folder)
				continue
			}
			rest = append(rest, p)
		}
		keep = rest
	}
	if len(also) > 0 {
		pl.Parts = keep
		pl.Also = append(pl.Also, also...)
		pl.alsoWhy = top.Run
	}
	if len(folded) > 0 {
		pl.Parts = keep
		if top.Build != "" && !workspaces && !builds && buildsOnly(root, pkg, folded) {
			top.Build = "" // dev servers build as they go
		}
		pl.Text = fmt.Sprintf("The root script (%s) starts the parts in %s, so they aren't listed on their own.", top.Run, strings.Join(folded, ", "))
	}
}
