package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// Real output: a new Vite app (vite 8, rolldown) run with Node 18.20.8. npm only warned
// (EBADENGINE) when it installed.
const viteOnNode18 = "\n> vite-react@0.0.0 dev\n> vite\n\n" +
	"file:///tmp/b/oldnode/node_modules/rolldown/dist/shared/style-text-D6_ENg0D.mjs:1\n" +
	"import { styleText as styleText$1 } from \"node:util\";\n         ^^^^^^^^^\n" +
	"SyntaxError: The requested module 'node:util' does not provide an export named 'styleText'\n" +
	"    at ModuleJob._instantiate (node:internal/modules/esm/module_job:123:21)\n" +
	"    at async ModuleJob.run (node:internal/modules/esm/module_job:191:5)\n\nNode.js v18.20.8\n"

func TestNodeTooOld(t *testing.T) {
	engines := `{"name":"vite","version":"8.4.5","engines":{"node":"^20.19.0 || >=22.12.0"}}`
	testkit.InDir(t, testkit.Setup(t, map[string]string{
		"package.json":                   `{"name":"vite-react","scripts":{"dev":"vite"},"devDependencies":{"vite":"^8.4.5"}}`,
		"node_modules/vite/package.json": engines, "node_modules/rolldown/package.json": strings.Replace(engines, `"vite"`, `"rolldown"`, 1)}))
	for _, c := range []struct {
		node string
		want string // "" for no answer from this rule
	}{
		{"18.20.8", "this Node is too old for vite: it needs Node ^20.19.0 || >=22.12.0, and this is Node 18.20.8"},
		{"20.11.0", "too old for vite"},
		{"20.19.0", ""},
		{"22.24.0", ""},
	} {
		nodeVersionNow = func() string { return c.node }
		d := nodeTooOld(&Target{Lang: "node", Cmd: []string{"npm", "run", "dev"}}, &Result{Exit: 1, Out: viteOnNode18})
		switch {
		case c.want == "" && d != nil:
			t.Errorf("Node %s is new enough:\n%s", c.node, upkit.DiagText(d))
		case c.want != "" && (d == nil || !strings.Contains(d.Cause, c.want)):
			t.Errorf("Node %s: want %q:\n%s", c.node, c.want, upkit.DiagText(d))
		case c.want != "" && !strings.Contains(upkit.DiagText(d), "install Node 20.19.0 or newer"):
			t.Errorf("want the version to install:\n%s", upkit.DiagText(d))
		}
	}
	nodeVersionNow = NodeVersion
}

func TestMinVersion(t *testing.T) {
	for rng, want := range map[string]string{
		"^20.19.0 || >=22.12.0": "20.19.0", ">=18": "18.0.0", "18.x": "18.0.0", ">=18.17.0": "18.17.0",
		"^18.18.0 || ^19.8.0 || >= 20.0.0": "18.18.0", "1.2.3 - 2.0.0": "",
		"*": "", "<20": "", ">=14 <22": "14.0.0", "~16.13": "16.13.0", ">16": "17.0.0", "": "",
	} {
		if got := minVersion(rng); got != want {
			t.Errorf("minVersion(%q) = %q, want %q", rng, got, want)
		}
	}
}

// Pasted with no node_modules here (unbotch explain): Node's own module lacking the export
// still says too old, and Python's SyntaxError rule stays out of it.
func TestNodeTooOldNoPackages(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	for _, lang := range []string{"node", "python", ""} {
		d := Diagnose(&Target{Lang: lang, Cmd: []string{"node"}}, &Result{Exit: 1, Out: viteOnNode18})
		if !strings.Contains(d.Cause, "too old") {
			t.Errorf("lang %q: %s", lang, upkit.DiagText(d))
		}
	}
}
