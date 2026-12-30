package plan

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Fresh projects from the official starters (December 2026), and the one-file projects people
// learning to code make. package.json files are the scaffolders' own, trimmed to what the
// scan reads.
func TestScanStarters(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  Part
		no    string // a step that must not be there
	}{
		{"Astro (npm create astro, minimal)", map[string]string{
			"package.json":     `{"name":"astro-app","scripts":{"dev":"astro dev","build":"astro build","preview":"astro preview","astro":"astro"},"dependencies":{"astro":"^7.5.4"}}`,
			"astro.config.mjs": "import { defineConfig } from 'astro/config';\nexport default defineConfig({});\n"},
			Part{Install: "npm install", Run: "npm run dev", Port: 4321}, "build"},
		{"React Router (create-react-router): its dev server builds as it goes", map[string]string{
			"package.json": `{"name":"rr-app","scripts":{"build":"react-router build","dev":"react-router dev","start":"react-router-serve ./build/server/index.js"},` +
				`"dependencies":{"react-router":"^8.5.5","react":"^19.3.1"},"devDependencies":{"@react-router/dev":"^8.5.5","vite":"^8.0.3"}}`},
			Part{Install: "npm install", Run: "npm run dev", Port: 5173}, "build"},
		{"Express's hello world: no start script", map[string]string{
			"package.json": `{"name":"express-hello","version":"1.0.0","main":"index.js","scripts":{"test":"echo \"Error: no test specified\" && exit 1"},"dependencies":{"express":"^5.1.0"}}`,
			"index.js":     "const express = require('express')\nconst app = express()\nconst port = 3000\n\napp.get('/', (req, res) => {\n  res.send('Hello World!')\n})\n\napp.listen(port, () => {\n  console.log(`Example app listening on port ${port}`)\n})\n"},
			Part{Install: "npm install", Run: "node index.js", Port: 3000}, "test"},
		{"a Python script with requirements.txt and no __main__", map[string]string{
			"requirements.txt": "rich\n", "main.py": "from rich import print\nprint('[bold]Hello[/bold]')\n"},
			Part{Install: "pip install -r requirements.txt", Run: "python main.py"}, ""},
		{"one Python file, nothing else", map[string]string{"hello.py": "print('hi')\n"},
			Part{Run: "python hello.py"}, ""},
		{"one JavaScript file, nothing else", map[string]string{"script.js": "console.log('hi')\n"},
			Part{Run: "node script.js"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			pl := ScanProject(testkit.Setup(t, c.files))
			if len(pl.Parts) != 1 {
				t.Fatalf("want one part:\n%s", pl.RunMD())
			}
			wantPart(t, pl.Parts[0], c.want)
			if c.no != "" {
				for _, f := range pl.Parts[0].fields() {
					if f[0] == c.no {
						t.Errorf("want no %s step, got %v", c.no, f)
					}
				}
			}
		})
	}
}

// A package with a main file that only exports things is still a library, not a server.
func TestScanMainThatIsALibrary(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"package.json": `{"name":"left-pad","main":"index.js"}`, "index.js": "module.exports = (s, n) => s.padStart(n)\n"}))
	if len(pl.Parts) != 0 {
		t.Errorf("a library has nothing to run:\n%s", pl.RunMD())
	}
}

// A plain web page: say how to open it, and don't run its script with Node.
func TestScanWebPage(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"index.html": "<!DOCTYPE html><html><body><script src=\"script.js\"></script></body></html>\n",
		"script.js":  "document.getElementById('b').onclick = () => alert('hi')\n", "style.css": "body{}\n"}))
	if len(pl.Parts) != 0 || !strings.Contains(pl.Text, "open index.html in a browser") || !strings.Contains(pl.Text, "http.server") {
		t.Errorf("want no part and how to open it:\n%s\n%s", pl.RunMD(), pl.Text)
	}
}

// Two scripts, neither the obvious one: no guess.
func TestScanTwoScripts(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{"a.py": "print(1)\n", "b.py": "print(2)\n"}))
	if len(pl.Parts) != 0 {
		t.Errorf("which one runs isn't clear:\n%s", pl.RunMD())
	}
}
