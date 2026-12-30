package run

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Plain unbotch in a fresh starter or a beginner's folder: the command that really starts it.
func TestDetectStarters(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string // the end of the command
	}{
		{"Flask's quickstart has no app.run(): python app.py would only define it", map[string]string{
			"app.py": "from flask import Flask\n\napp = Flask(__name__)\n\n@app.route(\"/\")\ndef hello_world():\n    return \"<p>Hello, World!</p>\"\n"},
			"-m flask --app app run"},
		{"a Flask app that starts itself", map[string]string{
			"app.py": "from flask import Flask\napp = Flask(__name__)\n\nif __name__ == \"__main__\":\n    app.run(debug=True)\n"},
			"app.py"},
		{"FastAPI's first steps: main.py with app = FastAPI()", map[string]string{
			"main.py": "from fastapi import FastAPI\n\napp = FastAPI()\n\n\n@app.get(\"/\")\ndef read_root():\n    return {\"Hello\": \"World\"}\n"},
			"-m uvicorn main:app --reload"},
		{"a Flask app with another name", map[string]string{"app.py": "import flask\nserver = flask.Flask(__name__)\n"},
			"-m flask --app app:server run"},
		{"Spring Boot with Gradle: the task is bootRun", map[string]string{
			"build.gradle": "plugins {\n\tid 'java'\n\tid 'org.springframework.boot' version '3.5.7'\n}\n", "gradlew": "#!/bin/sh\n"},
			"bootRun"},
		{"one file with another name", map[string]string{"hello.py": "print('hi')\n"}, "hello.py"},
		{"one Elixir file", map[string]string{"hello.exs": "IO.puts(1)\n"}, "elixir hello.exs"},
		{"one Haskell file", map[string]string{"hello.hs": "main = print 1\n"}, "runghc hello.hs"},
		{"one Dart file", map[string]string{"hello.dart": "void main() {}\n"}, "dart run hello.dart"},
		{"one R file", map[string]string{"plot.R": "print(1)\n"}, "Rscript plot.R"},
		{"a Phoenix app", map[string]string{"mix.exs": "{:phoenix, \"~> 1.8\"}\nmod: {A, []}\n"}, "mix phx.server"},
		{"a Zig project", map[string]string{"build.zig": "b.addExecutable(.{});\nb.step(\"run\", \"\");"}, "zig build run"},
	} {
		t.Run(c.name, func(t *testing.T) {
			testkit.InDir(t, testkit.Setup(t, c.files))
			tg, err := Resolve(nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(tg.Cmd, " "); !strings.HasSuffix(got, c.want) {
				t.Errorf("got %q, want it to end %q", got, c.want)
			}
		})
	}
}

// Nothing to start: say what the folder is, or where the project is.
func TestDetectNothingHere(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"a web page", map[string]string{"index.html": "<html></html>\n", "script.js": "alert(1)\n"},
			[]string{"web page", "open index.html in your browser", "http.server"}},
		{"run from the folder above the project", map[string]string{
			"frontend/package.json": `{"name":"frontend","scripts":{"dev":"vite"},"devDependencies":{"vite":"^8"}}`, "README.md": "# my app\n"},
			[]string{"frontend/ has a project", "cd frontend"}},
		{"two projects below", map[string]string{
			"client/package.json": `{"name":"client","scripts":{"dev":"vite"},"devDependencies":{"vite":"^8"}}`,
			"server/package.json": `{"name":"server","scripts":{"start":"node index.js"},"dependencies":{"express":"^5"}}`},
			[]string{"2 folders inside have projects", "unbotch up"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			testkit.InDir(t, testkit.Setup(t, c.files))
			_, err := Resolve(nil)
			if err == nil {
				t.Fatal("want an error")
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("missing %q in:\n%s", w, err)
				}
			}
		})
	}
}
