package rules

import (
	"errors"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// npm run dev in the folder above the project (real output, npm 10.9): cd, not "fix the path".
func TestRunFromWrongFolder(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{"frontend/package.json": `{"name":"frontend","scripts":{"dev":"vite"}}`, "README.md": "# portfolio\n"})
	testkit.InDir(t, dir)
	out := "npm error code ENOENT\nnpm error syscall open\nnpm error path " + dir + "/package.json\nnpm error errno -2\n" +
		"npm error enoent Could not read package.json: Error: ENOENT: no such file or directory, open '" + dir + "/package.json'\n" +
		"npm error enoent This is related to npm not being able to find a file.\n"
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"npm", "run", "dev"}}, &Result{Exit: 254, Out: out})
	text := upkit.DiagText(d)
	for _, w := range []string{"no package.json in this folder", "package.json is in frontend/", "cd frontend"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q:\n%s", w, text)
		}
	}
	if strings.Contains(text, "change the path in your code") {
		t.Errorf("it isn't the code's path:\n%s", text)
	}
}

// A package.json name one letter off: say which, and don't offer an install that fails on it.
func TestPackageNameTypo(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{
		"package.json": `{"name":"express-hello","main":"index.js","scripts":{"start":"node index.js"},"dependencies":{"expresss":"^5.1.0"}}`,
		"index.js":     "const express = require('express')\n"}))
	out := "node:internal/modules/cjs/loader:1433\n  throw err;\n  ^\n\nError: Cannot find module 'express'\nRequire stack:\n- /tmp/bb/npm-typo/index.js\n"
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"node", "index.js"}}, &Result{Exit: 1, Out: out})
	if text := upkit.DiagText(d); !strings.Contains(text, `lists "expresss", which looks like a typo for express`) || len(d.Fixes) != 0 {
		t.Errorf("want the typo named, and no install:\n%s", text)
	}
}

// A typed command one letter off, or two letters swapped, from an installed tool.
func TestCommandTypo(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	for typo, want := range map[string]string{"nmp": "npm", "ndoe": "node", "giit": "git"} {
		if !checks.Has(want) {
			continue
		}
		tg := &Target{Cmd: []string{typo, "run", "dev"}}
		d := Diagnose(tg, &Result{Exit: -1, StartErr: errors.New("executable file not found in $PATH")})
		if len(d.Fixes) != 1 || !strings.Contains(upkit.DiagText(d), want+" is installed: a typo?") {
			t.Errorf("%s: want a fix to %s:\n%s", typo, want, upkit.DiagText(d))
			continue
		}
		d.Fixes[0].Apply()
		if tg.Cmd[0] != want {
			t.Errorf("%s: fix made %v", typo, tg.Cmd)
		}
	}
}
