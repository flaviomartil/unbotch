package run

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
)

var assign = regexp.MustCompile(`^[A-Za-z_]\w*=`)

func Resolve(args []string) (*rules.Target, error) {
	t := &rules.Target{}
	for len(args) > 0 && assign.MatchString(args[0]) {
		t.Env = append(t.Env, args[0])
		args = args[1:]
	}
	if len(args) == 0 {
		t.Auto = true
		return t, detectProject(t)
	}
	if st, err := os.Stat(args[0]); err == nil && !st.IsDir() {
		if fileTarget(t, args) {
			return t, nil
		}
	} else if filepath.Ext(args[0]) != "" && checks.LangOfExt(args[0]) != "" {
		msg := "no file called " + args[0]
		if n := checks.Closest(filepath.Base(args[0]), checks.FileNames(".")); n != "" {
			msg += ". Did you mean " + n + "?"
		}
		return nil, errors.New(msg)
	}
	t.Cmd = args
	t.Lang = checks.LangOfCmd(args)
	if s := shellScript(args); t.Lang == "" && s != "" {
		t.Lang = shellLang(s) // bash -c "npm ci && npm test" is a Node project's step
	}
	return t, nil
}

func fileTarget(t *rules.Target, args []string) bool {
	f, rest := args[0], args[1:]
	t.Lang = checks.LangOfExt(f)
	switch t.Lang {
	case "python":
		t.Cmd = append([]string{checks.Python(), f}, rest...)
		if srv := pyServer(f); srv != nil && len(rest) == 0 {
			t.Cmd = append([]string{checks.Python()}, srv...)
		}
	case "node":
		t.Cmd = append([]string{"node", f}, rest...)
	case "go":
		t.Cmd = append([]string{"go", "run", f}, rest...)
	case "java":
		t.Cmd = append([]string{"java", f}, rest...)
	case "lua": // Debian names it after its version
		t.Cmd = append([]string{checks.First("lua", "lua5.4", "lua5.3", "luajit"), f}, rest...)
	case "elixir", "perl", "scala", "swift":
		t.Cmd = append([]string{t.Lang, f}, rest...)
	case "dart", "zig":
		t.Cmd = append([]string{t.Lang, "run", f}, rest...)
	case "haskell":
		t.Cmd = append([]string{"runghc", f}, rest...)
	case "clojure":
		t.Cmd = append([]string{"clojure", "-M", f}, rest...)
	case "r":
		t.Cmd = append([]string{"Rscript", f}, rest...)
	case "ruby", "php":
		t.Cmd = append([]string{t.Lang, f}, rest...)
	case "c", "rust":
		// `unbotch a.c b.c x` compiles a.c and b.c, then passes x to the program.
		t.Src = []string{f}
		for len(rest) > 0 && checks.LangOfExt(rest[0]) == t.Lang && checks.Exists(rest[0]) {
			t.Src, rest = append(t.Src, rest[0]), rest[1:]
		}
		t.Args = rest
		cc := checks.First("gcc", "clang", "cc")
		if t.Lang == "rust" {
			cc = "rustc"
		} else if strings.ToLower(filepath.Ext(f)) != ".c" {
			cc = checks.First("g++", "clang++", "c++")
		}
		t.Cmd = []string{cc}
	default:
		return false
	}
	return true
}

func detectProject(t *rules.Target) error {
	set := func(lang string, cmd ...string) error { t.Lang, t.Cmd = lang, cmd; return nil }
	if checks.Exists("go.mod") {
		if checks.HasMain(".") {
			return set("go", "go", "run", ".")
		}
		dirs, _ := filepath.Glob("cmd/*")
		var mains []string
		for _, d := range dirs {
			if checks.HasMain(d) {
				mains = append(mains, "./"+filepath.ToSlash(d))
			}
		}
		if len(mains) == 1 {
			return set("go", "go", "run", mains[0])
		}
		if len(mains) > 1 {
			return fmt.Errorf("this project has several programs. Pick one: unbotch go run %s", strings.Join(mains, "  |  "))
		}
	}
	if checks.Exists("artisan") { // before package.json, which only builds its styles
		return set("php", "php", "artisan", "serve")
	}
	if checks.Exists(filepath.Join("bin", "rails")) {
		return set("ruby", "ruby", "bin/rails", "server")
	}
	if fs, _ := filepath.Glob("*.csproj"); len(fs) == 1 {
		return set("dotnet", "dotnet", "run")
	}
	if checks.Exists("package.json") {
		p, err := checks.ReadPkg()
		if err != nil {
			return fmt.Errorf("package.json isn't valid JSON: %v", err)
		}
		for _, s := range []string{"dev", "start"} {
			if p.Scripts[s] != "" {
				return set("node", checks.NpmTool(), "run", s)
			}
		}
		for _, f := range []string{p.Main, "index.js", "server.js", "app.js", "src/index.js"} {
			if f != "" && checks.Exists(f) {
				return set("node", "node", f)
			}
		}
	}
	if checks.Exists("manage.py") {
		return set("python", checks.Python(), "manage.py", "runserver")
	}
	if checks.Exists("Cargo.toml") {
		return set("rust", "cargo", "run")
	}
	win := runtime.GOOS == "windows"
	if checks.Exists("pom.xml") {
		mvn := "mvn"
		if win && checks.Exists("mvnw.cmd") {
			mvn = `.\mvnw.cmd`
		} else if !win && checks.Exists("mvnw") {
			mvn = "./mvnw"
		}
		b, _ := os.ReadFile("pom.xml")
		if strings.Contains(string(b), "spring-boot") {
			return set("java", mvn, "-q", "spring-boot:run")
		}
		return set("java", mvn, "-q", "test")
	}
	if checks.Exists("build.gradle") || checks.Exists("build.gradle.kts") {
		g := "gradle"
		if win && checks.Exists("gradlew.bat") {
			g = `.\gradlew.bat`
		} else if !win && checks.Exists("gradlew") {
			g = "./gradlew"
		}
		b, _ := os.ReadFile("build.gradle")
		k, _ := os.ReadFile("build.gradle.kts")
		if strings.Contains(string(b)+string(k), "org.springframework.boot") {
			return set("java", g, "bootRun") // Spring Boot's plugin has no run task
		}
		return set("java", g, "run")
	}
	if ps := plan.ScanProject(".").Parts; len(ps) == 1 && ps[0].Folder == "." && ps[0].Run != "" && !strings.Contains(ps[0].Run, `"`) {
		if f := strings.Fields(ps[0].Run); moreLangs[checks.LangOfCmd(f)] {
			return set(checks.LangOfCmd(f), f...)
		}
	}
	for _, f := range []string{"main.py", "app.py", "run.py", "index.js", "server.js", "app.js", "main.go", "Main.java", "main.c", "main.cpp"} {
		if checks.Exists(f) {
			fileTarget(t, []string{f})
			return nil
		}
	}
	if s := plan.Unsupported(".", false); s != "" && len(plan.ScanProject(".").Parts) == 0 {
		return errors.New(s)
	}
	if f := loneFile(); f != "" { // hello.py, script.js: a beginner's one-file program
		fileTarget(t, []string{f})
		return nil
	}
	if msg := nothingHere(); msg != "" {
		return errors.New(msg)
	}
	return ErrNothingToRun
}

// pyServer is how to serve a Flask or FastAPI file that only defines its app: run with python,
// it would exit at once, having started nothing. Nil when the file starts itself (__main__).
func pyServer(f string) []string {
	b, err := os.ReadFile(f)
	src := string(b)
	if err != nil || strings.Contains(src, "__main__") {
		return nil
	}
	mod := strings.ReplaceAll(strings.TrimSuffix(filepath.ToSlash(filepath.Clean(f)), ".py"), "/", ".")
	if m := checks.Find(`(?m)^(\w+)\s*=\s*(?:fastapi\.)?FastAPI\(`, src); m != nil {
		return []string{"-m", "uvicorn", mod + ":" + m[1], "--reload"}
	}
	if m := checks.Find(`(?m)^(\w+)\s*=\s*(?:flask\.)?Flask\(`, src); m != nil {
		if m[1] != "app" {
			mod += ":" + m[1]
		}
		return []string{"-m", "flask", "--app", mod, "run"}
	}
	return nil
}

// moreLangs run one file with one command, and their projects as the plan says.
var moreLangs = map[string]bool{"elixir": true, "dart": true, "scala": true, "swift": true, "zig": true, "haskell": true, "clojure": true, "perl": true, "lua": true, "r": true}

// loneFile is the only program file in the folder, if there's exactly one.
func loneFile() string {
	var found []string
	page := checks.Exists("index.html") // its scripts are for the browser
	for _, n := range checks.FileNames(".") {
		if l := checks.LangOfExt(n); l == "python" || (l == "node" && !page) || l == "go" || l == "java" || l == "c" || l == "rust" || l == "ruby" || l == "php" || moreLangs[l] {
			if !strings.HasPrefix(n, "test_") && !strings.Contains(n, ".test.") && !strings.Contains(n, ".config.") && n != "setup.py" && n != "conftest.py" {
				found = append(found, n)
			}
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return ""
}

// nothingHere says why there's nothing to run, and where to go instead: a web page that only
// needs a browser, or a project one folder down (run from the wrong folder). "" when it can't say.
func nothingHere() string {
	if checks.Exists("index.html") {
		return "this folder is a web page (index.html), and there's nothing to start: open index.html in your browser.\n" +
			"If the page loads other files with fetch() or uses JavaScript modules, the browser needs it served instead:\n" +
			"  " + checks.Python() + " -m http.server 8000   then open http://localhost:8000"
	}
	var here []string
	for _, p := range plan.ScanProject(".").Parts {
		if p.Folder != "." && p.Run != "" {
			here = append(here, p.Folder)
		}
	}
	switch {
	case len(here) == 1:
		return fmt.Sprintf("there's nothing to run in this folder itself, but %s/ has a project. Run it from there:\n  cd %s\n  unbotch", here[0], filepath.FromSlash(here[0]))
	case len(here) > 1:
		return fmt.Sprintf("there's nothing to run in this folder itself, but %d folders inside have projects (%s).\n"+
			"unbotch up starts them all, in order; or cd into one and run unbotch there", len(here), strings.Join(here, ", "))
	}
	return ""
}

// ErrNothingToRun: the folder has nothing unbotch knows how to run. A bare unbotch there
// shows its help instead, since that's someone asking what unbotch is.
var ErrNothingToRun = errors.New("I can't tell how to run this folder. Give me a file or a command, e.g. unbotch app.py or unbotch npm run dev")
