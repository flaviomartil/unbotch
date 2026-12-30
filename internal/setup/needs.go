package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pritam-ago/unbotch/internal/plan"
)

// Need is one thing a project needs on the machine: a runtime, a tool or a service.
type Need struct {
	Key     string   // "node", "python", "go", "java", "maven", "gradle", "rust", "pnpm", "yarn", "docker", "postgres", ...
	Min     string   // the oldest version that works, like "20" or "3.11"; "" for any
	Exact   bool     // a pin, like .nvmrc's "18": a newer one may not do
	From    []string // where that was found: "package.json engines", "go.mod"
	Repos   []string // the projects that need it, when setup looks at several
	ViaDock bool     // a service docker-compose runs, so Docker is what's needed
}

// Labels are the names people know these by.
var Labels = map[string]string{"node": "Node.js", "python": "Python", "go": "Go", "java": "Java (JDK)", "maven": "Maven",
	"gradle": "Gradle", "rust": "Rust", "pnpm": "pnpm", "yarn": "Yarn", "docker": "Docker", "git": "git",
	"postgres": "PostgreSQL", "mysql": "MySQL", "redis": "Redis", "mongodb": "MongoDB"}

// order is how needs are listed: runtimes, their tools, then Docker and services.
var order = []string{"git", "node", "pnpm", "yarn", "python", "go", "java", "maven", "gradle", "rust", "docker", "postgres", "mysql", "redis", "mongodb"}

func label(k string) string {
	if l := Labels[k]; l != "" {
		return l
	}
	return k
}

var skipDirs = map[string]bool{"node_modules": true, "vendor": true, "venv": true, "env": true, "build": true, "dist": true,
	"out": true, "target": true, "__pycache__": true, "coverage": true, "bin": true, "obj": true, "testdata": true}

// projectDirs is root and its folders up to 3 deep, without dependencies, build output and dot folders.
func projectDirs(root string) []string {
	dirs := []string{root}
	filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		if err != nil || !e.IsDir() || p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if skipDirs[e.Name()] || strings.HasPrefix(e.Name(), ".") || strings.Count(filepath.ToSlash(rel), "/") >= 3 {
			return filepath.SkipDir
		}
		dirs = append(dirs, p)
		return nil
	})
	return dirs
}

type found struct {
	needs map[string]*Need
	root  string
}

func (f *found) add(key, min string, exact bool, from string) {
	n := f.needs[key]
	if n == nil {
		n = &Need{Key: key}
		f.needs[key] = n
	}
	if from != "" && !contains(n.From, from) {
		n.From = append(n.From, from)
	}
	// Two files that disagree: the newer minimum wins, and a pin wins over a minimum.
	if min != "" && (n.Min == "" || exact && !n.Exact || exact == n.Exact && newer(min, n.Min)) {
		n.Min, n.Exact = min, exact
	}
}

func (f *found) rel(dir, name string) string {
	r, err := filepath.Rel(f.root, filepath.Join(dir, name))
	if err != nil {
		return name
	}
	return filepath.ToSlash(r)
}

func read(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return string(b)
}

func exists(dir, name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }

var (
	digits      = regexp.MustCompile(`\d+(?:\.\d+)?`)
	firstNum    = regexp.MustCompile(`(\d+(?:\.\d+)*)`)
	pyRequires  = regexp.MustCompile(`(?m)^\s*requires-python\s*=\s*["']([^"']+)["']`)
	pipfilePy   = regexp.MustCompile(`(?m)^\s*python_version\s*=\s*["']([\d.]+)["']`)
	goDirective = regexp.MustCompile(`(?m)^go\s+(\d+\.\d+)`)
	goToolchain = regexp.MustCompile(`(?m)^toolchain\s+go(\d+\.\d+)`)
	pomRelease  = regexp.MustCompile(`<(?:maven\.compiler\.release|maven\.compiler\.source|maven\.compiler\.target|java\.version|release)>\s*(?:1\.)?(\d+)\s*<`)
	gradleJava  = regexp.MustCompile(`(?:JavaLanguageVersion\.of\(\s*|JavaVersion\.VERSION_(?:1_)?|sourceCompatibility\s*=\s*['"]?(?:1\.)?|jvmToolchain\(\s*)(\d+)`)
	toolVersion = regexp.MustCompile(`(?m)^\s*(nodejs|node|python|golang|go|java|rust)\s+(\S+)`)
	composeImg  = regexp.MustCompile(`(?m)^\s*image:\s*["']?([^\s"']+)`)
)

// minOf reads the oldest version a range allows: ">=18", "^20.11", "20.x", "~3.11", ">=3.10,<4".
func minOf(r string) string {
	r = strings.TrimSpace(r)
	if r == "" || r == "*" || strings.HasPrefix(r, "lts") || r == "node" || r == "latest" {
		return ""
	}
	// "<4" alone says nothing about the oldest; take the first number that isn't an upper limit.
	for _, part := range regexp.MustCompile(`\s*(\|\||,|\s)\s*`).Split(r, -1) {
		if strings.HasPrefix(part, "<") || strings.HasPrefix(part, "!=") {
			continue
		}
		if m := digits.FindString(part); m != "" {
			return m
		}
	}
	return ""
}

// pin reads an exact version file, like .nvmrc's "v18.19.0" or "18": its major (and minor for Python).
func pin(v, key string) string {
	m := firstNum.FindString(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	if m == "" {
		return ""
	}
	f := strings.Split(m, ".")
	if key == "python" || key == "go" {
		if len(f) > 1 {
			return f[0] + "." + f[1]
		}
		return f[0]
	}
	return f[0]
}

// Scan reads what the project at root needs, from its files. Like unbotch plan, it reads only:
// nothing in the project is run.
func Scan(root string) []Need {
	f := &found{needs: map[string]*Need{}, root: root}
	for _, d := range projectDirs(root) {
		f.scanDir(d)
	}
	if exists(root, ".git") {
		f.add("git", "", false, ".git")
	}
	pl := plan.ScanProject(root)
	compose := f.composeServices()
	for _, p := range pl.Parts {
		for _, n := range p.Needs {
			svc := strings.SplitN(n, ":", 2)[0]
			if svc == "docker" || svc == "" {
				continue
			}
			if Labels[svc] == "" { // RabbitMQ, Kafka and the like: unbotch up starts them in Docker
				f.add("docker", "", false, "unbotch up runs "+plan.ServiceLabel(svc)+" in a container")
				continue
			}
			if compose[svc] {
				f.add("docker", "", false, "docker-compose runs "+label(svc)) // Docker brings it
				continue
			}
			f.add(svc, "", false, p.Name+" connects to it")
		}
	}
	var out []Need
	for _, k := range order {
		if n := f.needs[k]; n != nil {
			out = append(out, *n)
		}
	}
	return out
}

func (f *found) scanDir(d string) {
	if pkg := read(d, "package.json"); pkg != "" {
		var p struct {
			Engines        map[string]string `json:"engines"`
			PackageManager string            `json:"packageManager"`
		}
		json.Unmarshal([]byte(pkg), &p)
		from := f.rel(d, "package.json")
		if p.Engines["node"] != "" {
			from += " engines"
		}
		f.add("node", minOf(p.Engines["node"]), false, from)
		pm := strings.SplitN(p.PackageManager, "@", 2)[0]
		switch {
		case pm == "pnpm" || exists(d, "pnpm-lock.yaml"):
			f.add("pnpm", "", false, f.rel(d, map[bool]string{true: "package.json packageManager", false: "pnpm-lock.yaml"}[pm == "pnpm"]))
		case pm == "yarn" || exists(d, "yarn.lock"):
			f.add("yarn", "", false, f.rel(d, map[bool]string{true: "package.json packageManager", false: "yarn.lock"}[pm == "yarn"]))
		}
	}
	for _, n := range []string{".nvmrc", ".node-version"} {
		if v := pin(read(d, n), "node"); v != "" {
			f.add("node", v, true, f.rel(d, n))
		}
	}
	for _, n := range []string{"requirements.txt", "pyproject.toml", "Pipfile", "setup.py", "manage.py"} {
		if !exists(d, n) {
			continue
		}
		switch m, p := pyRequires.FindStringSubmatch(read(d, n)), pipfilePy.FindStringSubmatch(read(d, n)); {
		case n == "pyproject.toml" && m != nil:
			f.add("python", minOf(m[1]), false, f.rel(d, n)+" requires-python")
		case n == "Pipfile" && p != nil:
			f.add("python", pin(p[1], "python"), true, f.rel(d, n))
		default:
			f.add("python", "", false, f.rel(d, n))
		}
	}
	if v := pin(read(d, ".python-version"), "python"); v != "" {
		f.add("python", v, true, f.rel(d, ".python-version"))
	}
	if rt := read(d, "runtime.txt"); strings.HasPrefix(strings.TrimSpace(rt), "python-") {
		f.add("python", pin(strings.TrimPrefix(strings.TrimSpace(rt), "python-"), "python"), true, f.rel(d, "runtime.txt"))
	}
	if gm := read(d, "go.mod"); gm != "" {
		v := ""
		if m := goDirective.FindStringSubmatch(gm); m != nil {
			v = m[1]
		}
		if m := goToolchain.FindStringSubmatch(gm); m != nil && newer(m[1], v) {
			v = m[1]
		}
		f.add("go", v, false, f.rel(d, "go.mod"))
	}
	if pom := read(d, "pom.xml"); pom != "" {
		v := ""
		if m := pomRelease.FindStringSubmatch(pom); m != nil {
			v = m[1]
		}
		f.add("java", v, false, f.rel(d, "pom.xml"))
		if !exists(d, "mvnw") && !exists(d, "mvnw.cmd") {
			f.add("maven", "", false, f.rel(d, "pom.xml")+" (no mvnw)")
		}
	}
	for _, n := range []string{"build.gradle", "build.gradle.kts"} {
		if g := read(d, n); g != "" {
			v := ""
			if m := gradleJava.FindStringSubmatch(g); m != nil {
				v = m[1]
			}
			f.add("java", v, false, f.rel(d, n))
			if !exists(d, "gradlew") && !exists(d, "gradlew.bat") {
				f.add("gradle", "", false, f.rel(d, n)+" (no gradlew)")
			}
		}
	}
	if v := pin(read(d, ".java-version"), "java"); v != "" {
		f.add("java", v, false, f.rel(d, ".java-version"))
	}
	if exists(d, "Cargo.toml") {
		f.add("rust", "", false, f.rel(d, "Cargo.toml"))
	}
	for _, m := range toolVersion.FindAllStringSubmatch(read(d, ".tool-versions"), -1) {
		key := map[string]string{"nodejs": "node", "node": "node", "python": "python", "golang": "go", "go": "go", "java": "java", "rust": "rust"}[m[1]]
		v := m[2]
		if key == "java" { // asdf's java names, like temurin-17.0.2+8
			v = strings.TrimLeft(v, "abcdefghijklmnopqrstuvwxyz-")
		}
		f.add(key, pin(v, key), key != "java", f.rel(d, ".tool-versions"))
	}
	for _, n := range composeFiles {
		if exists(d, n) {
			f.add("docker", "", false, f.rel(d, n))
		}
	}
}

var composeFiles = []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"}

// composeServices are the services a compose file in the project runs from an image.
func (f *found) composeServices() map[string]bool {
	m := map[string]bool{}
	for _, d := range projectDirs(f.root) {
		for _, n := range composeFiles {
			for _, img := range composeImg.FindAllStringSubmatch(read(d, n), -1) {
				if s := plan.ServiceOfImage(img[1]); s != "" {
					m[s] = true
				}
			}
		}
	}
	return m
}

// newer says whether version a is newer than b: "20" > "18", "3.12" > "3.9".
func newer(a, b string) bool {
	if b == "" {
		return a != ""
	}
	fa, fb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(fa) || i < len(fb); i++ {
		var x, y int
		if i < len(fa) {
			x = atoi(fa[i])
		}
		if i < len(fb) {
			y = atoi(fb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func contains(s []string, x string) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

// Repos finds the projects under dir: dir itself when it is one, else each git repository (or
// folder with a project file) up to 3 deep.
func Repos(dir string) []string {
	if isProject(dir) {
		return []string{dir}
	}
	var rs []string
	filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || !e.IsDir() || p == dir {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if skipDirs[e.Name()] || strings.HasPrefix(e.Name(), ".") || strings.Count(filepath.ToSlash(rel), "/") >= 3 {
			return filepath.SkipDir
		}
		if isProject(p) {
			rs = append(rs, p)
			return filepath.SkipDir
		}
		return nil
	})
	sort.Strings(rs)
	return rs
}

var projectFiles = []string{".git", "package.json", "go.mod", "pom.xml", "build.gradle", "build.gradle.kts", "requirements.txt",
	"pyproject.toml", "Pipfile", "Cargo.toml", "docker-compose.yml", "compose.yaml", "compose.yml", "docker-compose.yaml"}

func isProject(d string) bool {
	for _, n := range projectFiles {
		if exists(d, n) {
			return true
		}
	}
	return false
}

// Merge puts several projects' needs together: one line per need, the newest minimum, and which
// projects need it.
func Merge(byRepo map[string][]Need) []Need {
	all := map[string]*Need{}
	var names []string
	for r := range byRepo {
		names = append(names, r)
	}
	sort.Strings(names)
	for _, r := range names {
		for _, n := range byRepo[r] {
			m := all[n.Key]
			if m == nil {
				c := n
				c.From, c.Repos = nil, nil
				m = &c
				all[n.Key] = m
			} else if n.Min != "" && (m.Min == "" || n.Exact && !m.Exact || n.Exact == m.Exact && newer(n.Min, m.Min)) {
				m.Min, m.Exact = n.Min, n.Exact
			}
			for _, fr := range n.From {
				m.From = append(m.From, r+"/"+fr)
			}
			m.Repos = append(m.Repos, r)
		}
	}
	var out []Need
	for _, k := range order {
		if n := all[k]; n != nil {
			out = append(out, *n)
		}
	}
	return out
}
