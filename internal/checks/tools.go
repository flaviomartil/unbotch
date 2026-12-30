package checks

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func Has(cmd string) bool { _, err := exec.LookPath(cmd); return err == nil }

func First(cmds ...string) string {
	for _, c := range cmds {
		if Has(c) {
			return c
		}
	}
	return cmds[0]
}

func ToolName(p string) string {
	b := strings.ToLower(filepath.Base(p))
	for _, e := range []string{".exe", ".cmd", ".bat"} {
		b = strings.TrimSuffix(b, e)
	}
	return b
}

func VenvPython() string {
	for _, d := range []string{".venv", "venv", "env"} {
		ps := []string{filepath.Join(d, "bin", "python")}
		if runtime.GOOS == "windows" { // python.org's Python uses Scripts, MSYS2's and Cygwin's bin
			ps = []string{filepath.Join(d, "Scripts", "python.exe"), filepath.Join(d, "bin", "python.exe")}
		}
		for _, p := range ps {
			if Exists(p) {
				a, _ := filepath.Abs(p)
				return a
			}
		}
	}
	return ""
}

// VenvHas says whether the project's virtual environment has a module, by looking at its files.
// Asking the environment's own Python would run a file that came with the project.
func VenvHas(module string) bool {
	v := VenvPython()
	if v == "" {
		return false
	}
	env := filepath.Dir(filepath.Dir(v))
	for _, lib := range []string{filepath.Join(env, "lib", "python*", "site-packages"), filepath.Join(env, "Lib", "site-packages")} {
		for _, f := range []string{module, module + ".py", module + ".*.so", module + ".*.pyd"} {
			if m, _ := filepath.Glob(filepath.Join(lib, f)); len(m) > 0 {
				return true
			}
		}
	}
	return false
}

// PythonVersion is "Python 3.12.1", or "" when it isn't known. The project's virtual
// environment isn't run for it: its settings file says.
func PythonVersion(py string) string {
	if v := VenvPython(); v != "" && samePath(py, v) {
		for _, l := range ReadLines(filepath.Join(filepath.Dir(filepath.Dir(v)), "pyvenv.cfg")) {
			k, val, _ := strings.Cut(l, "=")
			if k = strings.TrimSpace(k); k == "version" || k == "version_info" {
				return "Python " + strings.TrimSpace(val)
			}
		}
		return ""
	}
	out, err := Quiet(5*time.Second, nil, py, "--version")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func samePath(a, b string) bool {
	x, _ := filepath.Abs(a)
	y, _ := filepath.Abs(b)
	return x == y
}

func Python() string {
	if v := VenvPython(); v != "" {
		return v
	}
	if runtime.GOOS == "windows" {
		// Without Python installed, Windows has a fake python.exe that opens the Store.
		if strings.Contains(Lookable("python"), "WindowsApps") && Has("py") {
			return "py"
		}
		return First("python", "py", "python3")
	}
	return First("python3", "python")
}

func LangOfExt(f string) string {
	return map[string]string{".py": "python", ".js": "node", ".mjs": "node", ".cjs": "node", ".ts": "node",
		".go": "go", ".java": "java", ".c": "c", ".cpp": "c", ".cc": "c", ".cxx": "c", ".rs": "rust", ".rb": "ruby", ".php": "php", ".cs": "dotnet"}[strings.ToLower(filepath.Ext(f))]
}

func LangOfCmd(a []string) string {
	n := ToolName(a[0])
	switch {
	case strings.HasPrefix(n, "python"), n == "py", n == "flask", n == "uvicorn", n == "gunicorn", n == "pytest", n == "pip", n == "pip3", n == "uv", n == "poetry", n == "pipenv":
		return "python"
	case n == "node", n == "npm", n == "npx", n == "yarn", n == "pnpm", n == "bun", n == "tsx", n == "nodemon":
		return "node"
	case n == "go":
		return "go"
	case n == "java", n == "javac", strings.HasPrefix(n, "mvn"), strings.HasPrefix(n, "gradle"):
		return "java"
	case n == "gcc", n == "g++", n == "clang", n == "clang++", n == "make", n == "cmake":
		return "c"
	case n == "cargo", n == "rustc":
		return "rust"
	case n == "ruby", n == "bundle", n == "rails", n == "rake", n == "irb", n == "rackup", n == "rspec", n == "gem":
		return "ruby"
	case n == "dotnet":
		return "dotnet"
	case n == "php", n == "composer", n == "artisan", n == "phpunit":
		return "php"
	}
	return ""
}

type PkgJSON struct {
	Main            string            `json:"main"`
	Type            string            `json:"type"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func ReadPkg() (*PkgJSON, error) {
	b, err := os.ReadFile("package.json")
	if err != nil {
		return nil, err
	}
	var p PkgJSON
	return &p, json.Unmarshal(b, &p)
}

func NpmTool() string {
	switch {
	case Exists("pnpm-lock.yaml") && Has("pnpm"):
		return "pnpm"
	case Exists("yarn.lock") && Has("yarn"):
		return "yarn"
	}
	return "npm"
}

func HasMain(dir string) bool {
	fs, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, f := range fs {
		if b, err := os.ReadFile(f); err == nil && regexp.MustCompile(`(?m)^package main\b`).Match(b) {
			return true
		}
	}
	return false
}

func Lookable(cmd string) string {
	p, err := exec.LookPath(cmd)
	if err != nil {
		return ""
	}
	return p
}
