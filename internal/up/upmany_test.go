package up

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/term"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// goParts writes a project of Go parts, from name -> port (0 for none) and RUN.md, and trusts it.
func goParts(t *testing.T, runmd string, parts map[string]string) string {
	files := map[string]string{"RUN.md": runmd}
	for name, body := range parts {
		files[name+"/go.mod"] = "module " + name + "\n\ngo 1.22\n"
		files[name+"/main.go"] = "package main\n\nimport (\n\t\"net/http\"\n\t\"os\"\n)\n\nvar _ = os.Exit\nvar _ = http.ListenAndServe\n\nfunc main() {\n" + body + "\n}\n"
	}
	dir := testkit.Setup(t, files)
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	if err := plan.Trust(dir, plan.TrustHash(dir, runmd)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func serve(port int) string {
	return fmt.Sprintf("\tprintln(\"serving\")\n\thttp.ListenAndServe(\"127.0.0.1:%d\", nil)", port)
}

func TestUpSeveralParts(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	a, w := testkit.FreePorts(t)
	runmd := fmt.Sprintf("# shop\n\n## web\n- folder: web\n- run: go run .\n- port: %d\n- after: api\n\n## api\n- folder: api\n- run: go run .\n- port: %d\n\n## bad\n- folder: bad\n- run: go run .\n", w, a)
	dir := goParts(t, runmd, map[string]string{"api": serve(a), "web": serve(w), "bad": "\tprintln(\"broken config\")\n\tos.Exit(1)"})
	up, out := upkit.StartUp(t, dir, testkit.NewGroup())
	text := upkit.WaitOut(t, out, "web        ready", "api | serving", "web | serving", "bad        stopped")
	if strings.Index(text, "api        ready") > strings.Index(text, "web        run") {
		t.Errorf("web started before api was ready:\n%s", text)
	}
	if !strings.Contains(text, "The other parts keep running") || !checks.Listening(fmt.Sprintf("127.0.0.1:%d", a)) || !checks.Listening(fmt.Sprintf("127.0.0.1:%d", w)) {
		t.Errorf("bad failing should leave api and web running:\n%s", text)
	}
	tree := checks.ProcTree(up.Process.Pid)
	if err := testkit.Interrupt(up.Process.Pid); err != nil {
		t.Skip("can't send Ctrl+C here: ", err)
	}
	up.Wait()
	b, _ := out.Snapshot()
	if left := upkit.Leftovers(tree, a); left != nil || checks.Listening(fmt.Sprintf("127.0.0.1:%d", w)) || !strings.Contains(string(b), "everything stopped") {
		t.Errorf("left behind: %v\n%s", left, b)
	}
}

func TestUpSamePortAndFailedDependency(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	p := testkit.FreePort(t)
	runmd := fmt.Sprintf("# x\n\n## one\n- folder: one\n- run: go run .\n- port: %d\n\n## two\n- folder: two\n- run: go run .\n- port: %d\n\n"+
		"## db\n- folder: db\n- run: go run .\n\n## app\n- folder: app\n- run: go run .\n- after: db\n", p, p)
	dir := goParts(t, runmd, map[string]string{"one": serve(p), "two": serve(p), "db": "\tos.Exit(3)", "app": "\tos.Exit(0)"})
	up, out := upkit.StartUp(t, dir, testkit.NewGroup())
	text := upkit.WaitOut(t, out, "one wants port", "db stopped, so app isn't started")
	if strings.Contains(text, "two        run") || strings.Contains(text, "app        run") {
		t.Errorf("two and app must not run:\n%s", text)
	}
	tree := checks.ProcTree(up.Process.Pid)
	testkit.Interrupt(up.Process.Pid)
	up.Wait()
	if left := upkit.Leftovers(tree, p); left != nil {
		t.Errorf("left behind: %v", left)
	}
}

// A child's question is asked naming its part, and the answer goes back to that child.
func TestUpQuestionNamesThePart(t *testing.T) {
	q := upkit.WithInput(t, "y\nn\n")
	var answers strings.Builder
	r := &running{UpPart: &plan.UpPart{Part: &plan.Part{Name: "api"}}, stdin: nopCloser{&answers}}
	r.pump(strings.NewReader("starting\n"+term.AskMark+"Apply it and run again?\n"+term.AskMark+"Stop it?\n"), &labels{width: 3}, &broker{})
	if len(q.Asked) != 2 || q.Asked[0] != "api: Apply it and run again?" || answers.String() != "y\nn\n" {
		t.Errorf("asked %q, answered %q", q.Asked, answers.String())
	}
}

type nopCloser struct{ *strings.Builder }

func (nopCloser) Close() error { return nil }

// A part's env lines from RUN.md reach its program.
func TestUpPassesEnv(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	runmd := "# x\n\n## hello\n- folder: hello\n- run: go run .\n- env: GREETING=hello from RUN.md\n"
	dir := goParts(t, runmd, map[string]string{"hello": "\tprintln(os.Getenv(\"GREETING\"))"})
	_, out := upkit.StartUpUntil(t, dir, nil, "hello      stopped")
	if b, _ := out.Snapshot(); !strings.Contains(string(b), "hello | hello from RUN.md") {
		t.Errorf("env not passed:\n%s", b)
	}
}

// A part's check that warned doesn't say ok: it says how many warnings.
func TestUpCheckWarnings(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	runmd := "# two\n\n## api\n- folder: api\n- run: go run .\n\n## web\n- folder: web\n- run: go run .\n"
	dir := goParts(t, runmd, map[string]string{"api": "\tprintln(\"done\")", "web": "\tprintln(\"done\")"})
	os.WriteFile(filepath.Join(dir, "api", ".env.example"), []byte("X=1\n"), 0o644) // no .env: one warning
	out, _, _ := testkit.RunIn(t, dir, "up")
	if !strings.Contains(out, "api        check    1 warning") || strings.Contains(out, "api        check    ok") {
		t.Errorf("api warned once:\n%s", out)
	}
	if !strings.Contains(out, "web        check    ok") {
		t.Errorf("web had nothing to warn about:\n%s", out)
	}
}

// "The other parts keep running" only when another part is running or will still start.
func TestUpOthersKeepRunningOnlyIfTrue(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	t.Setenv("UNBOTCH_WAIT_LIMIT", "20s")
	for _, c := range []struct{ name, runmd string }{
		{"the only part", "# one\n\n## a\n- folder: a\n- run: go run .\n"},
		{"the only other part waits for it", "# two\n\n## a\n- folder: a\n- run: go run .\n\n## b\n- folder: b\n- run: go run .\n- after: a\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := goParts(t, c.runmd, map[string]string{"a": "\tos.Exit(3)", "b": "\tprintln(\"b ran\")"})
			out, _, _ := testkit.RunIn(t, dir, "up")
			if !strings.Contains(out, "a          stopped  exit") || strings.Contains(out, "keep running") || strings.Contains(out, "b ran") {
				t.Errorf("nothing else runs, so don't say it does:\n%s", out)
			}
		})
	}
}

// stand builds a program called name that sleeps for d, then exits with code.
func stand(t *testing.T, name string, d time.Duration, code int) string {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "go.mod"), []byte("module stand\n\ngo 1.22\n"), 0o644)
	os.WriteFile(filepath.Join(src, "main.go"), []byte(fmt.Sprintf(
		"package main\n\nimport (\n\t\"os\"\n\t\"time\"\n)\n\nfunc main() {\n\ttime.Sleep(%d)\n\tos.Exit(%d)\n}\n", d, code)), 0o644)
	exe := filepath.Join(dir, name)
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	b := exec.Command("go", "build", "-o", exe, ".")
	b.Dir = src
	if out, err := b.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return exe
}

// A part without a port is ready once its own program has kept running for noPortReady. Time
// spent compiling it (go run) doesn't count: a program that crashes at once after a slow build
// isn't ready, so parts that wait for it don't start.
func TestPortlessReadyNotWhileBuilding(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	old := noPortReady
	noPortReady = 300 * time.Millisecond
	defer func() { noPortReady = old }()
	for _, c := range []struct {
		name  string
		exe   string
		ready bool
	}{
		{"still building, then crashes", stand(t, "go", 2*time.Second, 1), false}, // looks like go run compiling
		{"its own program runs", stand(t, "worker", 2*time.Second, 0), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			cmd := exec.Command(c.exe)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			r := &running{UpPart: &plan.UpPart{Part: &plan.Part{Name: "db"}}, c: cmd, ready: make(chan struct{}), started: make(chan struct{}), stopped: make(chan struct{})}
			go func() { cmd.Wait(); close(r.stopped) }()
			go r.watchReady()
			select {
			case <-r.ready:
				if !c.ready {
					t.Error("ready while it was still building")
				}
			case <-r.stopped:
				if c.ready {
					t.Error("it ran for 2s, well past noPortReady, and never counted as ready")
				}
			}
			<-r.stopped
		})
	}
}

// A part without a port can't tell its build from its program when both run as node, as in
// "npm run build && node worker.js". The way round it is a build line in RUN.md: a failed build
// stops the part before it runs, so the parts waiting for it don't start.
func TestUpBuildLineStopsWaitingParts(t *testing.T) {
	if !checks.Has("npm") {
		t.Skip("npm not installed")
	}
	runmd := "# x\n\n## worker\n- folder: worker\n- build: npm run build\n- run: node worker.js\n\n## b\n- folder: b\n- run: node b.js\n- after: worker\n"
	dir := testkit.Setup(t, map[string]string{
		"RUN.md":              runmd,
		"worker/package.json": `{"scripts":{"build":"node build.js"}}`,
		"worker/build.js":     "setTimeout(() => { console.error('build failed'); process.exit(1) }, 2000)\n",
		"worker/worker.js":    "console.log('worker ran')\n",
		"b/b.js":              "console.log('b ran')\n",
	})
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	if err := plan.Trust(dir, plan.TrustHash(dir, runmd)); err != nil {
		t.Fatal(err)
	}
	out, code, _ := testkit.RunIn(t, dir, "up")
	if !strings.Contains(out, "worker     build    failed, so it won't run") || !strings.Contains(out, "worker didn't start, so b isn't started") ||
		strings.Contains(out, "worker ran") || strings.Contains(out, "b ran") || code == 0 {
		t.Errorf("exit %d: the build failed, so neither part runs:\n%s", code, out)
	}
}

// A part that can't start holds back the parts that wait for it before anything of theirs is
// installed or built, also through another part.
func TestUpNothingPreparedForPartsThatWontRun(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	p := testkit.Busy(t)
	runmd := fmt.Sprintf("# x\n\n## web\n- folder: web\n- build: go run ./made\n- run: go run .\n- after: api\n\n"+
		"## tail\n- folder: tail\n- build: go run ./made\n- run: go run .\n- after: web\n\n## api\n- folder: api\n- build: go run ./made\n- run: go run .\n- port: %d\n", p)
	dir := goParts(t, runmd, map[string]string{"web": "", "tail": "", "api": serve(p)})
	for _, part := range []string{"web", "tail", "api"} {
		made := filepath.Join(dir, part, "made")
		if err := os.MkdirAll(made, 0o755); err != nil {
			t.Fatal(err)
		}
		src := "package main\n\nimport \"os\"\n\nfunc main() { os.WriteFile(\"built\", nil, 0o644) }\n"
		if err := os.WriteFile(filepath.Join(made, "main.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, code, _ := testkit.RunIn(t, dir, "up")
	for _, want := range []string{"api didn't start, so web isn't started", "web didn't start, so tail isn't started"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q", want)
		}
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*", "built")); len(m) > 0 || code == 0 || strings.Contains(out, "api stopped") {
		t.Errorf("exit %d, built %v:\n%s", code, m, out)
	}
}

// A build that fails in a folder its script goes to is explained from that folder, like a failed run.
func TestUpExplainsFailedBuild(t *testing.T) {
	if !checks.Has("npm") {
		t.Skip("npm not installed")
	}
	runmd := "# x\n\n## web\n- folder: .\n- build: npm run build\n- run: node run.js\n"
	dir := testkit.Setup(t, map[string]string{
		"RUN.md":               runmd,
		"package.json":         `{"scripts":{"build":"cd client && npm run build"}}`,
		"client/package.json":  `{"scripts":{"build":"node build.js"}}`,
		"client/tsconfig.json": `{"compilerOptions":{"paths":{"@/*":["./*"]}}}`,
		"client/build.js":      "console.error(\"./app/page.tsx\\nModule not found: Can't resolve '@/lib/api'\"); process.exit(1)\n",
	})
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	if err := plan.Trust(dir, plan.TrustHash(dir, runmd)); err != nil {
		t.Fatal(err)
	}
	out, code, _ := testkit.RunIn(t, dir, "up")
	for _, want := range []string{`the import "@/lib/api" points at lib/api, which doesn't exist`, "tsconfig.json maps @/* to ./*", "in client", "so it won't run"} {
		if !strings.Contains(out, want) || code == 0 {
			t.Errorf("exit %d, want %q in:\n%s", code, want, out)
		}
	}
}

// One script can open an API's port and a site's: each address is given as it answers.
func TestUpEveryAddressIsGiven(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	a, b := testkit.FreePorts(t)
	runmd := fmt.Sprintf("# x\n\n## app\n- folder: app\n- run: go run .\n- port: %d, %d\n", a, b)
	dir := goParts(t, runmd, map[string]string{"app": fmt.Sprintf("\tgo http.ListenAndServe(\"127.0.0.1:%d\", nil)\n", a) + serve(b)})
	up, out := upkit.StartUp(t, dir, testkit.NewGroup())
	text := upkit.WaitOut(t, out, fmt.Sprintf("http://localhost:%d", a), fmt.Sprintf("http://localhost:%d", b))
	if strings.Count(text, "ready") != 2 {
		t.Errorf("want each address once:\n%s", text)
	}
	if left := upkit.StopUp(t, up, up.Process.Pid, a, b); left != nil {
		t.Errorf("left behind: %v", left)
	}
}
