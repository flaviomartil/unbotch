package up

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

func checkOne(t *testing.T, dir, answers string) (*upkit.Counting, string) {
	t.Helper()
	q := upkit.WithInput(t, answers)
	p := &plan.UpPart{Part: &plan.Part{Name: "api", Folder: "."}, Dir: dir, Root: dir}
	out := testkit.CaptureStderr(t, func() { checkPart(p, []*plan.UpPart{p}, map[int]string{}) })
	return q, out
}

// A secret the app only needs to be random is made here, when asked; nothing else is touched.
func TestMakeSecrets(t *testing.T) {
	env := "# mine\nPORT=4000\nJWT_SECRET=\nSTRIPE_SECRET_KEY=\n"
	dir := testkit.Setup(t, map[string]string{".env": env, ".env.example": env})
	q, out := checkOne(t, dir, "y\n\n")
	b, _ := os.ReadFile(filepath.Join(dir, ".env"))
	m := regexp.MustCompile(`^# mine\nPORT=4000\nJWT_SECRET=([0-9a-f]{64})\nSTRIPE_SECRET_KEY=\n$`).FindStringSubmatch(string(b))
	if m == nil {
		t.Fatalf(".env is now:\n%s", b)
	}
	if strings.Contains(out, m[1]) {
		t.Error("the value is never shown")
	}
	if len(q.Asked) != 1 || !strings.Contains(q.Asked[0], "JWT_SECRET") || strings.Contains(q.Asked[0], "STRIPE") {
		t.Errorf("asked %q", q.Asked)
	}
	if len(q.Waited) != 1 || strings.Contains(q.Waited[0], "JWT_SECRET") || !strings.Contains(q.Waited[0], "STRIPE_SECRET_KEY") {
		t.Errorf("a key from someone else is still the user's to fill in: %q", q.Waited)
	}
}

func TestMakeSecretsRefused(t *testing.T) {
	env := "JWT_SECRET=\r\nX=1\r\n"
	dir := testkit.Setup(t, map[string]string{".env": env, ".env.example": env})
	q, _ := checkOne(t, dir, "n\n\n")
	if b, _ := os.ReadFile(filepath.Join(dir, ".env")); string(b) != env || len(q.Waited) != 1 {
		t.Errorf("no means no change, then it's asked for as before: %q %q", b, q.Waited)
	}
	checkOne(t, dir, "y\n")
	if b, _ := os.ReadFile(filepath.Join(dir, ".env")); !regexp.MustCompile(`^JWT_SECRET=[0-9a-f]{64}\r\nX=1\r\n$`).Match(b) {
		t.Errorf("Windows line endings stay: %q", b)
	}
}

func TestOwnSecretNames(t *testing.T) {
	for name, want := range map[string]bool{"JWT_SECRET": true, "SESSION_SECRET": true, "SECRET_KEY": true, "SECRET_KEY_BASE": true, "NEXTAUTH_SECRET": true, "AUTH_SECRET": true, "DJANGO_SECRET_KEY": true,
		"STRIPE_SECRET_KEY": false, "GOOGLE_CLIENT_SECRET": false, "AWS_SECRET_ACCESS_KEY": false, "ACCESS_TOKEN_SECRET": false, "APP_SECRET": false, "SECRET": false, "DB_PASSWORD": false} {
		if ownSecret.MatchString(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

// A config file git ignores, with a sample beside it, is one each person makes for themselves.
func TestSampleConfig(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{".gitignore": "config/database.yml\nconfig.json\n", "config/database.yml.sample": "adapter: sqlite3\n",
		"config.example.json": "{}\n", "config.json": "{\"mine\":1}\n", "config/other.yml.sample": "x: 1\n"})
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git: %s", out)
	}
	q, _ := checkOne(t, dir, "y\n")
	if len(q.Asked) != 1 || !strings.Contains(q.Asked[0], "config/database.yml.sample") {
		t.Errorf("one that's missing and ignored, and no other: %q", q.Asked)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "config", "database.yml")); string(b) != "adapter: sqlite3\n" {
		t.Errorf("copied: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "config.json")); string(b) != "{\"mine\":1}\n" {
		t.Errorf("never overwritten: %q", b)
	}
}

// Several one-time steps are one question; no to all of them asks one by one.
func TestSetupAskedOnce(t *testing.T) {
	for _, c := range []struct {
		answers     string
		asked, done int
	}{{"y\n", 1, 2}, {"n\ny\nn\n", 3, 1}} {
		t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
		dir := testkit.Setup(t, map[string]string{"a.txt": ""})
		p := &plan.UpPart{Part: &plan.Part{Name: "api", Folder: ".", Setup: []string{"echo x> one.txt", "echo x> two.txt"}}, Dir: dir, Root: dir}
		q := upkit.WithInput(t, c.answers)
		testkit.CaptureStderr(t, func() { preparePart(p) })
		made, _ := filepath.Glob(filepath.Join(dir, "*o*.txt"))
		if len(q.Asked) != c.asked || len(made) != c.done {
			t.Errorf("%q: asked %q, made %v", c.answers, q.Asked, made)
		}
	}
}
