package up

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

func pyPart(dir, install, run string) *plan.UpPart {
	return &plan.UpPart{Part: &plan.Part{Name: "api", Folder: "api", Install: install, Run: run}, Kind: "python", Dir: filepath.Join(dir, "api"), Root: dir}
}

func noActiveEnv(t *testing.T) {
	t.Setenv("VIRTUAL_ENV", "")
	t.Setenv("CONDA_PREFIX", "")
}

func TestPartKind(t *testing.T) {
	for run, want := range map[string]string{"npm start": "node", "go run .": "go", "uv run flask run": "python", "python manage.py runserver": "python",
		"../mvnw spring-boot:run": "java", "./gradlew bootRun": "java", "cargo run": "rust", "rails server": "ruby", "bundle exec puma": "ruby", "ruby bin/rails server": "ruby", "php artisan serve": "php", "dotnet run": "dotnet", "mix phx.server": "elixir", "dart run bin/a.dart": "dart", "flutter run": "dart", "sbt run": "scala", "swift run App": "swift", "zig build run": "zig", "stack run a": "haskell", "lein run": "clojure", "morbo a.pl": "perl", "lapis server": "lua", `Rscript -e "shiny::runApp()"`: "r", "ocaml a.ml": "", "./build/src/webd": "c", "make run": "c", "./webd": "c", "./start.sh": "", "": ""} {
		if got := partKind(&plan.Part{Run: run}); got != want {
			t.Errorf("%q: %q, want %q", run, got, want)
		}
	}
}

// Which virtual environment a Python part runs in.
func TestVenvFor(t *testing.T) {
	noActiveEnv(t)
	dir := testkit.Setup(t, map[string]string{"api/app.py": ""})
	own := filepath.Join(dir, "api", ".venv")
	if v := venvFor(pyPart(dir, "pip install -r requirements.txt", "flask run")); v != own {
		t.Errorf("none yet: it will be the part's own .venv, got %q", v)
	}
	if v := venvFor(pyPart(dir, "", "python app.py")); v != "" {
		t.Errorf("nothing to install: none is needed, got %q", v)
	}
	if v := venvFor(pyPart(dir, "uv sync", "uv run flask run")); v != "" {
		t.Errorf("uv keeps its own, got %q", v)
	}
	os.MkdirAll(filepath.Join(dir, "venv"), 0o755)
	if v := venvFor(pyPart(dir, "pip install -r requirements.txt", "flask run")); v != own {
		t.Errorf("a folder called venv without pyvenv.cfg isn't an environment, got %q", v)
	}
	os.WriteFile(filepath.Join(dir, "venv", "pyvenv.cfg"), nil, 0o600)
	if v := venvFor(pyPart(dir, "pip install -r requirements.txt", "flask run")); v != filepath.Join(dir, "venv") {
		t.Errorf("the project's own environment, a folder up, got %q", v)
	}
	t.Setenv("VIRTUAL_ENV", "/somewhere")
	if v := venvFor(pyPart(dir, "pip install -r requirements.txt", "flask run")); v != "" {
		t.Errorf("an active environment is used as it is, got %q", v)
	}
}

func TestWrapperHere(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{"mvnw": "#!/bin/sh\n", "gradlew": "#!/bin/sh\n", "api/pom.xml": ""})
	os.Chmod(filepath.Join(dir, "mvnw"), 0o644)
	os.Chmod(filepath.Join(dir, "gradlew"), 0o755)
	api := filepath.Join(dir, "api")
	cases := [][3]string{{"windows", "../mvnw spring-boot:run", `..\mvnw.cmd spring-boot:run`}, {"windows", "../../gradlew bootRun", `..\..\gradlew.bat bootRun`},
		{"windows", "mvn package", "mvn package"}}
	if runtime.GOOS != "windows" { // Windows has no executable bit
		cases = append(cases, [][3]string{{"linux", "../mvnw spring-boot:run", "sh ../mvnw spring-boot:run"}, {"linux", "../gradlew bootRun", "../gradlew bootRun"}}...)
	}
	for _, c := range cases {
		if got := wrapperHere(c[1], api, c[0]); got != c[2] {
			t.Errorf("%s %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// Running a Spring Boot part builds it, so the plain build step is dropped; another one isn't.
func TestSpringBuild(t *testing.T) {
	for build, want := range map[string]string{"mvn package": "", "mvn package -Pfrontend": "mvn package -Pfrontend"} {
		p := &plan.UpPart{Part: &plan.Part{Build: build, Run: "mvn spring-boot:run"}, Kind: "java"}
		if getReady(p); p.Build != want {
			t.Errorf("%q: %q, want %q", build, p.Build, want)
		}
	}
}

// A framework that takes its port from its own setting or argument can move off a busy one.
func TestMovePort(t *testing.T) {
	for run, want := range map[string][2]string{
		"./mvnw spring-boot:run":         {"./mvnw spring-boot:run", "SERVER_PORT=8001"},
		"flask --app app run":            {"flask --app app run", "FLASK_RUN_PORT=8001"},
		"uv run uvicorn m:app --reload":  {"uv run uvicorn m:app --reload --port 8001", ""},
		"python manage.py runserver":     {"python manage.py runserver 8001", ""},
		"uvicorn m:app --port 9000":      {"uvicorn m:app --port 9000", ""},
		"python manage.py runserver 900": {"python manage.py runserver 900", ""},
		"cargo run":                      {"cargo run", ""},
	} {
		p := &plan.UpPart{Part: &plan.Part{Run: run}}
		if how, apply := movePort(p, 8001); how != "" {
			apply()
		}
		if p.Run != want[0] || strings.Join(p.Env, " ") != want[1] {
			t.Errorf("%q: runs %q with %q", run, p.Run, p.Env)
		}
	}
}

// up makes a missing virtual environment, installs into it, runs the program with its Python,
// and doesn't install again the next time.
func TestUpPython(t *testing.T) {
	if !checks.Has("python3") && !checks.Has("python") {
		t.Skip("python not installed")
	}
	noActiveEnv(t)
	port := testkit.FreePort(t)
	runmd := fmt.Sprintf("# x\n\n## api\n- folder: api\n- install: pip install -r requirements.txt\n- run: python serve.py\n- port: %d\n", port)
	dir := testkit.Setup(t, map[string]string{"RUN.md": runmd, "api/requirements.txt": "", "api/serve.py": "import sys\nfrom http.server import HTTPServer, SimpleHTTPRequestHandler\n" +
		"print('own environment:', sys.prefix != sys.base_prefix, flush=True)\nHTTPServer(('127.0.0.1', " + fmt.Sprint(port) + "), SimpleHTTPRequestHandler).serve_forever()\n"})
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	if err := plan.Trust(dir, plan.TrustHash(dir, runmd)); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"making a virtual environment, .venv", "up to date"} {
		up, out := upkit.StartUp(t, dir, testkit.NewGroup())
		text := upkit.WaitOut(t, out, "api        ready", "own environment:")
		if !strings.Contains(text, want) || !strings.Contains(text, "own environment: True") {
			t.Errorf("run %d: want %q, in its own environment:\n%s", i+1, want, text)
		}
		tree := checks.ProcTree(up.Process.Pid)
		if testkit.Interrupt(up.Process.Pid) != nil {
			checks.StopTree(up.Process.Pid)
		}
		up.Wait()
		if left := upkit.Leftovers(tree, port); left != nil {
			t.Fatalf("left behind: %v", left)
		}
	}
}

// A CMake build puts the program where its generator likes: Visual Studio uses a Debug folder.
func TestBuiltProgram(t *testing.T) {
	for _, c := range []struct{ run, goos, file, want string }{
		{"./build/webd --port 80", "linux", "build/webd", "./build/webd --port 80"},
		{"./build/webd", "linux", "build/bin/webd", "./build/bin/webd"},
		{"./build/webd", "windows", "build/Debug/webd.exe", `build\Debug\webd.exe`},
		{"./build/src/webd", "windows", "build/src/webd.exe", `build\src\webd.exe`},
		{"./webd", "windows", "webd.exe", `webd.exe`},
		{"./build/webd", "linux", "", "./build/webd"},
		{"npm start", "linux", "", "npm start"},
	} {
		files := map[string]string{"README.md": ""}
		if c.file != "" {
			files[c.file] = "x"
		}
		if got := builtProgram(testkit.Setup(t, files), c.run, c.goos); got != c.want {
			t.Errorf("%s on %s with %s: %q, want %q", c.run, c.goos, c.file, got, c.want)
		}
	}
}

// .NET apps that share a project build it at the same time when each is started with dotnet run,
// and stop each other. Two or more are built one after another first.
func TestDotnetPartsBuildInTurn(t *testing.T) {
	part := func(kind, build, run string) *plan.UpPart {
		return &plan.UpPart{Kind: kind, Part: &plan.Part{Build: build, Run: run}}
	}
	a, b, c, d := part("dotnet", "", "dotnet run"), part("dotnet", "", "dotnet run --project src/Api/Api.csproj"), part("go", "", "go run ."), part("dotnet", "dotnet build", "dotnet watch")
	inTurn([]*plan.UpPart{a, b, c, d})
	for _, x := range []struct{ got, want string }{{a.Build, "dotnet build"}, {a.Run, "dotnet run --no-build"}, {b.Build, "dotnet build src/Api/Api.csproj"},
		{b.Run, "dotnet run --no-build --project src/Api/Api.csproj"}, {c.Run, "go run ."}, {d.Run, "dotnet watch"}} {
		if x.got != x.want {
			t.Errorf("%q, want %q", x.got, x.want)
		}
	}
	one := part("dotnet", "", "dotnet run")
	inTurn([]*plan.UpPart{one, c})
	if one.Run != "dotnet run" || one.Build != "" {
		t.Errorf("one part alone: %q %q", one.Build, one.Run)
	}
}
