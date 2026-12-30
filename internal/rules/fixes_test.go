package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// safeFixes are the only fixes -y applies without asking, by the first words of what they say.
// Each changes this run alone: a variable, a flag, which command runs, or running it again. One
// that installs, writes a file, or stops a program must say so in Does, and never be here.
var safeFixes = []string{"give uvicorn ", "build with ", "build with -I", "build with g++", "compile ", "load .env for this run", "run again", "run it again",
	"run it again now that ", "run it with ", "run on port %d instead", "run the bootRun task instead", "run the source file directly", "run the whole package",
	"run with CHOKIDAR_USEPOLLING", "run with NODE_OPTIONS", "run with SPRING_PROFILES_ACTIVE", "run with the project's virtual environment",
	"set JAVA_HOME to ", "use "}

func TestOnlyTheseFixesAreSafe(t *testing.T) {
	files, _ := filepath.Glob("../*/*.go")
	found := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		tree, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(tree, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			desc, safe, does := "", false, false
			for _, e := range lit.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				switch k, _ := kv.Key.(*ast.Ident); {
				case k == nil:
				case k.Name == "Desc":
					ast.Inspect(kv.Value, func(n ast.Node) bool {
						if s, ok := n.(*ast.BasicLit); ok && s.Kind == token.STRING && desc == "" {
							desc, _ = strconv.Unquote(s.Value)
						}
						return true
					})
				case k.Name == "Safe":
					safe = true
				case k.Name == "Does":
					does = true
				}
			}
			if !safe {
				return true
			}
			found++
			if does {
				t.Errorf("%s: %q is Safe and also says it does more than this run", f, desc)
			}
			for _, s := range safeFixes {
				if strings.HasPrefix(desc, s) {
					return true
				}
			}
			t.Errorf("%s: %q is Safe, but isn't in safeFixes. Does it change this run only?", f, desc)
			return true
		})
	}
	if found < 10 {
		t.Errorf("found only %d safe fixes: is this test still reading them?", found)
	}
}

// PORT is offered only when nothing else sets the port.
func TestPortSetElsewhere(t *testing.T) {
	p := strconv.Itoa(testkit.Busy(t))
	server := "require('http').createServer().listen(process.env.PORT || " + p + ")\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		cmd   []string
		where string
	}{
		{"a flag in the script", map[string]string{"package.json": `{"scripts":{"dev":"next dev -p ` + p + `"}}`, "s.js": server}, []string{"npm", "run", "dev"}, "the dev script"},
		{"a flag in the command", map[string]string{"s.js": server}, []string{"node", "s.js", "--port", p}, "the command"},
		{"vite's settings", map[string]string{"vite.config.js": "export default { server: { port: " + p + " } }\n", "s.js": server}, []string{"npm", "run", "dev"}, "vite.config.js"},
		{"nothing", map[string]string{"package.json": `{"scripts":{"dev":"node s.js"}}`, "s.js": server}, []string{"npm", "run", "dev"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			testkit.InDir(t, testkit.Setup(t, c.files))
			d := Diagnose(&Target{Lang: "node", Cmd: c.cmd}, &Result{Exit: 1, Out: "Error: listen EADDRINUSE: address already in use 127.0.0.1:" + p + "\n"})
			offered := false
			for _, f := range d.Fixes {
				offered = offered || strings.HasPrefix(f.Desc, "run on port")
			}
			if offered != (c.where == "") || !strings.Contains(strings.Join(d.Checks, "\n"), c.where) {
				t.Errorf("PORT offered: %v\n%s", offered, strings.Join(d.Checks, "\n"))
			}
		})
	}
}

// An install downloads and can run scripts, so -y asks about it like everything else.
func TestInstallIsAskedUnderYes(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{"package.json": `{"scripts":{"postinstall":"node ran.js"},"dependencies":{"dep-x":"file:./dep"}}`,
		"ran.js": "require('fs').writeFileSync('ran', '')\n", "dep/package.json": `{"name":"dep-x","version":"1.0.0"}`, "dep/index.js": "", "a.js": "require('dep-x')\n"})
	if !checks.Has("npm") {
		t.Skip("npm not installed")
	}
	out, code, _ := testkit.RunIn(t, dir, "-y", "a.js")
	if _, err := os.Stat(filepath.Join(dir, "ran")); err == nil || code == 0 {
		t.Errorf("the install ran without a question (exit %d)", code)
	}
	if !strings.Contains(out, "install scripts") || !strings.Contains(out, "always asks first") {
		t.Errorf("it should say what the install does, and that it asks:\n%s", out)
	}
}
