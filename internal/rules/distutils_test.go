package rules

import (
	"strings"
	"testing"
)

// Real output: Python 3.13 in a venv with no setuptools, the code importing distutils itself,
// and a package in site-packages importing it.
const (
	distutilsOwn = "Traceback (most recent call last):\n  File \"/tmp/repro/du/app.py\", line 1, in <module>\n    from distutils.version import LooseVersion\nModuleNotFoundError: No module named 'distutils'\n"
	distutilsPkg = "Traceback (most recent call last):\n  File \"/tmp/repro/du/app2.py\", line 1, in <module>\n    import oldpkg\n  File \"/tmp/repro/du/.venv/lib/python3.13/site-packages/oldpkg/__init__.py\", line 1, in <module>\n    from distutils.version import LooseVersion\nModuleNotFoundError: No module named 'distutils'\n"
)

func TestNoDistutils(t *testing.T) {
	for _, c := range []ruleCase{
		{name: "own code", lang: "python", out: distutilsOwn, want: "Python 3.12 removed distutils, and this code still imports it", fix: "pip install setuptools"},
		{name: "a package", lang: "python", out: distutilsPkg, want: "the package oldpkg still imports it", fix: "pip install setuptools"},
		{name: "a package: upgrade it", lang: "python", out: distutilsPkg, want: "upgrade oldpkg", fix: "?"},
	} {
		t.Run(c.name, func(t *testing.T) { checkRule(t, c) })
	}
	d := Diagnose(&Target{Lang: "python", Cmd: []string{"python", "app.py"}}, &Result{Exit: 1, Out: distutilsOwn})
	if len(d.Fixes) != 1 || d.Fixes[0].Safe || !strings.Contains(d.Fixes[0].Keep, "pip uninstall setuptools") {
		t.Errorf("asked, since it installs, with how to undo it: %+v", d.Fixes)
	}
	if d := Diagnose(&Target{Lang: "python", Cmd: []string{"python", "app.py"}}, &Result{Exit: 1, Out: "ModuleNotFoundError: No module named 'requests'\n"}); strings.Contains(d.Cause, "distutils") {
		t.Errorf("another missing module isn't this rule's: %s", d.Cause)
	}
}
