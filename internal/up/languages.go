package up

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/term"
)

// What unbotch up does before a part's own commands, for the languages that need something:
// Python's virtual environment, and the Maven and Gradle wrappers.

// kindOf names the language behind a command unbotch up can run.
var kindOf = map[string]string{
	"npm": "node", "npx": "node", "yarn": "node", "pnpm": "node", "bun": "node", "node": "node",
	"go":     "go",
	"python": "python", "python3": "python", "uvicorn": "python", "flask": "python", "fastapi": "python", "gunicorn": "python",
	"hypercorn": "python", "daphne": "python", "streamlit": "python", "celery": "python", "uv": "python", "poetry": "python", "pipenv": "python",
	"mvn": "java", "mvnw": "java", "gradle": "java", "gradlew": "java", "java": "java",
	"cargo": "rust",
	"ruby":  "ruby", "bundle": "ruby", "rails": "ruby", "rackup": "ruby", "puma": "ruby", "jekyll": "ruby",
	"dotnet": "dotnet",
	"php":    "php", "composer": "php", "symfony": "php",
}

// partKind says whether unbotch up can run a part: by its run command.
func partKind(p *plan.Part) string {
	f := strings.Fields(p.Run + " x")
	if k := kindOf[checks.ToolName(f[0])]; k != "" {
		return k
	}
	switch l := checks.LangOfCmd(f); l {
	case "elixir", "dart", "scala", "swift", "zig", "haskell", "clojure", "perl", "lua", "r", "c":
		return l
	}
	if ownProgram.MatchString(f[0]) {
		return "c" // what its build made: C and C++ mostly
	}
	return ""
}

// ownProgram is a program in the project itself, like ./build/server. A script says its kind.
var ownProgram = regexp.MustCompile(`^\./(?:[\w.-]+/)*[\w-]+$`)

// builtProgram finds the program a build made when it isn't where run says: Visual Studio puts it
// in Debug, some projects in bin, and Windows names it .exe.
func builtProgram(dir, run, goos string) string {
	f := strings.Fields(run + " ")
	if len(f) == 0 || !ownProgram.MatchString(f[0]) {
		return run
	}
	rel := strings.TrimPrefix(f[0], "./")
	folder, name := filepath.Split(filepath.FromSlash(rel))
	exts := []string{""}
	if goos == "windows" {
		exts = []string{".exe", ".bat", ".cmd"}
	}
	for _, in := range []string{folder, folder + "Debug", folder + "Release", folder + "bin", folder + "bin/Debug", "build/bin", "build/bin/Debug", "bin"} {
		for _, e := range exts {
			at := filepath.Join(filepath.FromSlash(in), name+e)
			if st, err := os.Stat(filepath.Join(dir, at)); err != nil || st.IsDir() {
				continue
			}
			if at = filepath.ToSlash(at); goos == "windows" {
				at = strings.ReplaceAll(at, "/", `\`)
			} else {
				at = "./" + at
			}
			return at + strings.TrimPrefix(run, f[0])
		}
	}
	return run
}

// inTurn builds .NET parts before they start when there are several. dotnet run builds too, and
// parts that share a project would write the same files at the same time.
func inTurn(parts []*plan.UpPart) {
	var net []*plan.UpPart
	for _, p := range parts {
		if m := checks.Find(`^dotnet run( --project \S+)?$`, p.Run); p.Kind == "dotnet" && p.Build == "" && m != nil {
			net = append(net, p)
		}
	}
	if len(net) < 2 {
		return
	}
	for _, p := range net {
		p.Build = "dotnet build" + strings.TrimPrefix(strings.TrimPrefix(p.Run, "dotnet run"), " --project")
		p.Run = "dotnet run --no-build" + strings.TrimPrefix(p.Run, "dotnet run")
	}
}

// each changes every command of a part.
func each(p *plan.UpPart, change func(string) string) {
	for _, c := range []*string{&p.Install, &p.Build, &p.Test, &p.Run} {
		*c = change(*c)
	}
	setup := append([]string{}, p.Setup...)
	for i := range setup {
		setup[i] = change(setup[i])
	}
	p.Setup = setup
}

// getReady makes a part's commands work on this machine, before anything checks or runs them.
// It changes only this run, never RUN.md.
func getReady(p *plan.UpPart) {
	switch p.Kind {
	case "python":
		usePython(p)
	case "php":
		if plan.HasAppKey(p.Dir) {
			p.Setup = without(p.Setup, keyGenerate)
		}
	case "java":
		if regexp.MustCompile(`\bspring-boot:run\b|\bbootRun\b`).MatchString(p.Run) && regexp.MustCompile(`^\S+ (?:package|build)$`).MatchString(p.Build) {
			p.Build = "" // running it builds it, without stopping at a failing test
		}
		each(p, func(c string) string { return wrapperHere(c, p.Dir, runtime.GOOS) })
	}
}

// ownEnv: uv, Poetry and Pipenv keep a virtual environment themselves.
var ownEnv = regexp.MustCompile(`^(?:uv|poetry|pipenv)\b`)

// venvIn is the virtual environment in dir, "" when there's none.
func venvIn(dir string) string {
	for _, d := range []string{".venv", "venv", "env"} {
		if v := filepath.Join(dir, d); checks.Exists(filepath.Join(v, "pyvenv.cfg")) {
			return v
		}
	}
	return ""
}

// venvBin is where an environment keeps its programs.
func venvBin(v string) string {
	if runtime.GOOS == "windows" && !checks.Exists(filepath.Join(v, "bin")) { // MSYS2's Python uses bin
		return filepath.Join(v, "Scripts")
	}
	return filepath.Join(v, "bin")
}

// venvFor is the environment a part's commands run in: the active one, the part's own, or the
// project's. When there's none it's the .venv unbotch up will make. "" when the part's own tool
// looks after it, or it installs nothing.
func venvFor(p *plan.UpPart) string {
	if ownEnv.MatchString(p.Install) || ownEnv.MatchString(p.Run) || os.Getenv("VIRTUAL_ENV") != "" || os.Getenv("CONDA_PREFIX") != "" {
		return ""
	}
	for d := p.Dir; ; d = filepath.Dir(d) {
		if v := venvIn(d); v != "" {
			return v
		}
		if p.Root == "" || filepath.Clean(d) == filepath.Clean(p.Root) || filepath.Dir(d) == d {
			break
		}
	}
	if p.Install == "" {
		return ""
	}
	return filepath.Join(p.Dir, ".venv")
}

// usePython puts the part's virtual environment first on its PATH, as activating it does.
func usePython(p *plan.UpPart) {
	if v := venvFor(p); v != "" {
		p.Venv = v
		p.Env = setVar(p.Env, "VIRTUAL_ENV", v)
		p.Env = setVar(p.Env, "PATH", venvBin(v)+string(os.PathListSeparator)+os.Getenv("PATH"))
		return
	}
	if !checks.Has("python") && checks.Has("python3") { // Debian and macOS have only python3
		each(p, func(c string) string { return regexp.MustCompile(`^python\s`).ReplaceAllString(c, "python3 ") })
	}
}

// fromPackages are the programs a Python project's own packages bring: they're in its
// environment once it's installed, so they needn't be on PATH before that.
var fromPackages = map[string]bool{"python": true, "pip": true, "pytest": true, "uvicorn": true, "flask": true, "fastapi": true,
	"gunicorn": true, "hypercorn": true, "daphne": true, "streamlit": true, "celery": true, "alembic": true, "django-admin": true}

// makeVenv makes the part's virtual environment when it's missing. It says whether it's there.
func makeVenv(p *plan.UpPart) bool {
	if p.Venv == "" || checks.Exists(filepath.Join(p.Venv, "pyvenv.cfg")) {
		return true
	}
	rel, err := filepath.Rel(p.Dir, p.Venv)
	if err != nil {
		rel = p.Venv
	}
	plan.UpSay(p, "install", "making a virtual environment, "+filepath.ToSlash(rel))
	out, err := checks.Quiet(2*time.Minute, nil, checks.Python(), "-m", "venv", p.Venv)
	if err == nil && checks.Exists(filepath.Join(p.Venv, "pyvenv.cfg")) {
		return true
	}
	why := "Python couldn't make a virtual environment"
	if strings.Contains(out, "ensurepip is not available") {
		why += ": this system keeps that in its own package. On Debian and Ubuntu: sudo apt install python3-venv"
	}
	plan.UpSay(p, "install", term.Red(why))
	os.Remove(filepath.Join(p.Venv, "pyvenv.cfg")) // half made: the next run must try again
	return false
}

var wrapperCmd = regexp.MustCompile(`^((?:\.\./)+|\./)(mvnw|gradlew)\b`)

// wrapperHere makes a Maven or Gradle wrapper command work here: Windows runs the .cmd or .bat
// beside it, and a wrapper that lost its executable bit, as after a zip download, runs through sh.
func wrapperHere(cmd, dir, goos string) string {
	m := wrapperCmd.FindStringSubmatch(cmd)
	if m == nil {
		return cmd
	}
	rest := cmd[len(m[0]):]
	if goos == "windows" {
		ext := map[string]string{"mvnw": ".cmd", "gradlew": ".bat"}[m[2]]
		return strings.ReplaceAll(m[1], "/", `\`) + m[2] + ext + rest
	}
	if st, err := os.Stat(filepath.Join(dir, m[1], m[2])); err == nil && st.Mode()&0o111 == 0 {
		return "sh " + cmd
	}
	return cmd
}

// movePort is how a framework takes another port without the code reading PORT: a setting it
// reads itself, or an argument. how is "" when it has none.
func movePort(p *plan.UpPart, port int) (how string, apply func()) {
	n := strconv.Itoa(port)
	env := func(k string) (string, func()) {
		return fmt.Sprintf("with %s=%s, which it reads", k, n), func() { p.Env = setVar(p.Env, k, n) }
	}
	has := func(re string) bool { return regexp.MustCompile(re).MatchString(p.Run) }
	switch {
	case has(`--port|\s-p\s`):
		return "", nil
	case has(`\bspring-boot:run\b|\bbootRun\b`):
		return env("SERVER_PORT")
	case has(`\bflask\b.*\srun\b`):
		return env("FLASK_RUN_PORT")
	case has(`(?:^|\s)uvicorn\s`):
		return "with --port " + n, func() { p.Run += " --port " + n }
	case has(`\brails (?:server|s)\s*$|\b(?:puma|rackup)\s*$`):
		return "with -p " + n, func() { p.Run = strings.TrimSpace(p.Run) + " -p " + n }
	case has(`^dotnet run(?: --project \S+)?\s*$`):
		return "with --urls http://localhost:" + n, func() { p.Run = strings.TrimSpace(p.Run) + " -- --urls http://localhost:" + n }
	case has(`\bjekyll (?:serve|s)\b`):
		return "with --port " + n, func() { p.Run += " --port " + n }
	case has(`\bartisan serve\b`):
		return "with --port=" + n, func() { p.Run += " --port=" + n }
	case has(phpServer.String()):
		return "with php -S on port " + n, func() { p.Run = phpServer.ReplaceAllString(p.Run, "${1}"+n) }
	case has(`^morbo \S+$`):
		return "with -l http://*:" + n, func() { p.Run = strings.Replace(p.Run, "morbo ", "morbo -l http://*:"+n+" ", 1) }
	case has(`^plackup \S+$`):
		return "with -p " + n, func() { p.Run = strings.Replace(p.Run, "plackup ", "plackup -p "+n+" ", 1) }
	case has(`^lein ring server(?:-headless)?$`):
		return "with lein ring server " + n, func() { p.Run += " " + n }
	case has(`\bport=\d+\)`) && strings.HasPrefix(p.Run, "Rscript -e"):
		return "with port=" + n, func() { p.Run = regexp.MustCompile(`\bport=\d+\)`).ReplaceAllString(p.Run, "port="+n+")") }
	case has(`\bmanage\.py runserver\s*$`):
		return "with runserver " + n, func() { p.Run = strings.TrimSpace(p.Run) + " " + n }
	}
	return "", nil
}

// keyGenerate is Laravel's step that makes the app's key and writes it to .env.
const keyGenerate = "php artisan key:generate"

var phpServer = regexp.MustCompile(`(\bphp -S [\w.]+:)\d+`)

func without(list []string, drop string) []string {
	var out []string
	for _, s := range list {
		if s != drop {
			out = append(out, s)
		}
	}
	return out
}

// leftEmpty lists the names .env leaves for the user to fill in: not a key a setup step makes.
func leftEmpty(parts []*plan.UpPart, env, example string) []string {
	names := emptyInBoth(env, example)
	if e := checks.ParseEnvFile(env); e["FILESYSTEM_DISK"] != "" && e["FILESYSTEM_DISK"] != "s3" { // Laravel's storage
		for _, n := range names {
			if strings.HasPrefix(n, "AWS_") {
				names = without(names, n)
			}
		}
	}
	for _, p := range parts {
		if checks.Contains(p.Setup, keyGenerate) && filepath.Dir(env) == filepath.Clean(p.Dir) {
			names = without(names, "APP_KEY")
		}
	}
	return names
}
