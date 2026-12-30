package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A command an npm script runs isn't there: say which script, whether package.json lists it, and
// the install command. As printed by sh (dash), bash and zsh.
func TestScriptCommandNotFound(t *testing.T) {
	npmOut := func(name, script, cmd, err string) string {
		return "> " + name + "@1.0.0 " + script + "\n> " + cmd + "\n\n" + err + "\n"
	}
	for _, c := range []struct {
		name, pkg, out string
		want           []string
	}{
		{"not in package.json (seen on a real project)", `{"name":"mern","scripts":{"dev":"nodemon server.js"},"dependencies":{"express":"4"}}`,
			npmOut("mern", "dev", "nodemon server.js", "sh: 1: nodemon: not found"),
			[]string{"nodemon isn't installed", "the dev script runs it", "package.json doesn't list it", "npm install --save-dev nodemon"}},
		{"bash says it differently", `{"name":"mern","scripts":{"dev":"nodemon server.js"}}`,
			npmOut("mern", "dev", "nodemon server.js", "sh: nodemon: command not found"),
			[]string{"nodemon isn't installed", "npm install --save-dev nodemon"}},
		{"a tool whose package has another name", `{"name":"api","scripts":{"build":"tsc -p ."}}`,
			npmOut("api", "build", "tsc -p .", "/bin/sh: tsc: command not found"),
			[]string{"tsc isn't installed", "npm install --save-dev typescript"}},
		{"listed, but not installed", `{"name":"mern","scripts":{"dev":"nodemon server.js"},"devDependencies":{"nodemon":"3"}}`,
			npmOut("mern", "dev", "nodemon server.js", "sh: 1: nodemon: not found"),
			[]string{"package.json lists it", "no node_modules folder", "npm install"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": c.pkg}))
			text := upkit.DiagText(Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "run", "dev"}}, &Result{Exit: 127, Out: c.out}))
			for _, w := range c.want {
				if !strings.Contains(text, w) {
					t.Errorf("missing %q:\n%s", w, text)
				}
			}
		})
	}
}

// A fresh starter (npm create vite, create-react-app, ng new --skip-install) run before its
// packages are installed: offer the install as a fix, not only as advice. Real output of
// npm run dev in a new Vite app, Node 22, npm 10.
func TestFreshStarterNotInstalled(t *testing.T) {
	out := "\n> vite-react@0.0.0 dev\n> vite\n\nsh: 1: vite: not found\n"
	pkg := `{"name":"vite-react","scripts":{"dev":"vite","build":"vite build"},"dependencies":{"react":"^19.2.0"},"devDependencies":{"vite":"^7.2.4"}}`
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": pkg}))
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "run", "dev"}}, &Result{Exit: 127, Out: out})
	if d == nil || len(d.Fixes) != 1 || d.Fixes[0].Does != checks.Installs || !strings.Contains(d.Fixes[0].Desc, "npm install") {
		t.Fatalf("want one install fix:\n%s", upkit.DiagText(d))
	}
	if !strings.Contains(upkit.DiagText(d), "haven't been downloaded yet") {
		t.Errorf("want the plain reason:\n%s", upkit.DiagText(d))
	}

	// With node_modules there, the install is advice: something else is wrong with it.
	dir := testkit.Setup(t, map[string]string{"package.json": pkg, "node_modules/.package-lock.json": "{}"})
	testkit.InDir(t, dir)
	d = Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "run", "dev"}}, &Result{Exit: 127, Out: out})
	if len(d.Fixes) != 0 || !strings.Contains(upkit.DiagText(d), "isn't installed yet") {
		t.Errorf("with node_modules, want advice only:\n%s", upkit.DiagText(d))
	}
}

// A quote left open in an npm script: name the script, and point at its line in package.json.
func TestScriptBrokenQuote(t *testing.T) {
	pkg := "{\n  \"name\": \"MERN e-commerce\",\n  \"scripts\": {\n    \"backend\": \"nodemon backend/index.js\",\n" +
		"    \"dev\": \"concurrently \\\"npm run frontend\\\" \\\"npm run backend\"\n  }\n}\n"
	for name, errLine := range map[string]string{
		"dash (seen on a real project)": "sh: 1: Syntax error: Unterminated quoted string",
		"bash":                          "sh: -c: line 1: unexpected EOF while looking for matching `\"'",
	} {
		t.Run(name, func(t *testing.T) {
			testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": pkg}))
			out := "> MERN e-commerce@1.0.0 dev\n> concurrently \"npm run frontend\" \"npm run backend\n\n" + errLine + "\n"
			d := Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "run", "dev"}}, &Result{Exit: 2, Out: out})
			text := upkit.DiagText(d)
			if !strings.Contains(text, "the dev script in package.json has a quote that isn't closed") || d.File != "package.json" || d.Line != 5 {
				t.Errorf("file %q line %d:\n%s", d.File, d.Line, text)
			}
		})
	}
}

// Similar, healthy-looking lines stay quiet: the program's own "not found".
func TestScriptErrorsQuiet(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"name":"x","scripts":{"dev":"node a.js"}}`}))
	text := upkit.DiagText(Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "run", "dev"}}, &Result{Exit: 1, Out: "Error: user not found\n"}))
	if strings.Contains(text, "isn't installed") || strings.Contains(text, "quote") {
		t.Errorf("not a shell error:\n%s", text)
	}
}
