package up

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A long install shows it's still going: the time, and its latest line.
func TestLongInstallShowsProgress(t *testing.T) {
	cmd := "echo fetching left-pad; sleep 3; echo done"
	if runtime.GOOS == "windows" {
		cmd = "echo fetching left-pad& ping -n 4 127.0.0.1 >nul& echo done"
	}
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web"}`})
	p := &plan.UpPart{Part: &plan.Part{Name: "web", Folder: "web", Install: cmd}, Kind: "node", Dir: filepath.Join(root, "web"), Root: root}
	old := progressEvery
	progressEvery = time.Second
	defer func() { progressEvery = old }()
	out := testkit.CaptureStderr(t, func() { stepOutAs(p, "install", cmd) })
	if !strings.Contains(out, "still running") || !strings.Contains(out, "fetching left-pad") {
		t.Errorf("progress with the latest line:\n%s", out)
	}
}

// pnpm or yarn missing: the command that installs one that works on this Node.
func TestPackageManagerInstall(t *testing.T) {
	for _, c := range []struct{ tool, node, field, want string }{
		{"pnpm", "22.11.0", "", "npm install -g pnpm"},
		{"pnpm", "22.11.0", "pnpm@9.15.0", "npm install -g pnpm@9.15.0"},
		{"pnpm", "16.20.2", "", "npm install -g pnpm@8"},
		{"pnpm", "14.21.3", "", "npm install -g pnpm@7"},
		{"pnpm", "16.20.2", "pnpm@9.15.0", "pnpm 9.15.0 needs Node 18.12 or newer, and this is Node 16.20.2"},
		{"yarn", "22.11.0", "", "npm install -g yarn"},
		{"yarn", "22.11.0", "yarn@4.5.0", "corepack enable"},
		{"pnpm", "", "", "npm install -g pnpm"},
	} {
		_, v, _ := strings.Cut(c.field, "@")
		got := rules.ManagerInstall(c.tool, c.node, v).String()
		if !strings.Contains(got, c.want) {
			t.Errorf("%s on Node %q, packageManager %q: %q, want %q", c.tool, c.node, c.field, got, c.want)
		}
		if c.want == "npm install -g pnpm" && strings.Contains(got, "pnpm@") {
			t.Errorf("no version needed: %q", got)
		}
	}
}

// In unbotch up, the missing-tool line says how to get it.
func TestUpMissingPnpmSaysHow(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web","packageManager":"pnpm@9.15.0","scripts":{"dev":"next dev"}}`})
	p := &plan.UpPart{Part: &plan.Part{Name: "web", Folder: "web", Install: "pnpm install", Run: "pnpm run dev"}, Kind: "node", Dir: filepath.Join(root, "web"), Root: root}
	t.Setenv("PATH", t.TempDir())
	old := nodeVersionNow
	nodeVersionNow = func() string { return "22.11.0" }
	defer func() { nodeVersionNow = old }()
	why := checkPart(p, []*plan.UpPart{p}, map[int]string{})
	if !strings.Contains(why, "pnpm isn't installed") || !strings.Contains(why, "npm install -g pnpm@9.15.0") {
		t.Errorf("how to get it: %q", why)
	}
}

// Real public projects, 2026-12-30: one in three needed pnpm or bun, and unbotch up only said
// so. It asks, installs it, and goes on; without a yes, it stops as before.
func TestUpInstallsPnpm(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in npm is a shell script")
	}
	for _, c := range []struct {
		answer string
		stops  bool
	}{{"y\n", false}, {"n\n", true}, {"", true}} {
		root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web","packageManager":"pnpm@9.15.0"}`})
		p := &plan.UpPart{Part: &plan.Part{Name: "web", Folder: "web", Install: "pnpm install", Run: "pnpm run dev"}, Kind: "node", Dir: filepath.Join(root, "web"), Root: root}
		bin := t.TempDir()
		for name, text := range map[string]string{"node": "#!/bin/sh\necho v22.11.0\n",
			"npm": "#!/bin/sh\necho \"$@\" > " + bin + "/asked\nprintf '#!/bin/sh\\n' > " + bin + "/pnpm\n/bin/chmod +x " + bin + "/pnpm\n"} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin)
		q := upkit.WithInput(t, c.answer)
		var why string
		testkit.CaptureStderr(t, func() { why = checkPart(p, []*plan.UpPart{p}, map[int]string{}) })
		asked, _ := os.ReadFile(filepath.Join(bin, "asked"))
		if len(q.Asked) != 1 || !strings.Contains(q.Asked[0], "npm install -g pnpm@9.15.0") {
			t.Fatalf("asked %q", q.Asked)
		}
		if c.stops != (why != "") || c.stops != (len(asked) == 0) {
			t.Errorf("answer %q: stopped with %q, npm ran %q", c.answer, why, asked)
		}
	}
}

// A yarn 4 project with yarn 1 here, which won't run in it: corepack's yarn is offered.
func TestUpOffersNewerYarn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in yarn is a shell script")
	}
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web","packageManager":"yarn@4.10.3"}`})
	p := &plan.UpPart{Part: &plan.Part{Name: "web", Folder: "web", Install: "yarn install", Run: "yarn run dev"}, Kind: "node", Dir: filepath.Join(root, "web"), Root: root}
	bin := t.TempDir()
	for name, text := range map[string]string{"node": "echo v22.11.0", "corepack": "echo \"$@\" > " + bin + "/asked",
		"yarn": "echo 'error This project'\\''s package.json defines \"packageManager\": \"yarn@4.10.3\". However the current global version of Yarn is 1.22.22.' >&2; exit 1"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+text+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	q := upkit.WithInput(t, "y\n")
	var why string
	testkit.CaptureStderr(t, func() { why = checkPart(p, []*plan.UpPart{p}, map[int]string{}) })
	if asked, _ := os.ReadFile(filepath.Join(bin, "asked")); why != "" || strings.TrimSpace(string(asked)) != "enable" || len(q.Asked) != 1 {
		t.Errorf("stopped with %q, corepack ran %q, asked %q", why, asked, q.Asked)
	}
}
