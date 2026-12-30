package run

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Each case hides a secret inside real-looking error output. None of them may survive.
func TestRedact(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "ghp_fromTheShellEnv0123456789abcdefABCDEF")
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	env := map[string]string{"DB_PASSWORD": "p@ss word+1", "API_KEY": "abc123-secret-value", "PORT": "5000",
		"NODE_ENV": "development", "DEBUG": "true", "SHORT": "xyz", "REGEX": "a.b*c(d)"}
	cases := []struct{ in, secret string }{
		{"MongoServerError: bad auth : mongodb+srv://admin:S3cr3t!pw@cluster0.ab.mongodb.net/shop", "S3cr3t!pw"},
		{"error: connect to postgres://shop:hunter2@localhost:5432/shop failed", "hunter2"},
		{"Error: Invalid API key: abc123-secret-value (got 401)", "abc123-secret-value"},
		{"FATAL: password authentication failed; password was p@ss word+1", "p@ss word+1"},
		{"GET /login?user=bob&pw=p%40ss%20word%2B1 400", "p%40ss%20word%2B1"},
		{"GET /login?user=bob&pw=p%40ss+word%2B1 400", "p%40ss+word%2B1"},
		{"value a.b*c(d) rejected", "a.b*c(d)"},
		{"remote: Invalid username or token ghp_fromTheShellEnv0123456789abcdefABCDEF", "ghp_fromTheShellEnv0123456789abcdefABCDEF"},
		{"push failed with token ghp_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789", "ghp_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789"},
		{"npm ERR! 401 Unauthorized: npm_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789", "npm_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789"},
		{"AWS error with key AKIAIOSFODNN7EXAMPLE", "AKIAIOSFODNN7EXAMPLE"},
		{"stripe: Invalid API Key provided: sk_live_51HxAbCdEfGhIjKlMnOp", "sk_live_51HxAbCdEfGhIjKlMnOp"},
		{"openai.AuthenticationError: Incorrect API key provided: sk-proj-AbCdEfGhIjKlMnOpQrStUvWx", "sk-proj-AbCdEfGhIjKlMnOpQrStUvWx"},
		{"slack: invalid_auth xox" + "b-123456789012-1234567890123-AbCdEfGhIjKlMnOpQrStUvWx", "xox" + "b-123456789012-1234567890123-AbCdEfGhIjKlMnOpQrStUvWx"},
		{"Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjMifQ.dBjftJeZ4CVPmB92K27uhbUJU1p1r_wW1gFWFOEjXk", "dBjftJeZ4CVPmB92K27uhbUJU1p1r_wW1gFWFOEjXk"},
		{"Authorization: Basic dXNlcjpodW50ZXIy", "dXNlcjpodW50ZXIy"},
		{"google: API key not valid AIzaSyA-1234567890abcdefghijklmnopqrstu", "AIzaSyA-1234567890abcdefghijklmnopqrstu"},
		{`config error: {"password": "correct-horse-battery", "user": "bob"}`, "correct-horse-battery"},
		{"client_secret=Zm9vYmFyYmF6cXV4 rejected", "Zm9vYmFyYmF6cXV4"},
		{"-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEAuS3cr3tKeyMaterial\n-----END RSA PRIVATE KEY-----", "MIIEowIBAAKCAQEAuS3cr3tKeyMaterial"},
		{"commit by Jane Doe <jane.doe@example.com>", "jane.doe@example.com"},
		{`at Object.<anonymous> (C:\Users\JaneDoe\projects\shop\server.js:3:11)`, "JaneDoe"},
		{`File "C:\Users\JANEDO~1\AppData\Local\Temp\x.py", line 1`, "JANEDO~1"},
		{"at /home/janedoe/shop/server.js:3:11", "janedoe"},
		{"at /Users/janedoe/shop/server.js:3:11", "janedoe"},
		{"open " + home + string(os.PathSeparator) + "secret.txt: no such file", home},
	}
	if host != "" && len(host) >= 3 {
		cases = append(cases, struct{ in, secret string }{"ssh: connect to " + host + " port 22: refused", host})
	}
	for _, c := range cases {
		out, _ := redact(c.in, env)
		if strings.Contains(out, c.secret) {
			t.Errorf("%q survived in:\n%s", c.secret, out)
		}
	}
	// Secrets in a JSON error escape their quotes, and command lines carry flags.
	env["JSON_SECRET"] = `ab"cd\ef1234`
	for _, c := range []struct{ in, secret string }{
		{`{"error":"bad login: ab\"cd\\ef1234"}`, `cd\\ef1234`},
		{"node server.js --password=hunter2 --port 3000", "hunter2"},
		{"psql -h db -U shop PGPASSWORD=hunter2", "hunter2"},
	} {
		if out, _ := redact(c.in, env); strings.Contains(out, c.secret) {
			t.Errorf("%q survived in:\n%s", c.secret, out)
		}
	}
	// Harmless values stay, or the report loses what it's for.
	kept, _ := redact("listening on port 5000 in development mode, debug=true, xyz", env)
	for _, w := range []string{"5000", "development", "true", "xyz"} {
		if !strings.Contains(kept, w) {
			t.Errorf("%q was removed from %q", w, kept)
		}
	}
	if _, n := redact("password=hunter2 and postgres://a:b1@h/x", env); n.urls != 1 || n.secrets != 1 {
		t.Errorf("counts: %+v", n)
	}
}

func TestReportCommand(t *testing.T) {
	if !checks.Has(checks.Python()) {
		t.Skip("python not installed")
	}
	app := "import os, sys\nprint('connecting to postgres://shop:hunter2@db/shop from', os.getcwd(), file=sys.stderr)\n" +
		"print('using key', os.environ.get('API_KEY', 'SEKRETVALUE123'), file=sys.stderr)\nimport cowsay\n"
	dir := testkit.Setup(t, map[string]string{"app.py": app, ".env": "API_KEY=SEKRETVALUE123\n", "requirements.txt": "cowsay==6.1\n"})
	out, _, _ := testkit.RunIn(t, dir, "report", "app.py")
	if !strings.Contains(out, "Nothing was sent anywhere") || strings.Contains(out, "Fixing") {
		t.Errorf("output:\n%s", out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "unbotch-report.md"))
	if err != nil {
		t.Fatal(err)
	}
	rep := string(b)
	for _, w := range []string{"# unbotch report", "## System", "## Command", "## Diagnosis", "Python can't find the module", "## Output", "ModuleNotFoundError", "## Removed"} {
		if !strings.Contains(rep, w) {
			t.Errorf("missing %q in:\n%s", w, rep)
		}
	}
	home, _ := os.UserHomeDir()
	for _, secret := range []string{"hunter2", "SEKRETVALUE123", home, filepath.Base(home)} {
		if strings.Contains(rep, secret) {
			t.Errorf("%q is in the report:\n%s", secret, rep)
		}
	}

	// A file of the same name that unbotch didn't write is left alone.
	os.WriteFile(filepath.Join(dir, "unbotch-report.md"), []byte("my notes\n"), 0o644)
	out, code, _ := testkit.RunIn(t, dir, "report", "app.py")
	if b, _ := os.ReadFile(filepath.Join(dir, "unbotch-report.md")); string(b) != "my notes\n" || code != 2 {
		t.Errorf("overwrote the user's file (exit %d):\n%s", code, out)
	}
}

// unbotch report --github, as the GitHub Action runs it: the step's job summary gets why it
// failed, added after what earlier steps wrote, and the log gets one annotation.
func TestReportGitHub(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	port := testkit.Busy(t)
	dir := testkit.Setup(t, map[string]string{"bin/npm": "#!/bin/sh\necho \"npm error \\`npm ci\\` can only install packages when your package.json and " +
		"package-lock.json or npm-shrinkwrap.json are in sync. Please update your lock file with \\`npm install\\` before continuing.\" >&2\nexit 1\n"})
	os.Chmod(filepath.Join(dir, "bin", "npm"), 0o755)
	summary := filepath.Join(dir, "summary.md")
	os.WriteFile(summary, []byte("earlier step\n"), 0o644)
	t.Setenv("GITHUB_STEP_SUMMARY", summary)
	t.Setenv("GITHUB_WORKSPACE", dir)
	t.Setenv("PATH", filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	read := func() string { b, _ := os.ReadFile(summary); return string(b) }

	// The error is on stdout, and sh isn't a tool whose stdout unbotch always keeps.
	busy := fmt.Sprintf("port %d is already in use", port)
	out, code, _ := testkit.RunIn(t, dir, "report", "--github", "sh", "-c",
		fmt.Sprintf(`echo "Error: listen EADDRINUSE: address already in use 127.0.0.1:%d"; exit 1`, port))
	s := read()
	if code != 1 || !strings.Contains(out, "::error title=unbotch::"+busy) {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
	for _, w := range []string{"earlier step\n" + githubHead, "**" + busy + "**", "- checked: ", "<details>", "Explained by [unbotch]"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q in the summary:\n%s", w, s)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "unbotch-report.md")); err == nil {
		t.Error("wrote unbotch-report.md as well")
	}

	// A rule that looks at the command (npm ci) still finds it inside a script.
	out, _, _ = testkit.RunIn(t, dir, "report", "--github", "bash", "-ec", "cd . && CI=1 npm ci\nnpm test")
	if !strings.Contains(out, "::error title=unbotch::package-lock.json doesn't match package.json") {
		t.Errorf("npm ci inside a script:\n%s", out)
	}

	// An error no rule knows gets no annotation, and a step that passes adds nothing.
	out, code, _ = testkit.RunIn(t, dir, "report", "--github", "sh", "-c", "echo something odd happened; exit 3")
	if code != 3 || strings.Contains(out, "::error") || !strings.Contains(read(), "unbotch doesn't recognise this error") {
		t.Errorf("unknown error, exit %d:\n%s\nsummary:\n%s", code, out, read())
	}
	before := read()
	if _, code, _ = testkit.RunIn(t, dir, "report", "--github", "sh", "-c", "exit 0"); code != 0 || read() != before {
		t.Errorf("a passing step changed the summary (exit %d):\n%s", code, read())
	}

	// --out writes where it's told, and leaves a file unbotch didn't write alone.
	if _, code, _ = testkit.RunIn(t, dir, "report", "--out", "why.md", "sh", "-c", "exit 4"); code != 4 {
		t.Errorf("--out: exit %d", code)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "why.md")); !strings.HasPrefix(string(b), reportHead) {
		t.Errorf("--out wrote:\n%s", b)
	}
	os.WriteFile(filepath.Join(dir, "notes.md"), []byte("mine\n"), 0o644)
	if _, code, _ = testkit.RunIn(t, dir, "report", "--out", "notes.md", "sh", "-c", "exit 4"); code != 2 {
		t.Errorf("--out over the user's file: exit %d", code)
	}
}

func TestAnnotation(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("GITHUB_WORKSPACE", ws)
	d := &checks.Diagnosis{Cause: "50% of it, on two\nlines", File: filepath.Join(ws, "src", "a,b.js"), Line: 3}
	if got, want := annotation(d, nil), "::error file=src/a%2Cb.js,line=3,title=unbotch::50%25 of it, on two%0Alines"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	d.File = filepath.Join(filepath.Dir(ws), "elsewhere.js") // outside the checkout: no file
	if got := annotation(d, nil); got != "::error title=unbotch::50%25 of it, on two%0Alines" {
		t.Errorf("outside the workspace: %s", got)
	}
	if got := annotation(&checks.Diagnosis{Cause: "I don't recognise this error, so I won't guess"}, nil); got != "" {
		t.Errorf("unknown error: %s", got)
	}
}

// A package and its version (ms@2.1.3) looks like an email address, but a version isn't a
// domain: npm's "Missing: ms@2.1.3 from lock file" stays readable. Real addresses still go.
func TestRedactKeepsPackageVersions(t *testing.T) {
	for _, keep := range []string{"npm error Missing: ms@2.1.3 from lock file", "added @scope/pkg@1.0.0", "lodash@4.17.21",
		"react@18.2.0-rc.1", "typescript@5.4.0-beta"} {
		if got, n := redact(keep, nil); got != keep || n.names != 0 {
			t.Errorf("%q became %q", keep, got)
		}
	}
	for _, addr := range []string{"someone@example.com", "first.last+ci@mail.example.co.uk", "dev@163.com"} {
		if got, _ := redact("commit by <"+addr+">", nil); strings.Contains(got, addr) || !strings.Contains(got, "<email>") {
			t.Errorf("%s not redacted: %q", addr, got)
		}
	}
}

// Settings of a part in its own folder are secrets too, and a Python variable's value is left out.
func TestReportNestedEnvAndValues(t *testing.T) {
	py := checks.Python()
	if !checks.Has(py) {
		t.Skip("python not installed")
	}
	dir := testkit.Setup(t, map[string]string{"server/.env": "STRIPE=whatever-long-value\n",
		"app.py": "import sys\nprint('using whatever-long-value', file=sys.stderr)\ncard = '4242424242424242'\nprint(card + 1)\n"})
	out, _, _ := testkit.RunIn(t, dir, "report", "app.py")
	b, err := os.ReadFile(filepath.Join(dir, "unbotch-report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); strings.Contains(s, "whatever-long-value") || strings.Contains(s, "4242424242424242") || !strings.Contains(s, "card was a value of type str") {
		t.Errorf("the report:\n%s", s)
	}
	if !strings.Contains(out, "card was '4242424242424242'") {
		t.Errorf("the terminal still shows it:\n%s", out)
	}
}
