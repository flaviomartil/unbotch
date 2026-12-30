package learn

import (
	"bytes"
	"strings"
	"testing"
)

func TestEachWordOncePerRun(t *testing.T) {
	Reset()
	ws := New("port 3000 is busy: node (PID 4242) is listening on it")
	if len(ws) != 2 || ws[0].Name != "port" || ws[1].Name != "process" {
		t.Fatalf("words: %+v", ws)
	}
	if ws := New("port 5173 is busy too"); len(ws) != 0 {
		t.Errorf("port explained twice: %+v", ws)
	}
}

func TestWordsInRealOutput(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{`"python" isn't installed, or isn't on your PATH`, "PATH"},
		{"package-lock.json is out of date with package.json", "lockfile"},
		{"pip install flask into a virtual environment", "venv"},
		{"this is a JRE, without javac: Java programs run, but nothing compiles", "JDK and JRE"},
		{"the app reads DATABASE_URL, and nothing sets it: no .env file here", "environment variable"},
		{"exec /usr/local/bin/docker-entrypoint.sh: the script has Windows line endings (CRLF)", "line endings"},
		{"connect ECONNREFUSED 127.0.0.1:5432", "localhost"},
		{"go: cannot find main module: there's no go.mod here", "module"},
		{"JAVA_HOME points to C:\\jdk-17, which has no bin/java", "JAVA_HOME"},
	} {
		Reset()
		found := false
		for _, w := range New(c.text) {
			found = found || w.Name == c.want
		}
		if !found {
			t.Errorf("%q doesn't explain %s", c.text, c.want)
		}
	}
	Reset()
	if ws := New("support for imports"); len(ws) != 0 { // "port" inside other words isn't the word
		t.Errorf("words inside words: %+v", ws)
	}
}

func TestOffChangesNothing(t *testing.T) {
	Reset()
	On = false
	var b bytes.Buffer
	Block(&b, "port 3000 is busy", nil)
	Inline(&b, "port 3000 is busy", nil)
	if b.Len() != 0 {
		t.Errorf("beginner mode off still wrote:\n%s", b.String())
	}
	On = true
	defer func() { On = false }()
	Block(&b, "port 3000 is busy", nil)
	if !strings.Contains(b.String(), "New to these words?\n  port             a number, like 3000") {
		t.Errorf("block:\n%s", b.String())
	}
	b.Reset()
	Inline(&b, "the PATH has no go", nil)
	if !strings.HasPrefix(strings.TrimSpace(b.String()), "PATH: the list of folders") {
		t.Errorf("inline:\n%s", b.String())
	}
}

func TestEnv(t *testing.T) {
	for v, want := range map[string]bool{"1": true, "true": true, "YES": true, "": false, "0": false, "no": false} {
		if envOn(v) != want {
			t.Errorf("UNBOTCH_LEARN=%q: %v", v, !want)
		}
	}
}

func TestNotesAreOneShortLine(t *testing.T) {
	for _, g := range Glossary {
		if strings.Contains(g.Note, "\n") || len(g.Note) > 140 {
			t.Errorf("%s's note is too long for one line (%d)", g.Name, len(g.Note))
		}
	}
}
