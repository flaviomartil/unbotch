package rules

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// onlyTools makes PATH hold just these commands, which do nothing.
func onlyTools(t *testing.T, names ...string) {
	dir := t.TempDir()
	for _, n := range names {
		for _, f := range []string{n, n + ".cmd"} {
			if err := os.WriteFile(filepath.Join(dir, f), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("PATH", dir)
}

// Real public projects, 2026-12-30: pnpm wasn't installed, and unbotch took it for a typo of
// npm. npm then failed on workspace: and catalog:, which only pnpm reads.
func TestMissingPackageManagerIsNoTypo(t *testing.T) {
	for _, c := range []struct{ tool, pkg, want string }{
		{"pnpm", `{"packageManager":"pnpm@10.33.0"}`, "npm install -g pnpm@10.33.0"},
		{"pnpm", `{}`, "npm install -g pnpm"},
		{"bun", `{"packageManager":"bun@1.3.4"}`, "npm install -g bun@1.3.4"},
		{"bun", `{}`, "npm install -g bun"},
		{"yarn", `{}`, "npm install -g yarn"},
		{"yarn", `{"packageManager":"yarn@4.10.3"}`, "corepack enable"},
	} {
		testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": c.pkg}))
		onlyTools(t, "npm", "corepack")
		d := Diagnose(&Target{Lang: "node", Cmd: []string{c.tool, "install"}}, &Result{Exit: 127, StartErr: exec.ErrNotFound})
		if len(d.Fixes) != 1 || !strings.Contains(d.Fixes[0].Desc, c.want) {
			t.Errorf("%s with %s: %+v", c.tool, c.pkg, d)
			continue
		}
		if d.Fixes[0].Auto() {
			t.Errorf("%s: installing a program always asks first", c.tool)
		}
	}
}

// Without npm there's no way to install it from here: say how, offer nothing.
func TestMissingPackageManagerWithoutNpm(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{}`}))
	onlyTools(t)
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"pnpm", "install"}}, &Result{Exit: 127, StartErr: exec.ErrNotFound})
	if len(d.Fixes) != 0 || !strings.Contains(strings.Join(d.Advice, "\n"), "npm install -g pnpm") {
		t.Errorf("%+v", d)
	}
}

// A script inside the project runs pnpm: adding pnpm to package.json isn't the way to get it.
func TestScriptRunsMissingManager(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{
		"package.json": `{"name":"root","packageManager":"pnpm@10.33.0","scripts":{"build":"pnpm -r build"}}`, "pnpm-lock.yaml": ""}))
	onlyTools(t, "npm")
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "run", "build"}}, &Result{Exit: 127, Out: "\n> root@0.0.0 build\n> pnpm -r build\n\nsh: 1: pnpm: not found\n"})
	if len(d.Fixes) != 1 || !strings.Contains(d.Fixes[0].Desc, "npm install -g pnpm@10.33.0") || strings.Contains(strings.Join(d.Advice, " "), "--save-dev") {
		t.Errorf("%+v", d)
	}
}

// The wrong package manager for the project, in each one's own words. Printed on 2026-12-30 by
// npm 10.9 and yarn 1.22 in public projects.
func TestWrongPackageManager(t *testing.T) {
	pnpm := map[string]string{"package.json": `{"packageManager":"pnpm@10.33.0"}`, "pnpm-lock.yaml": ""}
	lock := map[string]string{"package.json": `{}`, "pnpm-lock.yaml": ""}
	for _, c := range []struct {
		name, out string
		cmd       []string
		files     map[string]string
		want, fix string
	}{
		{"workspace:", "npm error code EUNSUPPORTEDPROTOCOL\nnpm error Unsupported URL Type \"workspace:\": workspace:*\n", []string{"npm", "install"}, pnpm, "npm can't install this project: it's made for pnpm", "pnpm install"},
		{"catalog:", "npm error code EUNSUPPORTEDPROTOCOL\nnpm error Unsupported URL Type \"catalog:\": catalog:\n", []string{"npm", "install"}, lock, "made for pnpm", "pnpm install"},
		{"edgesOut", "npm error Cannot read properties of null (reading 'edgesOut')\nnpm error A complete log of this run can be found in: /home/runner/.npm/_logs/a.log\n", []string{"npm", "install"}, lock, "made for pnpm", "pnpm install"},
		{"only-allow", "║   Use \"pnpm install\" for installation in this project.      ║\n║   If you don't have pnpm, install it via \"npm i -g pnpm\".   ║\nnpm error code 1\nnpm error command sh -c npx only-allow pnpm\n", []string{"npm", "install"}, lock, "made for pnpm", "pnpm install"},
		{"yarn 1 for a yarn 4 project", "error This project's package.json defines \"packageManager\": \"yarn@4.10.3\". However the current global version of Yarn is 1.22.22.\n\nPresence of the \"packageManager\" field indicates that the project is meant to be used with Corepack, a tool included by default with all official Node.js distributions starting from 16.9 and 14.19.\n", []string{"yarn", "install"},
			map[string]string{"package.json": `{"packageManager":"yarn@4.10.3"}`}, "wants yarn 4.10.3, and the yarn here is 1.22.22", "corepack yarn install"},
	} {
		testkit.InDir(t, testkit.Setup(t, c.files))
		onlyTools(t, "npm", "pnpm", "yarn", "corepack")
		tgt := &Target{Lang: "node", Cmd: c.cmd}
		d := Diagnose(tgt, &Result{Exit: 1, Out: c.out})
		if !strings.Contains(d.Cause, c.want) || len(d.Fixes) != 1 {
			t.Errorf("%s: %+v", c.name, d)
			continue
		}
		if err := d.Fixes[0].Apply(); err != nil || strings.Join(tgt.Cmd, " ") != c.fix {
			t.Errorf("%s: runs %v (%v), want %s", c.name, tgt.Cmd, err, c.fix)
		}
	}
}

// npm's edgesOut error in a project that is npm's own has another cause: don't blame the tool.
func TestEdgesOutInNpmProject(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{}`, "package-lock.json": "{}"}))
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "install"}}, &Result{Exit: 1, Out: "npm error Cannot read properties of null (reading 'edgesOut')\n"})
	if strings.Contains(d.Cause, "made for") {
		t.Errorf("%+v", d)
	}
}

// The package that brings a command often has another name.
func TestToolPackageNames(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"scripts":{"build":"dotenv -c -- turbo run build"}}`}))
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "run", "build"}}, &Result{Exit: 127, Out: "\n> rallly@4.18.0 build\n> dotenv -c -- turbo run build\n\nsh: 1: dotenv: not found\n"})
	if !strings.Contains(strings.Join(d.Advice, "\n"), "dotenv-cli") {
		t.Errorf("%+v", d)
	}
}

// pytest isn't a program people install on its own: it belongs in the project's environment.
func TestMissingPythonTool(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"pyproject.toml": "[project]\nname = \"x\"\n", "tests/test_a.py": ""}))
	onlyTools(t, "python3")
	d := Diagnose(&Target{Lang: "python", Cmd: []string{"pytest"}}, &Result{Exit: 127, StartErr: exec.ErrNotFound})
	if len(d.Fixes) != 1 || !strings.Contains(d.Fixes[0].Desc, "pip install pytest") || d.Fixes[0].Does != checks.Installs {
		t.Errorf("%+v", d)
	}
}

// When the project's environment has it, run that one.
func TestPythonToolInVenv(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{".venv/bin/python": "", ".venv/bin/pytest": "", ".venv/Scripts/python.exe": "", ".venv/Scripts/pytest.exe": ""}))
	onlyTools(t, "python3")
	tgt := &Target{Lang: "python", Cmd: []string{"pytest", "-q"}}
	d := Diagnose(tgt, &Result{Exit: 127, StartErr: exec.ErrNotFound})
	if len(d.Fixes) != 1 || !d.Fixes[0].Safe {
		t.Fatalf("%+v", d)
	}
	if d.Fixes[0].Apply(); !strings.Contains(filepath.ToSlash(tgt.Cmd[0]), ".venv/") || tgt.Cmd[len(tgt.Cmd)-1] != "-q" {
		t.Errorf("runs %v", tgt.Cmd)
	}
}

// Pasted into unbotch explain, with no command and no project around it.
func TestExplainWrongManager(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"a.txt": ""}))
	d := Diagnose(&Target{}, &Result{Exit: 1, Out: "npm error code EUNSUPPORTEDPROTOCOL\nnpm error Unsupported URL Type \"workspace:\": workspace:*\n"})
	if !strings.Contains(d.Cause, "made for pnpm, yarn or bun") {
		t.Errorf("%+v", d)
	}
}
