package setup

import (
	"fmt"
	"regexp"
	"strings"
)

// A Manager is the system's package manager. unbotch setup installs only through one, never by
// downloading an installer itself: that way the system knows what was installed and updates it.
type Manager struct {
	Name string   // winget, scoop, brew, apt, dnf
	Sudo bool     // its installs need administrator rights (Linux, when not root)
	Pre  []string // a command to run once before installing, like apt-get update
}

func (m Manager) install(pkgs ...string) []string {
	var c []string
	switch m.Name {
	case "winget":
		c = []string{"winget", "install", "--id", pkgs[0], "-e", "--source", "winget"}
		return c
	case "scoop":
		c = append([]string{"scoop", "install"}, pkgs...)
	case "brew":
		c = append([]string{"brew", "install"}, pkgs...)
	case "apt":
		c = append([]string{"apt-get", "install", "-y"}, pkgs...)
	case "dnf":
		c = append([]string{"dnf", "install", "-y"}, pkgs...)
	}
	if m.Sudo {
		c = append([]string{"sudo"}, c...)
	}
	return c
}

// Step is how to get one need: the commands to run, or, when the package manager can't do it
// well, what to do by hand.
type Step struct {
	Key    string
	Label  string
	Cmds   [][]string
	Check  string // a package whose version the manager would install, to compare before installing
	Manual string // when there's nothing to run: what to do instead
	After  string // one thing to do once it's installed, like starting a service
}

// javaLTS are the Java releases every package manager has a JDK for.
var javaLTS = []int{8, 11, 17, 21, 25}

func javaFor(min string) int {
	want := atoi(min)
	if want == 0 {
		return 21
	}
	for _, v := range javaLTS {
		if v >= want {
			return v
		}
	}
	return javaLTS[len(javaLTS)-1]
}

// pyFor is the Python minor version to install: the one asked for, or a current one.
func pyFor(n Need) string {
	if f := strings.Split(n.Min, "."); len(f) == 2 && f[0] == "3" && atoi(f[1]) >= 9 {
		return n.Min
	}
	return "3.13"
}

// StepFor works out how to install a need with m. It never guesses a package name: what isn't
// in the table is a step done by hand, with Docker as the way out for databases.
func StepFor(n Need, m Manager, os string) Step {
	s := Step{Key: n.Key, Label: label(n.Key)}
	if n.Min != "" {
		s.Label += " " + n.Min
		if !n.Exact {
			s.Label += "+"
		}
	}
	one := func(pkgs ...string) { s.Cmds = append(s.Cmds, m.install(pkgs...)) }
	viaNpm := func(tool string) {
		c := []string{"npm", "install", "-g", tool}
		if m.Sudo && (m.Name == "apt" || m.Name == "dnf") {
			c = append([]string{"sudo"}, c...) // Node from apt or dnf keeps global packages in /usr
		}
		s.Cmds = append(s.Cmds, c)
	}
	docker := map[string]string{"postgres": "docker run -d --name postgres -e POSTGRES_PASSWORD=postgres -p 5432:5432 postgres:16",
		"mysql": "docker run -d --name mysql -e MYSQL_ROOT_PASSWORD=mysql -p 3306:3306 mysql:8", "redis": "docker run -d --name redis -p 6379:6379 redis:7",
		"mongodb": "docker run -d --name mongo -p 27017:27017 mongo:7"}
	byHand := func(what string) {
		s.Manual = what
		if d := docker[n.Key]; d != "" {
			s.Manual += ", or run it in Docker: " + d
		}
	}
	if n.Key == "node" && n.Exact {
		byHand(fmt.Sprintf("this project pins Node %s (%s), and package managers install the newest. Use a version manager: install fnm or nvm, then run fnm install %s in the project", n.Min, strings.Join(n.From, ", "), n.Min))
		return s
	}
	switch m.Name {
	case "winget":
		id := map[string]string{"node": "OpenJS.NodeJS.LTS", "go": "GoLang.Go", "git": "Git.Git", "docker": "Docker.DockerDesktop",
			"rust": "Rustlang.Rustup", "pnpm": "pnpm.pnpm", "yarn": "Yarn.Yarn", "mongodb": "MongoDB.Server"}[n.Key]
		switch n.Key {
		case "python":
			id = "Python.Python." + pyFor(n)
		case "java":
			id = fmt.Sprintf("EclipseAdoptium.Temurin.%d.JDK", javaFor(n.Min))
		}
		if id != "" {
			one(id)
		}
	case "scoop":
		pkg := map[string]string{"node": "nodejs-lts", "python": "python", "go": "go", "git": "git", "maven": "maven", "gradle": "gradle",
			"rust": "rustup", "pnpm": "pnpm", "yarn": "yarn", "postgres": "postgresql", "mysql": "mysql"}[n.Key]
		if n.Key == "java" {
			s.Cmds = append(s.Cmds, []string{"scoop", "bucket", "add", "java"})
			pkg = fmt.Sprintf("temurin%d-jdk", javaFor(n.Min))
		}
		if pkg != "" {
			one(pkg)
		}
	case "brew":
		switch n.Key {
		case "python":
			one("python@" + pyFor(n))
		case "java":
			one(fmt.Sprintf("openjdk@%d", javaFor(n.Min)))
			s.After = "brew prints a line to put this Java on PATH: run it"
		case "docker":
			one("--cask", "docker")
			s.After = "open Docker Desktop once, so it can finish setting up"
		case "mongodb":
			s.Cmds = append(s.Cmds, []string{"brew", "tap", "mongodb/brew"})
			one("mongodb-community")
			s.After = "start it: brew services start mongodb-community"
		case "postgres":
			one("postgresql@16")
			s.After = "start it: brew services start postgresql@16"
		case "mysql", "redis":
			one(n.Key)
			s.After = "start it: brew services start " + n.Key
		default:
			if pkg := map[string]string{"node": "node", "go": "go", "git": "git", "maven": "maven", "gradle": "gradle", "rust": "rust", "pnpm": "pnpm", "yarn": "yarn"}[n.Key]; pkg != "" {
				one(pkg)
			}
		}
	case "apt", "dnf":
		apt := m.Name == "apt"
		pick := func(a, d string) string {
			if apt {
				return a
			}
			return d
		}
		switch n.Key {
		case "node":
			one("nodejs", "npm")
			s.Check = "nodejs"
		case "python":
			if n.Min != "" {
				v := pyFor(n)
				one(pick("python"+v, "python"+v), pick("python"+v+"-venv", "python3-pip"))
				s.Check = "python" + v
			} else {
				one("python3", pick("python3-pip", "python3-pip"))
				if apt {
					s.Cmds[0] = append(s.Cmds[0], "python3-venv")
				}
			}
		case "go":
			one(pick("golang-go", "golang"))
			s.Check = pick("golang-go", "golang")
		case "java":
			p := pick(fmt.Sprintf("openjdk-%d-jdk", javaFor(n.Min)), fmt.Sprintf("java-%d-openjdk-devel", javaFor(n.Min)))
			if javaFor(n.Min) == 8 && !apt {
				p = "java-1.8.0-openjdk-devel"
			}
			one(p)
			s.Check = p
		case "maven", "git":
			one(n.Key)
		case "gradle":
			if apt {
				one("gradle")
				s.Check = "gradle"
			}
		case "rust":
			one("cargo")
		case "docker":
			one(pick("docker.io", "moby-engine"))
			s.After = "let yourself use it without sudo: sudo usermod -aG docker $USER, then log out and in again"
		case "pnpm", "yarn":
			viaNpm(n.Key)
		case "postgres":
			one(pick("postgresql", "postgresql-server"))
			s.After = pick("it starts by itself; if not: sudo systemctl start postgresql", "set it up and start it: sudo postgresql-setup --initdb, then sudo systemctl enable --now postgresql")
		case "mysql":
			one(pick("mysql-server", "community-mysql-server"))
			s.After = "start it: sudo systemctl start " + pick("mysql", "mysqld")
		case "redis":
			if apt {
				one("redis-server")
				s.After = "it starts by itself; if not: sudo systemctl start redis-server"
			}
		}
	}
	if (n.Key == "pnpm" || n.Key == "yarn") && len(s.Cmds) == 0 {
		viaNpm(n.Key)
	}
	if len(s.Cmds) == 0 && s.Manual == "" {
		where := map[string]string{"node": "nodejs.org", "python": "python.org", "go": "go.dev/dl", "java": "adoptium.net", "maven": "maven.apache.org",
			"gradle": "gradle.org/install", "rust": "rustup.rs", "docker": "docker.com", "git": "git-scm.com", "postgres": "postgresql.org/download",
			"mysql": "dev.mysql.com/downloads", "redis": "redis.io/docs/install", "mongodb": "mongodb.com/try/download/community"}[n.Key]
		mgr := m.Name
		if mgr == "" {
			mgr = "this system's package manager"
		}
		byHand(fmt.Sprintf("%s has no package for %s that I know of: install it from %s", mgr, label(n.Key), where))
	}
	return s
}

// candidate reads the version apt or dnf would install, from apt-cache policy or dnf info.
var (
	aptCandidate = regexp.MustCompile(`(?m)^\s*Candidate:\s*(\S+)`)
	dnfVersion   = regexp.MustCompile(`(?m)^Version\s*:\s*(\S+)`)
)

func candidate(manager, out string) (string, bool) {
	re := aptCandidate
	if manager == "dnf" {
		re = dnfVersion
	}
	m := re.FindStringSubmatch(out)
	if m == nil || m[1] == "(none)" {
		return "", false
	}
	v := m[1]
	if i := strings.IndexByte(v, ':'); i >= 0 { // an epoch, like 2:1.22~2
		v = v[i+1:]
	}
	if f := firstNum.FindString(v); f != "" {
		return f, true
	}
	return v, true
}

func shellLine(c []string) string {
	var q []string
	for _, a := range c {
		if strings.ContainsAny(a, " \"'$") {
			a = "'" + a + "'"
		}
		q = append(q, a)
	}
	return strings.Join(q, " ")
}
