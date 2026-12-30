// Package learn is beginner mode (--learn, or UNBOTCH_LEARN=1): when unbotch's output uses a
// word a beginner may not know yet, like PATH, a port or a lockfile, it adds one plain line
// saying what that is. Each word is explained once a run. Without it, output is unchanged.
package learn

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
)

// On is beginner mode. main sets it from --learn; UNBOTCH_LEARN=1 turns it on too.
var On = envOn(os.Getenv("UNBOTCH_LEARN"))

func envOn(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// Word is one entry of the glossary.
type Word struct {
	Name string
	Note string
	re   *regexp.Regexp
}

func w(name, re, note string) Word { return Word{name, note, regexp.MustCompile(re)} }

// Glossary is every word beginner mode explains, in the order notes are shown. Keep each note to
// one line a beginner can read without looking anything else up.
var Glossary = []Word{
	w("PATH", `\bPATH\b`, "the list of folders your terminal looks in for commands. A program installed anywhere else seems not to exist."),
	w("port", `(?i)\bports?\b`, "a number, like 3000, that a program listens on for connections. Only one program can hold a port at a time."),
	w("localhost", `(?i)localhost|127\.0\.0\.1|::1\b`, "this computer. 127.0.0.1 and ::1 are its addresses, so localhost:3000 means port 3000 here."),
	w("process", `\bPID\b|(?i)\bprocess\b`, "a running program. The system gives each one a number, its PID, and kill or taskkill stops it by that number."),
	w("lockfile", `(?i)lock ?file|package-lock\.json|yarn\.lock|pnpm-lock\.yaml|poetry\.lock|Pipfile\.lock|go\.sum|Cargo\.lock`, "a file like package-lock.json that records the exact version of every package, so every machine installs the same ones."),
	w("dependencies", `(?i)\bdependenc(y|ies)\b|node_modules|requirements\.txt`, "other people's packages your project uses. npm install puts them in node_modules; pip install -r requirements.txt does it for Python."),
	w("peer dependency", `(?i)peer dep`, "a package that needs you to install a matching version of another one yourself, like a plugin made for one React version."),
	w("package manager", `(?i)\bpip\b|\bnpm\b|\bpnpm\b|\byarn\b|\bbrew\b|\bwinget\b|\bscoop\b|\bapt(-get)?\b|\bdnf\b`, "a tool that downloads and installs software: npm and pip for a project's packages; brew, winget or apt for programs on your machine."),
	w("npm script", `(?i)npm run|\bscripts?\b.*package\.json|package\.json.*\bscripts?\b`, "a named command in package.json's \"scripts\", like dev or start. npm run dev runs the one called dev."),
	w("venv", `(?i)\bvenv\b|virtual environment|\.venv\b`, "a virtual environment: a folder with one project's own Python packages, so projects don't overwrite each other's."),
	w("environment variable", `(?i)environment variables?|\benv var|\.env\b`, "a named setting, like DATABASE_URL or PORT, that a program reads when it starts. A .env file keeps them for one project."),
	w("JDK and JRE", `\bJDK\b|\bJRE\b|\bjavac\b`, "the JRE only runs Java programs. The JDK runs them and has javac, which compiles them, so building code needs a JDK."),
	w("JAVA_HOME", `JAVA_HOME`, "a setting that tells Maven, Gradle and other tools which Java install to use, whatever java on PATH is."),
	w("module", `go\.mod|(?i)\bgo modules?\b`, "in Go, a project and its list of packages. go.mod names the module and the versions it needs."),
	w("Docker", `(?i)\bdocker\b|\bcontainers?\b`, "runs programs, often databases, in containers: small separate systems, so you don't install them on your machine."),
	w("sudo", `\bsudo\b`, "runs one command as the administrator. Use it to install programs on Linux, never for a project's own packages."),
	w("line endings", `(?i)\bCRLF\b|line endings?`, "Windows ends lines with CRLF and Linux with LF. A Linux script saved with Windows line endings fails in confusing ways."),
	w("certificate", `(?i)certificates?\b`, "what proves a website is who it says. Company networks and antivirus often swap it, and Node or Python then refuse to connect."),
}

var (
	mu   sync.Mutex
	told = map[string]bool{}
)

// New gives the words used in text that haven't been explained yet this run, and counts them
// as explained.
func New(text string) []Word {
	mu.Lock()
	defer mu.Unlock()
	var ws []Word
	for _, g := range Glossary {
		if !told[g.Name] && g.re.MatchString(text) {
			told[g.Name] = true
			ws = append(ws, g)
		}
	}
	return ws
}

// Reset forgets which words were explained, for tests.
func Reset() {
	mu.Lock()
	told = map[string]bool{}
	mu.Unlock()
}

// Block writes the notes for the new words in text as a short list, under a heading. dim
// colours a line, or is nil for none. It writes nothing when beginner mode is off.
func Block(w io.Writer, text string, dim func(string) string) {
	if !On {
		return
	}
	ws := New(text)
	if len(ws) == 0 {
		return
	}
	if dim == nil {
		dim = func(s string) string { return s }
	}
	fmt.Fprintln(w, "\nNew to these words?")
	for _, g := range ws {
		fmt.Fprintln(w, "  "+dim(fmt.Sprintf("%-16s %s", g.Name, g.Note)))
	}
}

// Inline writes the new words in text as indented lines under the line that used them, for
// output that keeps going, like unbotch up.
func Inline(w io.Writer, text string, dim func(string) string) {
	if !On {
		return
	}
	for _, g := range New(text) {
		line := "             " + g.Name + ": " + g.Note
		if dim != nil {
			line = dim(line)
		}
		fmt.Fprintln(w, line)
	}
}
