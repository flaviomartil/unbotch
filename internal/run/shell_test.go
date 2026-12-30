package run

import (
	"reflect"
	"testing"
)

func TestShellScript(t *testing.T) {
	cases := []struct {
		cmd  []string
		want string
	}{
		{[]string{"bash", "-c", "npm test"}, "npm test"},
		{[]string{"/bin/sh", "-ec", "go test ./..."}, "go test ./..."},
		{[]string{"bash", "-e", "-o", "pipefail", "-c", "make"}, "make"},
		{[]string{"bash", "-eo", "pipefail", "-c", "npm ci"}, "npm ci"},
		{[]string{"bash", "--noprofile", "--norc", "-c", "npm ci"}, "npm ci"},
		{[]string{"bash", "script.sh"}, ""},
		{[]string{"npm", "-c", "x"}, ""},
		{[]string{"bash", "-c"}, ""},
	}
	for _, c := range cases {
		if got := shellScript(c.cmd); got != c.want {
			t.Errorf("shellScript(%q) = %q, want %q", c.cmd, got, c.want)
		}
	}
}

func TestScriptCommands(t *testing.T) {
	cases := []struct {
		script string
		want   [][]string
	}{
		{"npm ci && npm test", [][]string{{"npm", "ci"}, {"npm", "test"}}},
		{"cd web && CI=1 npm ci", [][]string{{"npm", "ci"}}},
		{"# install\nnpm ci\n\nnpm run build -- --mode=prod", [][]string{{"npm", "ci"}, {"npm", "run", "build", "--", "--mode=prod"}}},
		{`echo "a; b" | tee x.txt; go test ./...`, [][]string{{"tee", "x.txt"}, {"go", "test", "./..."}}},
		{"sudo -E pip install -r requirements.txt || exit 1", [][]string{{"pip", "install", "-r", "requirements.txt"}}},
		{"pytest \\\n  -q tests/", [][]string{{"pytest", "-q", "tests/"}}},
		{`python -c 'print("hi # not a comment")'`, [][]string{{"python", "-c", `print("hi # not a comment")`}}},
		{"export NODE_ENV=test; set -e", nil},
	}
	for _, c := range cases {
		if got := scriptCommands(c.script); !reflect.DeepEqual(got, c.want) {
			t.Errorf("scriptCommands(%q) = %q, want %q", c.script, got, c.want)
		}
	}
	for script, lang := range map[string]string{"cd app && npm ci": "node", "pip install -r r.txt\npytest": "python", "go vet ./... && go test ./...": "go",
		"pytest -q": "python", "echo hi": ""} {
		if got := shellLang(script); got != lang {
			t.Errorf("shellLang(%q) = %q, want %q", script, got, lang)
		}
	}
}
