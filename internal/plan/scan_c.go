package plan

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// C and C++: CMake, Meson and plain makefiles.

var cDeps = []depSvc{
	{`(?i)find_package\(\s*(?:PostgreSQL|libpqxx)\b|\blibpqx{0,2}\b`, "postgres"},
	{`(?i)find_package\(\s*(?:MySQL|MariaDB|mysql-concpp)\b|\b(?:mysqlclient|mysqlcppconn|libmariadb)\b`, "mysql"},
	{`(?i)\b(?:hiredis|redis\+\+)\b`, "redis"}, {`\b(?:mongocxx|libmongoc|mongoc)\b`, "mongodb"},
	{`(?i)\brdkafka(?:\+\+)?\b`, "kafka"}, {`(?i)\b(?:rabbitmq|SimpleAmqpClient)\b`, "rabbitmq"},
}

// cPort: htons(8080), and how Crow, cpp-httplib, Drogon, Oat++ and Pistache are told.
const cPort = `\bhtons\(\s*(\d{4,5})\s*\)|\.port\(\s*(\d{4,5})\s*\)|(?:\blisten|addListener|bind_to_port)\(\s*"[^"]*"\s*,\s*(\d{4,5})\b|\bPort\(\s*(\d{4,5})\s*\)`

// cNamedPort is a port with a name. It's the program's own only in a file that also listens.
var cNamedPort = regexp.MustCompile(`(?i)#define\s+\w*port\w*\s+(\d{4,5})\b|\b(?:int|uint16_t|short|auto)\s+\w*port\w*\s*=\s*(\d{4,5})\s*;`)

// notOurs are folders with other people's code, examples and tools of the project.
var notOurs = regexp.MustCompile(`(?i)(?:^|/)(?:third|3rd|external|extern|deps|vendor|submodules|tests?|examples?|samples?|bench(?:marks?)?|fuzz|docs?|bindings|tutorials?)(?:[-_]?party|libs?|ing)?(?:$|/)`)

var cSource = []string{".c", ".h", ".cpp", ".cc", ".cxx", ".hpp"}

var notTheApp = regexp.MustCompile(`(?i)(?:^|[_-])(?:unit)?(?:tests?|examples?|bench(?:marks?)?|fuzz(?:er)?|demo|samples?)(?:$|[_-])|tests?$`)

// cmakeVars are the plain names set() gives in a CMakeLists.txt, and the project's own.
func cmakeVars(cm string) map[string]string {
	v := map[string]string{}
	if m := checks.Find(`(?i)\bproject\s*\(\s*"?([\w.+-]+)`, cm); m != nil {
		v["PROJECT_NAME"], v["CMAKE_PROJECT_NAME"] = m[1], m[1]
	}
	for _, m := range regexp.MustCompile(`(?i)\bset\s*\(\s*(\w+)\s+"?([\w.+-]+)"?\s*\)`).FindAllStringSubmatch(cm, -1) {
		v[m[1]] = m[2]
	}
	for _, m := range regexp.MustCompile(`(?i)\bset\s*\(\s*(\w+)\s+"([^"\s]*\$\{\w+\}[^"\s]*)"\s*\)`).FindAllStringSubmatch(cm, -1) {
		v[m[1]] = fillVars(m[2], v) // a name made of others
	}
	return v
}

func fillVars(s string, vars map[string]string) string {
	return regexp.MustCompile(`\$[{(](\w+)[})]`).ReplaceAllStringFunc(s, func(v string) string {
		if x := vars[v[2:len(v)-1]]; x != "" {
			return x
		}
		return v
	})
}

// cmakePrograms lists the programs dir's CMakeLists.txt builds, itself or in the folders it adds,
// each as folder/name.
func cmakePrograms(root, dir, sub string, vars map[string]string, depth int) []string {
	cm := hashComment.ReplaceAllString(readIn(root, path.Join(dir, sub), "CMakeLists.txt"), "")
	mine := map[string]string{}
	for k, v := range vars {
		mine[k] = v
	}
	for k, v := range cmakeVars(cm) {
		mine[k] = v
	}
	var out []string
	for _, m := range regexp.MustCompile(`(?i)\b(?:add|qt\d?_add)_executable\s*\(\s*"?([^\s"()]+)"?\s*(\w*)`).FindAllStringSubmatch(cm, -1) {
		if n := fillVars(m[1], mine); m[2] != "ALIAS" && m[2] != "IMPORTED" && regexp.MustCompile(`^[\w.+-]+$`).MatchString(n) {
			if o := checks.Find(`(?i)\bset_target_properties\s*\(\s*`+regexp.QuoteMeta(n)+`\s+PROPERTIES\b[^)]*\bOUTPUT_NAME\s+"?([\w.+-]+)`, cm); o != nil {
				n = o[1]
			}
			out = append(out, path.Join(sub, n))
		}
	}
	if depth > 0 {
		for _, m := range regexp.MustCompile(`(?i)\badd_subdirectory\s*\(\s*"?([\w./-]+)`).FindAllStringSubmatch(cm, -1) {
			if d := path.Join(sub, m[1]); !strings.HasPrefix(d, "..") && !notOurs.MatchString(m[1]) {
				out = append(out, cmakePrograms(root, dir, d, mine, depth-1)...)
			}
		}
	}
	return out
}

// theApp picks the program to run: the one named like the project, else the first that isn't a test.
func theApp(progs []string, project string) string {
	for _, p := range progs {
		if strings.EqualFold(path.Base(p), project) {
			return p
		}
	}
	for _, re := range []string{`(?i)(?:^|[_-])(?:server|app|main)$`, `.`} {
		for _, p := range progs {
			if regexp.MustCompile(re).MatchString(path.Base(p)) && !notTheApp.MatchString(path.Base(p)) {
				return p
			}
		}
	}
	return ""
}

// mesonPrograms lists the programs dir's meson.build makes, itself or in the folders it names.
func mesonPrograms(root, dir, sub string, depth int) []string {
	ms := hashComment.ReplaceAllString(readIn(root, path.Join(dir, sub), "meson.build"), "")
	var out []string
	for _, m := range regexp.MustCompile(`\bexecutable\(\s*'([\w.+-]+)'`).FindAllStringSubmatch(ms, -1) {
		out = append(out, path.Join(sub, m[1]))
	}
	if depth > 0 {
		for _, m := range regexp.MustCompile(`\bsubdir\(\s*'([\w./-]+)'`).FindAllStringSubmatch(ms, -1) {
			if !notOurs.MatchString(m[1]) {
				out = append(out, mesonPrograms(root, dir, path.Join(sub, m[1]), depth-1)...)
			}
		}
	}
	return out
}

func scanC(root, dir string) ([]*Part, bool) {
	if dir != "." && notOurs.MatchString(dir) {
		return nil, false
	}
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir}
	file := ""
	if cm := hashComment.ReplaceAllString(readIn(root, dir, "CMakeLists.txt"), ""); cm != "" {
		if !regexp.MustCompile(`(?i)\b(?:project|cmake_minimum_required)\s*\(`).MatchString(cm) || aboveHas(root, dir, "CMakeLists.txt") != "" && addedAbove(root, dir) ||
			strings.Contains(cm, "FLUTTER_MANAGED_DIR") {
			return nil, false // the project above builds it, or Flutter does
		}
		file = "CMakeLists.txt"
		app := theApp(cmakePrograms(root, dir, ".", nil, 3), cmakeVars(cm)["PROJECT_NAME"])
		if app == "" {
			return nil, regexp.MustCompile(`(?i)\badd_library\b`).MatchString(cm)
		}
		p.Build = "cmake -B build && cmake --build build"
		p.guess("run", "add_executable("+path.Base(app)+") in "+path.Join(path.Dir(app), file))
		if m := checks.Find(`(?i)CMAKE_RUNTIME_OUTPUT_DIRECTORY\s+"?\$\{(?:CMAKE|PROJECT)_BINARY_DIR\}/([\w/-]+)`, cm); m != nil {
			app = path.Join(m[1], path.Base(app))
		}
		p.Run = "./build/" + app
		if regexp.MustCompile(`(?i)\benable_testing\s*\(|\binclude\s*\(\s*CTest\s*\)`).MatchString(cm) {
			p.Test = "ctest --test-dir build"
			p.guess("test", "enable_testing() in "+file)
		}
		p.needDeps(cm, file, cDeps)
	} else if ms := hashComment.ReplaceAllString(readIn(root, dir, "meson.build"), ""); strings.Contains(ms, "project(") {
		file = "meson.build"
		name := ""
		if m := checks.Find(`\bproject\(\s*'([^']+)'`, ms); m != nil {
			name = m[1]
		}
		app := theApp(mesonPrograms(root, dir, ".", 3), name)
		if app == "" {
			return nil, regexp.MustCompile(`\b(?:shared_|static_|both_)?library\(|libraries\(`).MatchString(ms)
		}
		p.Build, p.Run = "meson setup build && meson compile -C build", "./build/"+app
		p.guess("run", "executable('"+path.Base(app)+"') in "+path.Join(path.Dir(app), file))
		if regexp.MustCompile(`(?m)^\s*test\(`).MatchString(ms) {
			p.Test = "meson test -C build"
			p.guess("test", file)
		}
		p.needDeps(ms, file, cDeps)
	} else if ac := readIn(root, dir, "configure.ac"); strings.Contains(ac, "AC_INIT") {
		file = "configure.ac"
		app, from := "", ""
		for _, d := range []string{".", "src"} {
			am := strings.ReplaceAll(readIn(root, path.Join(dir, d), "Makefile.am"), "\\\n", " ")
			if m := checks.Find(`(?m)^bin_PROGRAMS\s*\+?=\s*([\w.+-]+)`, am); m != nil && app == "" {
				app, from = path.Join(d, m[1]), path.Join(d, "Makefile.am")
			}
		}
		if app == "" {
			return nil, false
		}
		p.Build, p.Test, p.Run = "./configure && make", "make check", "./"+app
		if !ExistsIn(root, dir, "configure") {
			p.Build = "autoreconf -i && " + p.Build
		}
		p.guess("run", "bin_PROGRAMS in "+from)
		p.guess("test", file)
		p.needDeps(ac, file, cDeps)
	} else if mk := readIn(root, dir, "Makefile"); mk != "" {
		file = "Makefile"
		cs, _ := filepath.Glob(filepath.Join(root, dir, "*.c*"))
		if len(cs) == 0 {
			return nil, false
		}
		p.Build = "make"
		if regexp.MustCompile(`(?m)^run\s*:`).MatchString(mk) {
			p.Run = "make run"
			p.guess("run", "the Makefile's run target")
		} else if m := checks.Find(`(?m)^(?:TARGET|PROG|PROGRAM|BIN|EXE|EXEC|EXECUTABLE|NAME)\s*[:?]?=\s*(\w[\w.-]*)\s*$`, mk); m != nil && !regexp.MustCompile(`\.(?:a|so|o|dylib|dll)$`).MatchString(m[1]) {
			p.Run = "./" + m[1]
			p.guess("run", strings.TrimSpace(m[0])+" in the Makefile")
		} else if m := checks.Find(`(?m)^(\w[\w-]*)\s*:\s*([\w-]+)\.(?:c|cc|cpp|o)\b`, mk); m != nil && m[1] == m[2] {
			p.Run = "./" + m[1]
			p.guess("run", "the Makefile's rule for "+m[1])
		} else {
			return nil, false
		}
		if regexp.MustCompile(`(?m)^test\s*:`).MatchString(mk) {
			p.Test = "make test"
			p.guess("test", "the Makefile's test target")
		}
	} else {
		return nil, false
	}
	p.guess("build", file)
	if dir == "." && emptySubmodule(root) {
		p.Install = "git submodule update --init --recursive"
		p.guess("install", ".gitmodules, with folders that are empty here")
	}
	p.cPort(root)
	return []*Part{p}, false
}

// cPort finds the port the part's own code listens on.
func (p *Part) cPort(root string) {
	ours := func(f string) bool { return f != "" && !notOurs.MatchString(path.Dir(f)) }
	f, l, m := grepPort(root, p.Folder, 10, cSource, regexp.MustCompile(cPort))
	if !ours(f) {
		f, l, m = grepPort(root, p.Folder, 10, cSource, cNamedPort)
		if !ours(f) || !regexp.MustCompile(`\blisten\s*\(`).MatchString(readIn(root, ".", f)) {
			return
		}
	}
	p.Port, p.role = checks.Atoi(strings.Join(m[1:], "")), "backend"
	p.guess("port", fmt.Sprintf("%s:%d", f, l))
}

// addedAbove says whether a CMakeLists.txt in a folder above adds dir to its own build.
func addedAbove(root, dir string) bool {
	for d := path.Dir(dir); ; d = path.Dir(d) {
		rel := strings.TrimPrefix(strings.TrimPrefix(dir, d), "/")
		if d == "." {
			rel = dir
		}
		for _, m := range regexp.MustCompile(`(?i)\badd_subdirectory\s*\(\s*"?([\w./-]+)`).FindAllStringSubmatch(hashComment.ReplaceAllString(readIn(root, d, "CMakeLists.txt"), ""), -1) {
			if a := path.Clean(m[1]); a == rel || strings.HasPrefix(rel, a+"/") {
				return true
			}
		}
		if d == "." || d == "/" {
			return false
		}
	}
}

// emptySubmodule says whether a git submodule's folder has nothing in it: a plain clone leaves it so.
func emptySubmodule(root string) bool {
	for _, m := range regexp.MustCompile(`(?m)^\s*path\s*=\s*(\S+)`).FindAllStringSubmatch(readIn(root, ".", ".gitmodules"), -1) {
		if fs, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(m[1]), "*")); len(fs) == 0 {
			return true
		}
	}
	return false
}

// rustProgram says which program cargo run should start when a crate has several and doesn't
// name a default. "" when cargo knows.
func rustProgram(root, dir, cargo string) string {
	if regexp.MustCompile(`(?m)^default-run\s*=`).MatchString(cargo) {
		return ""
	}
	pkg := ""
	if m := checks.Find(`(?ms)^\[package\].*?^name\s*=\s*"([^"]+)"`, cargo); m != nil {
		pkg = m[1]
	}
	var names, plain []string
	mainNamed := ""
	for _, b := range strings.Split(cargo, "[[bin]]")[1:] {
		b = regexp.MustCompile(`(?m)^\[`).Split(b, 2)[0]
		m := checks.Find(`(?m)^\s*name\s*=\s*"([^"]+)"`, b)
		if m == nil {
			continue
		}
		names = append(names, m[1])
		if !strings.Contains(b, "required-features") {
			plain = append(plain, m[1])
		}
		if regexp.MustCompile(`path\s*=\s*"(?:\./)?src/main\.rs"`).MatchString(b) || m[1] == pkg {
			mainNamed = m[1]
		}
	}
	if mainNamed == "" && ExistsIn(root, dir, "src/main.rs") {
		mainNamed = pkg
		names = append(names, pkg)
	}
	for _, g := range []string{"src/bin/*.rs", "src/bin/*/main.rs"} {
		fs, _ := filepath.Glob(filepath.Join(root, dir, filepath.FromSlash(g)))
		for _, f := range fs {
			n := strings.TrimSuffix(filepath.Base(f), ".rs")
			if n == "main" && strings.HasSuffix(g, "/main.rs") {
				n = filepath.Base(filepath.Dir(f))
			}
			if !checks.Contains(names, n) {
				names, plain = append(names, n), append(plain, n)
			}
		}
	}
	if len(names) < 2 {
		return ""
	}
	if mainNamed != "" {
		return mainNamed
	}
	if len(plain) > 0 {
		return plain[0]
	}
	return names[0]
}
