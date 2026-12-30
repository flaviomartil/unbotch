package setup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/term"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestMain(m *testing.M) { testkit.Main(m) }

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func needOf(ns []Need, key string) *Need {
	for i := range ns {
		if ns[i].Key == key {
			return &ns[i]
		}
	}
	return nil
}

// A MERN-style project: a client with Vite and pnpm, an API with Postgres in docker-compose and
// Redis on its own.
func TestScanNodeProject(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"client/package.json":   `{"name":"client","scripts":{"dev":"vite"},"devDependencies":{"vite":"^5"},"engines":{"node":"^20.11.0 || >=22"}}`,
		"client/pnpm-lock.yaml": "lockfileVersion: '9.0'\n",
		"api/package.json":      `{"name":"api","scripts":{"start":"node index.js"},"dependencies":{"pg":"^8","redis":"^4"}}`,
		"api/index.js":          "require('pg')\n",
		"api/.env":              "DATABASE_URL=postgres://shop:secret@localhost:5432/shop\nREDIS_URL=redis://localhost:6379\n",
		"docker-compose.yml":    "services:\n  db:\n    image: postgres:16-alpine\n    ports: [\"5432:5432\"]\n",
		"node_modules/x/go.mod": "module x\n\ngo 1.99\n", // dependencies don't count
	})
	ns := Scan(dir)
	if n := needOf(ns, "node"); n == nil || n.Min != "20.11" || n.Exact {
		t.Errorf("node: %+v", n)
	}
	if needOf(ns, "pnpm") == nil || needOf(ns, "docker") == nil || needOf(ns, "redis") == nil {
		t.Errorf("pnpm, docker and redis: %+v", ns)
	}
	if needOf(ns, "postgres") != nil {
		t.Errorf("Postgres runs in docker-compose, so it isn't a need of its own: %+v", ns)
	}
	if needOf(ns, "go") != nil {
		t.Errorf("a go.mod inside node_modules counted")
	}
}

func TestScanPins(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		".nvmrc":               "v18.19.0\n",
		"package.json":         `{"engines":{"node":">=16"}}`,
		"api/pyproject.toml":   "[project]\nname = \"api\"\nrequires-python = \">=3.11,<4\"\n",
		"api/.python-version":  "3.12.4\n",
		"svc/go.mod":           "module example.com/svc\n\ngo 1.22.0\n\ntoolchain go1.23.4\n",
		"jvm/pom.xml":          "<project><properties><java.version>17</java.version></properties></project>",
		"app/build.gradle.kts": "kotlin { jvmToolchain(21) }\n",
		"app/gradlew":          "#!/bin/sh\n",
		"rs/Cargo.toml":        "[package]\nname = \"rs\"\n",
	})
	ns := Scan(dir)
	for key, want := range map[string]string{"node": "18", "python": "3.12", "go": "1.23", "java": "21"} {
		if n := needOf(ns, key); n == nil || n.Min != want {
			t.Errorf("%s: %+v, want %s", key, n, want)
		}
	}
	if n := needOf(ns, "node"); !n.Exact {
		t.Errorf(".nvmrc is a pin: %+v", n)
	}
	if needOf(ns, "maven") == nil || needOf(ns, "gradle") != nil || needOf(ns, "rust") == nil {
		t.Errorf("maven (no mvnw) yes, gradle (gradlew) no, rust yes: %+v", ns)
	}
}

func TestMinOf(t *testing.T) {
	for in, want := range map[string]string{">=18": "18", "^20.11.0": "20.11", "20.x": "20", "~3.11": "3.11", ">=3.10,<4": "3.10",
		"<4": "", "*": "", "lts/*": "", "18 || 20": "18", ">= 16.0.0": "16.0"} {
		if got := minOf(in); got != want {
			t.Errorf("minOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestToolVersions(t *testing.T) {
	maven := "Picked up JAVA_TOOL_OPTIONS: -Dfile.encoding=UTF-8\nApache Maven 3.9.6 (bc0240f3c744dd6b6ec2920b3cd08dcc295161ae)\nMaven home: /usr/share/maven\nJava version: 21.0.2, vendor: Eclipse Adoptium\n"
	if m := toolVersions["maven"].re.FindStringSubmatch(maven); m == nil || m[1] != "3.9.6" {
		t.Errorf("maven: %v", m)
	}
	gradle := "\n------------------------------------------------------------\nGradle 8.5\n------------------------------------------------------------\n\nBuild time:   2023-11-29 14:08:57 UTC\nKotlin:       1.9.20\n"
	if m := toolVersions["gradle"].re.FindStringSubmatch(gradle); m == nil || m[1] != "8.5" {
		t.Errorf("gradle: %v", m)
	}
	if m := toolVersions["rust"].re.FindStringSubmatch("cargo 1.75.0 (1d8b05cdd 2023-11-20)\n"); m == nil || m[1] != "1.75.0" {
		t.Errorf("cargo: %v", m)
	}
}

func TestSteps(t *testing.T) {
	apt := Manager{Name: "apt", Sudo: true}
	for _, c := range []struct {
		n    Need
		m    Manager
		want string // the commands, one per line
	}{
		{Need{Key: "node", Min: "20"}, Manager{Name: "winget"}, "winget install --id OpenJS.NodeJS.LTS -e --source winget"},
		{Need{Key: "python", Min: "3.12"}, Manager{Name: "winget"}, "winget install --id Python.Python.3.12 -e --source winget"},
		{Need{Key: "java", Min: "17"}, Manager{Name: "winget"}, "winget install --id EclipseAdoptium.Temurin.17.JDK -e --source winget"},
		{Need{Key: "java", Min: "19"}, Manager{Name: "winget"}, "winget install --id EclipseAdoptium.Temurin.21.JDK -e --source winget"},
		{Need{Key: "java"}, Manager{Name: "scoop"}, "scoop bucket add java\nscoop install temurin21-jdk"},
		{Need{Key: "python", Min: "3.12"}, Manager{Name: "brew"}, "brew install python@3.12"},
		{Need{Key: "docker"}, Manager{Name: "brew"}, "brew install --cask docker"},
		{Need{Key: "mongodb"}, Manager{Name: "brew"}, "brew tap mongodb/brew\nbrew install mongodb-community"},
		{Need{Key: "java", Min: "17"}, apt, "sudo apt-get install -y openjdk-17-jdk"},
		{Need{Key: "python"}, apt, "sudo apt-get install -y python3 python3-pip python3-venv"},
		{Need{Key: "pnpm"}, apt, "sudo npm install -g pnpm"},
		{Need{Key: "pnpm"}, Manager{Name: "apt"}, "npm install -g pnpm"}, // as root
		{Need{Key: "java", Min: "21"}, Manager{Name: "dnf", Sudo: true}, "sudo dnf install -y java-21-openjdk-devel"},
		{Need{Key: "docker"}, Manager{Name: "dnf", Sudo: true}, "sudo dnf install -y moby-engine"},
	} {
		s := StepFor(c.n, c.m, "")
		var lines []string
		for _, cmd := range s.Cmds {
			lines = append(lines, strings.Join(cmd, " "))
		}
		if got := strings.Join(lines, "\n"); got != c.want {
			t.Errorf("%s %s with %s:\n%s\nwant\n%s", c.n.Key, c.n.Min, c.m.Name, got, c.want)
		}
	}
	// What a package manager can't do well is the user's, said plainly.
	if s := StepFor(Need{Key: "mongodb"}, apt, "linux"); len(s.Cmds) != 0 || !strings.Contains(s.Manual, "docker run -d --name mongo -p 27017:27017 mongo:7") {
		t.Errorf("mongodb on apt: %+v", s)
	}
	if s := StepFor(Need{Key: "node", Min: "18", Exact: true, From: []string{".nvmrc"}}, Manager{Name: "brew"}, "darwin"); len(s.Cmds) != 0 || !strings.Contains(s.Manual, "fnm install 18") {
		t.Errorf("a pinned Node: %+v", s)
	}
	if s := StepFor(Need{Key: "maven"}, Manager{Name: "winget"}, "windows"); len(s.Cmds) != 0 || !strings.Contains(s.Manual, "maven.apache.org") {
		t.Errorf("maven on winget: %+v", s)
	}
}

// Real apt-cache policy and dnf info output.
func TestCandidate(t *testing.T) {
	noble := "nodejs:\n  Installed: (none)\n  Candidate: 18.19.1+dfsg-6ubuntu5\n  Version table:\n     18.19.1+dfsg-6ubuntu5 500\n        500 http://archive.ubuntu.com/ubuntu noble/universe amd64 Packages\n"
	if v, ok := candidate("apt", noble); !ok || v != "18.19.1" {
		t.Errorf("apt: %q %v", v, ok)
	}
	if _, ok := candidate("apt", "nodejs:\n  Installed: (none)\n  Candidate: (none)\n  Version table:\n"); ok {
		t.Errorf("(none) is no candidate")
	}
	golang := "golang-go:\n  Installed: (none)\n  Candidate: 2:1.22~2build1\n"
	if v, _ := candidate("apt", golang); v != "1.22" {
		t.Errorf("apt with an epoch: %q", v)
	}
	dnf := "Available Packages\nName         : nodejs\nEpoch        : 1\nVersion      : 20.18.1\nRelease      : 1.fc41\nArchitecture : x86_64\n"
	if v, ok := candidate("dnf", dnf); !ok || v != "20.18.1" {
		t.Errorf("dnf: %q %v", v, ok)
	}
}

// fakeMachine has what's in have, runs nothing, and records the installs it was asked for.
type fakeMachine struct {
	*Machine
	installed [][]string
	asked     []string
	out       bytes.Buffer
}

func newFake(goos string, tools []string, have map[string]Have, answers ...term.Answer) *fakeMachine {
	f := &fakeMachine{}
	on := map[string]bool{}
	for _, t := range tools {
		on[t] = true
	}
	f.Machine = &Machine{OS: goos, Out: &f.out,
		Look: func(n string) string {
			if on[n] {
				return "/usr/bin/" + n
			}
			return ""
		},
		Run:  func(name string, args ...string) (string, error) { return "", errors.New("not run in tests") },
		Have: func([]Need) map[string]Have { return have },
		Install: func(c []string) error {
			f.installed = append(f.installed, c)
			if c[len(c)-1] == "fails" {
				return errors.New("exit status 100")
			}
			return nil
		},
		Ask: func(q string) term.Answer {
			f.asked = append(f.asked, q)
			if len(answers) == 0 {
				return term.NoOne
			}
			a := answers[0]
			answers = answers[1:]
			return a
		},
	}
	return f
}

func goProject(t *testing.T) string {
	dir := t.TempDir()
	write(t, dir, map[string]string{"go.mod": "module app\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() {}\n", "requirements.txt": "flask\n"})
	return dir
}

func TestSetupDryRunInstallsNothing(t *testing.T) {
	f := newFake("darwin", []string{"brew"}, map[string]Have{"python": {Version: "3.13.1"}})
	code := f.Setup(goProject(t), Options{Dry: true})
	out := f.out.String()
	if code != 1 || len(f.installed) != 0 || len(f.asked) != 0 {
		t.Errorf("dry run: exit %d, installed %v, asked %v", code, f.installed, f.asked)
	}
	for _, want := range []string{"missing  Go 1.22+", "ok       Python", "To install, with brew:\n  brew install go\n", "Dry run: nothing was installed"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestSetupYesRunsUpdateFirst(t *testing.T) {
	f := newFake("linux", []string{"apt-get"}, map[string]Have{}, term.Yes)
	if code := f.Setup(goProject(t), Options{Yes: true}); code != 0 || len(f.asked) != 1 {
		t.Errorf("sudo is asked about, even with --yes: exit %d, asked %q:\n%s", code, f.asked, f.out.String())
	}
	got := ""
	for _, c := range f.installed {
		got += strings.Join(c, " ") + "\n"
	}
	if got != "sudo apt-get update\nsudo apt-get install -y python3 python3-pip python3-venv\nsudo apt-get install -y golang-go\n" {
		t.Errorf("installs:\n%s", got)
	}
	if !strings.Contains(f.out.String(), "These use sudo") {
		t.Errorf("sudo wasn't said:\n%s", f.out.String())
	}
}

func TestSetupAsRootHasNoSudo(t *testing.T) {
	f := newFake("linux", []string{"apt-get"}, map[string]Have{"python": {Version: "3.12.3"}})
	f.Root = true
	f.Setup(goProject(t), Options{Yes: true})
	for _, c := range f.installed {
		if c[0] == "sudo" {
			t.Errorf("sudo as root: %v", c)
		}
	}
}

func TestSetupAsksAndPicks(t *testing.T) {
	// No to all, then no to Python and yes to Go.
	f := newFake("windows", []string{"winget"}, map[string]Have{}, term.No, term.No, term.Yes)
	code := f.Setup(goProject(t), Options{})
	if len(f.installed) != 1 || strings.Join(f.installed[0], " ") != "winget install --id GoLang.Go -e --source winget" {
		t.Errorf("installed %v", f.installed)
	}
	if code != 1 || len(f.asked) != 3 || f.asked[2] != "Install Go?" {
		t.Errorf("exit %d, asked %q", code, f.asked)
	}
}

func TestSetupNoOneToAsk(t *testing.T) {
	f := newFake("darwin", []string{"brew"}, map[string]Have{})
	if code := f.Setup(goProject(t), Options{}); code != 1 || len(f.installed) != 0 || !strings.Contains(f.out.String(), "there's no one to ask") {
		t.Errorf("exit %d, installed %v:\n%s", code, f.installed, f.out.String())
	}
}

func TestSetupInstallFails(t *testing.T) {
	f := newFake("darwin", []string{"brew"}, map[string]Have{"python": {Version: "3.12.1"}})
	dir := t.TempDir()
	write(t, dir, map[string]string{"package.json": `{"name":"x","packageManager":"pnpm@9.1.0"}`})
	f.Install = func(c []string) error { return errors.New("exit status 1") }
	if code := f.Setup(dir, Options{Yes: true}); code != 1 || !strings.Contains(f.out.String(), "failed: Node.js: brew install node") {
		t.Errorf("exit %d:\n%s", code, f.out.String())
	}
}

func TestSetupAllThere(t *testing.T) {
	f := newFake("darwin", []string{"brew"}, map[string]Have{"go": {Version: "1.23.4"}, "python": {Version: "3.12.1"}})
	if code := f.Setup(goProject(t), Options{}); code != 0 || !strings.Contains(f.out.String(), "Everything it needs is here.") || len(f.asked) != 0 {
		t.Errorf("exit %d:\n%s", code, f.out.String())
	}
}

func TestSetupBrokenPipOnDebian(t *testing.T) {
	f := newFake("linux", []string{"apt-get"}, map[string]Have{"go": {Version: "1.22.2"}, "python": {Version: "3.12.3"},
		"pip": {Broken: "Python 3.12.3 has no pip, so pip install fails: /usr/bin/python3: No module named pip", Fix: "sudo apt install python3-pip"}})
	f.Setup(goProject(t), Options{Dry: true})
	if out := f.out.String(); !strings.Contains(out, "broken   pip") || !strings.Contains(out, "sudo apt-get install -y python3-pip") {
		t.Errorf("broken pip:\n%s", out)
	}
}

func TestSetupServiceStopped(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"package.json": `{"name":"x","scripts":{"start":"node i.js"},"dependencies":{"pg":"^8"}}`, "i.js": "", ".env": "DATABASE_URL=postgres://localhost:5432/x\n"})
	f := newFake("linux", []string{"apt-get"}, map[string]Have{"node": {Version: "22.1.0"}, "postgres": {Stopped: true}})
	if code := f.Setup(dir, Options{}); code != 1 || !strings.Contains(f.out.String(), "PostgreSQL: start it: sudo systemctl start postgresql") || len(f.installed) != 0 {
		t.Errorf("exit %d:\n%s", code, f.out.String())
	}
}

func TestReposAndMerge(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"shop/.git/HEAD": "ref: refs/heads/main\n", "shop/package.json": `{"engines":{"node":">=18"}}`,
		"blog/.git/HEAD": "ref: refs/heads/main\n", "blog/package.json": `{"engines":{"node":">=20"}}`,
		"tools/cli/go.mod": "module cli\n\ngo 1.21\n",
		"notes/readme.txt": "no project here\n",
	})
	rs := Repos(dir)
	if len(rs) != 3 {
		t.Fatalf("repos: %v", rs)
	}
	by := map[string][]Need{}
	for _, r := range rs {
		rel, _ := filepath.Rel(dir, r)
		by[filepath.ToSlash(rel)] = Scan(r)
	}
	all := Merge(by)
	if n := needOf(all, "node"); n == nil || n.Min != "20" || len(n.Repos) != 2 {
		t.Errorf("node over two repos: %+v", n)
	}
	f := newFake("darwin", []string{"brew"}, map[string]Have{"node": {Version: "18.20.0"}, "git": {Version: "2.4"}})
	f.Setup(dir, Options{Dry: true})
	if out := f.out.String(); !strings.Contains(out, "3 projects under") || !strings.Contains(out, "old      Node.js 20+") || !strings.Contains(out, "2 projects: blog, shop") {
		t.Errorf("several projects:\n%s", out)
	}
}

func TestNoManager(t *testing.T) {
	f := newFake("darwin", nil, map[string]Have{})
	f.Setup(goProject(t), Options{Dry: true})
	if out := f.out.String(); !strings.Contains(out, "there's no Homebrew here") {
		t.Errorf("no brew:\n%s", out)
	}
}

// TestThisMachine asks the real machine. CI has Node, Python, Java and Go on every system.
func TestThisMachine(t *testing.T) {
	h := Real().Have(nil)
	t.Logf("%+v", h)
	if os.Getenv("CI") == "" {
		return
	}
	for _, k := range []string{"node", "python", "java", "go"} {
		if h[k].Version == "" {
			t.Errorf("%s wasn't found on this CI machine: %+v", k, h[k])
		}
	}
}

func TestOtherServicesNeedDocker(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"package.json": `{"name":"q","scripts":{"start":"node w.js"},"dependencies":{"amqplib":"^0.10"}}`, "w.js": "require('amqplib')\n",
		".env": "AMQP_URL=amqp://guest:guest@localhost:5672\n"})
	n := needOf(Scan(dir), "docker")
	if n == nil || !strings.Contains(strings.Join(n.From, ","), "RabbitMQ in a container") {
		t.Errorf("RabbitMQ: %+v", Scan(dir))
	}
}

// --yes with sudo and nobody there installs nothing.
func TestSetupYesDoesNotAnswerForSudo(t *testing.T) {
	f := newFake("linux", []string{"apt-get"}, map[string]Have{})
	if code := f.Setup(goProject(t), Options{Yes: true}); code != 1 || len(f.installed) != 0 || !strings.Contains(f.out.String(), "sudo is always asked about") {
		t.Errorf("exit %d, installed %v:\n%s", code, f.installed, f.out.String())
	}
}
