package rules

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// pnpm 10, react 17.0.2 beside react-dom 18.3.1 with strict-peer-dependencies=true (real output).
const pnpmPeerOut = "Progress: resolved 6, reused 0, downloaded 6, added 6, done\n ERR_PNPM_PEER_DEP_ISSUES  Unmet peer dependencies\n\n.\n└─┬ react-dom 18.3.1\n  └── ✕ unmet peer react@^18.3.1: found 17.0.2\nhint: To disable failing on peer dependency issues, add the following to pnpm-workspace.yaml in your project root:\n\n  strictPeerDependencies: false\n\n"

var resolveCases = []ruleCase{
	{name: "next 16 fs in client code", lang: "node", out: next16Fs, want: `lib/read.js uses Node's "fs" module, and it's bundled for the browser`,
		files: map[string]string{"lib/read.js": "import fs from \"fs\";\n", "app/page.js": "\"use client\";\nimport { readNote } from \"../lib/read\";\n"}},
	{name: "next 16 fs: the client component in the chain", lang: "node", out: next16Fs, want: `app/page.js ("use client")`,
		files: map[string]string{"lib/read.js": "import fs from \"fs\";\n", "app/page.js": "\"use client\";\nimport { readNote } from \"../lib/read\";\n"}},
	{name: "webpack 5 fs", lang: "node", out: "Module not found: Error: Can't resolve 'fs' in '/app/src'\n\nBREAKING CHANGE: webpack < 5 used to include polyfills for node.js core modules by default.\n",
		want: `Node's "fs" module`},
	{name: "next 16 alias, no tsconfig", lang: "node", out: next16Alias, want: "there's no tsconfig.json or jsconfig.json here",
		files: map[string]string{"package.json": "{}"}},
	{name: "next 16 alias, no paths", lang: "node", out: next16Alias, want: `"paths": {"@/*": ["./*"]}`,
		files: map[string]string{"jsconfig.json": "{\"compilerOptions\": {}}"}},
	{name: "next 16 alias, src folder", lang: "node", out: next16Alias, want: `"paths": {"@/*": ["./src/*"]}`,
		files: map[string]string{"tsconfig.json": "{\"compilerOptions\": {}}", "src/app/page.tsx": "x"}},
	{name: "alias to a file that isn't there", lang: "node", out: next16Alias, want: "points at src/lib/utils, which doesn't exist",
		files: map[string]string{"tsconfig.json": "{\n  // comment\n  \"compilerOptions\": {\"paths\": {\"@/*\": [\"./src/*\"]}}\n}"}},
	{name: "alias set up, bundler not reading it", lang: "node", out: "Module not found: Can't resolve '@/lib/utils'\n", want: "resolve.alias in vite.config",
		files: map[string]string{"tsconfig.json": "{\"compilerOptions\": {\"paths\": {\"@/*\": [\"./src/*\"]}}}", "src/lib/utils.ts": "export const cn = 1\n"}},
	{name: "next 16 image host", lang: "node", out: next16Image, want: `remotePatterns: [{ protocol: "https", hostname: "cdn.example.com" }]`},
	{name: "next image host names the config", lang: "node", out: next16Image, want: "the config is next.config.mjs",
		files: map[string]string{"next.config.mjs": "export default {}\n"}},
	{name: "pnpm peers named", lang: "node", out: pnpmPeerOut, want: "react-dom 18.3.1 wants react@^18.3.1, but the project has 17.0.2"},
	{name: "native build outside an install", lang: "node", out: "gyp ERR! build error\ngyp ERR! stack Error: `make` failed with exit code: 2\nnpm ERR! command failed\nnpm ERR! command sh -c node-gyp rebuild\n",
		want: "builds native code, and that build failed"},
	{name: "bcrypt on node 22 names the package", lang: "node", out: bcryptGyp, want: "bcrypt builds native code"},
}

func TestResolveRules(t *testing.T) {
	for _, c := range resolveCases {
		t.Run(c.name, func(t *testing.T) { checkRule(t, c) })
	}
}

// The peer clash, run as the install itself: pnpm's own way past it is offered, with its risk.
func TestPnpmPeersInstallFix(t *testing.T) {
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"pnpm", "install"}}, &Result{Exit: 1, Out: pnpmPeerOut})
	if !strings.Contains(d.Cause, "react-dom 18.3.1 wants react@^18.3.1") {
		t.Errorf("cause: %s", d.Cause)
	}
	if len(d.Fixes) == 0 || !strings.Contains(d.Fixes[0].Desc, "strict-peer-dependencies=false") || d.Fixes[0].Safe {
		t.Errorf("want pnpm's own way past it, asked: %+v", d.Fixes)
	}
}

// When the tools are all here, the build failed in the package's own code: say so, with the
// Node version node-gyp built for.
func TestNativeBuildWithToolsHere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the compiler isn't on PATH there, so it isn't checked")
	}
	missing, found := buildTools()
	f := InstallWhy(bcryptGyp, "npm install")
	if len(missing) > 0 {
		if !strings.Contains(f.Cause, "isn't installed") {
			t.Errorf("missing %v, cause: %s", missing, f.Cause)
		}
		return
	}
	if !strings.Contains(strings.Join(f.Checks, " "), "the build tools are here ("+found+")") {
		t.Errorf("checks: %v", f.Checks)
	}
	if !strings.Contains(strings.Join(f.Advice, " "), "supports Node 22.24.0") {
		t.Errorf("advice: %v", f.Advice)
	}
}

func TestPnpmNoMatchNamesPackages(t *testing.T) {
	root := testkit.Setup(t, map[string]string{
		"pnpm-workspace.yaml":      "packages:\n  - \"apps/*\"\n  - 'packages/**'\n  - \"!**/test/**\"\n",
		"package.json":             `{"name":"ws","private":true}`,
		"apps/web/package.json":    `{"name":"@ws/web"}`,
		"packages/ui/package.json": `{"name": "@ws/ui"}`,
	})
	out := "No projects matched the filters in \"" + root + "\"\n"
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"pnpm", "--filter", "web", "run", "dev"}}, &Result{Exit: 1, Out: out})
	all := d.Cause + "\n" + strings.Join(d.Checks, "\n")
	for _, w := range []string{`--filter "web" matches no package`, "@ws/ui, @ws/web"} {
		if !strings.Contains(all, w) {
			t.Errorf("want %q in:\n%s", w, all)
		}
	}
	none := t.TempDir()
	d = Diagnose(&Target{Lang: "node", Cmd: []string{"pnpm", "--filter=web", "dev"}}, &Result{Exit: 1, Out: "No projects matched the filters in \"" + none + "\"\n"})
	if !strings.Contains(strings.Join(d.Checks, " "), "no pnpm-workspace.yaml") {
		t.Errorf("no workspace: %+v", d)
	}
}

// Near misses: a scoped package isn't an alias, and a missing npm package isn't Node-in-the-browser.
func TestResolveRulesQuiet(t *testing.T) {
	wd, _ := os.Getwd()
	os.Chdir(t.TempDir())
	defer os.Chdir(wd)
	for _, out := range []string{
		"Module not found: Can't resolve '@tanstack/react-query'\n",
		"Module not found: Error: Can't resolve 'lodash' in '/app/src'\n",
		"Module not found: Can't resolve './fs'\n",
	} {
		r := &Result{Exit: 1, Out: out}
		for _, f := range []rule{nodeModuleInBrowser, aliasNotSetUp, nextImageHost, pnpmNoMatch} {
			if d := f(&Target{Lang: "node"}, r); d != nil {
				t.Errorf("%q: %s", out, d.Cause)
			}
		}
	}
	if importTrace("no trace here") != nil {
		t.Error("trace from nothing")
	}
}
