package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// Typos people make in package names are caught; real packages a letter away aren't.
func TestLikelyTypo(t *testing.T) {
	for name, want := range map[string]string{
		"reqeusts": "requests", "requets": "requests", "flsk": "flask", "expresss": "express", "expres": "express",
		"pandsa": "pandas", "numpi": "numpy", "djnago": "django", "mongose": "mongoose", "axois": "axios",
		// real packages, or names that aren't close
		"requests": "", "preact": "", "dotenvx": "", "react-dnd": "", "attr": "", "redux": "", "redis": "",
		"pyarrow": "", "httpie": "", "jwt": "", "nest": "next", "left-pad": "", "reacts": "",
	} {
		popular := popularNpm
		if _, ok := map[string]bool{"reqeusts": true, "requets": true, "flsk": true, "pandsa": true, "numpi": true, "djnago": true,
			"requests": true, "attr": true, "pyarrow": true, "httpie": true, "jwt": true}[name]; ok {
			popular = popularPy
		}
		if got := likelyTypo(name, popular); got != want {
			t.Errorf("likelyTypo(%q) = %q, want %q", name, got, want)
		}
	}
}

// A typo'd import, package name or requirement never ends in installing the typo. Real
// output: Python 3.13, Node 22.24, npm 10.9, pip 24.
func TestTypoNeverInstalled(t *testing.T) {
	pyCrash := "Traceback (most recent call last):\n  File \"/tmp/rq.py\", line 1, in <module>\n    import reqeusts\nModuleNotFoundError: No module named 'reqeusts'\n"
	nodeCrash := "node:internal/modules/cjs/loader:1433\n  throw err;\n  ^\n\nError: Cannot find module 'expres'\nRequire stack:\n- /app/index.js\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		tg    *Target
		out   string
		want  []string
		fixes int  // how many fixes may be offered
		safe  bool // whether a fix may run under -y
	}{
		{"import reqeusts", map[string]string{"rq.py": "import reqeusts\n"}, &Target{Lang: "python", Cmd: []string{"python3", "rq.py"}}, pyCrash,
			[]string{`one letter off requests`, "fix the import to requests", "look-alike"}, 0, false},
		{"flsk in requirements.txt", map[string]string{"requirements.txt": "flsk\n", "app.py": "from flask import Flask\n"},
			&Target{Lang: "python", Cmd: []string{"python3", "app.py"}}, "ModuleNotFoundError: No module named 'flask'\n",
			[]string{`requirements.txt:1 lists "flsk", which looks like a misspelling of flask`}, 0, false},
		{"pip install of a typo", map[string]string{"requirements.txt": "reqeusts\n"}, &Target{Lang: "python", Cmd: []string{"pip", "install", "-r", "requirements.txt"}},
			"ERROR: Could not find a version that satisfies the requirement reqeusts (from versions: none)\nERROR: No matching distribution found for reqeusts\n",
			[]string{"pip can't find a package called reqeusts", "one letter off requests", "fix the name to requests"}, 0, false},
		{"require('expres')", map[string]string{"package.json": `{"name":"x","dependencies":{}}`, "index.js": "require('expres')\n"},
			&Target{Lang: "node", Cmd: []string{"node", "index.js"}}, nodeCrash,
			[]string{"one letter off express", `fix the require or import to "express"`}, 0, false},
		{"expresss@^5.1.0", map[string]string{"package.json": `{"name":"x","dependencies":{"expresss":"^5.1.0"}}`},
			&Target{Lang: "node", Cmd: []string{"npm", "install"}},
			"npm error code ETARGET\nnpm error notarget No matching version found for expresss@^5.1.0.\nnpm error notarget In most cases you or one of your dependencies are requesting\n",
			[]string{"one letter off express", "the name is probably the typo", "fix the name in package.json to express"}, 1, false},
		{"a look-alike beside a real missing package", map[string]string{"requirements.txt": "flask\nreqeusts\n", "app.py": "from flask import Flask\n"},
			&Target{Lang: "python", Cmd: []string{"python3", "app.py"}}, "ModuleNotFoundError: No module named 'flask'\n",
			[]string{"also list reqeusts (requests?)"}, 1, false},
		{"the plain case still installs", map[string]string{"requirements.txt": "flask\n", "app.py": "from flask import Flask\n"},
			&Target{Lang: "python", Cmd: []string{"python3", "app.py"}}, "ModuleNotFoundError: No module named 'flask'\n",
			[]string{"flask is listed in requirements.txt"}, 1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			testkit.InDir(t, testkit.Setup(t, c.files))
			d := Diagnose(c.tg, &Result{Exit: 1, Out: c.out})
			text := upkit.DiagText(d)
			for _, w := range c.want {
				if !strings.Contains(text, w) {
					t.Errorf("missing %q:\n%s", w, text)
				}
			}
			if len(d.Fixes) > c.fixes {
				t.Errorf("want at most %d fixes, got %d:\n%s", c.fixes, len(d.Fixes), text)
			}
			for _, f := range d.Fixes {
				if f.Safe != c.safe {
					t.Errorf("fix %q: Safe=%v, want %v", f.Desc, f.Safe, c.safe)
				}
				if strings.Contains(f.Desc, "reqeusts") || strings.Contains(f.Desc, "expres ") || strings.HasSuffix(f.Desc, "expres") {
					t.Errorf("a fix installs the typo: %q", f.Desc)
				}
			}
		})
	}
}

// The typo in both the import and requirements.txt: no install of either.
func TestTypoInImportAndRequirements(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"requirements.txt": "reqeusts\n", "app.py": "import reqeusts\n"}))
	d := Diagnose(&Target{Lang: "python", Cmd: []string{"python3", "app.py"}}, &Result{Exit: 1, Out: "ModuleNotFoundError: No module named 'reqeusts'\n"})
	if text := upkit.DiagText(d); len(d.Fixes) != 0 || !strings.Contains(text, "one letter off requests") {
		t.Errorf("want no install, and the name it was meant to be:\n%s", text)
	}
}
