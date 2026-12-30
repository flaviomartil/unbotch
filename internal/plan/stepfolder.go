package plan

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// leaf is a command that a step comes down to, with the folder it runs in.
type leaf struct{ dir, cmd string }

var thenNext = regexp.MustCompile(`\s*(?:&&|;)\s*`)

// leaves follows cmd, run in dir, through cd, --prefix and package.json scripts, to the commands
// that do the work. What it can't follow is a leaf as it is.
func leaves(dir, cmd string, depth int) []leaf {
	if depth > 8 || strings.ContainsAny(cmd, "\"'|") {
		return []leaf{{dir, cmd}}
	}
	var out []leaf
	for _, piece := range thenNext.Split(strings.TrimSpace(cmd), -1) {
		f := strings.Fields(piece)
		if len(f) == 0 {
			continue
		}
		if f[0] == "cd" && len(f) == 2 {
			to := filepath.Join(dir, filepath.FromSlash(f[1]))
			if st, err := os.Stat(to); err != nil || !st.IsDir() {
				return append(out, leaf{dir, piece})
			}
			dir = to
			continue
		}
		in, script := scriptCall(dir, f)
		if pkg := ReadJSONPkg(filepath.Join(in, "package.json")); script != "" && pkg != nil && pkg.Scripts[script] != "" {
			out = append(out, leaves(in, pkg.Scripts[script], depth+1)...)
		} else {
			out = append(out, leaf{in, piece})
		}
	}
	return out
}

// scriptCall reads "npm run build --prefix client" as the folder and the script it runs, or "".
func scriptCall(dir string, f []string) (string, string) {
	if !checks.Contains([]string{"npm", "pnpm", "yarn", "bun"}, f[0]) {
		return dir, ""
	}
	in, script := dir, ""
	for i := 1; i < len(f); i++ {
		flag, val, eq := strings.Cut(f[i], "=")
		switch {
		case checks.Contains([]string{"--prefix", "-C", "--dir", "--cwd"}, flag):
			if !eq && i+1 < len(f) {
				i++
				val = f[i]
			}
			in = filepath.Join(dir, filepath.FromSlash(val))
		case strings.HasPrefix(f[i], "-"):
			return dir, "" // a workspace, or something else this can't follow
		case script == "" && (f[i] == "run" || f[i] == "run-script"):
		case script == "":
			script = f[i]
		default:
			return dir, ""
		}
	}
	return in, script
}

// StepFolder is the folder where cmd, run in dir, does its work, when that's one folder: "npm run
// build" can be "cd client && npm run build". An error is about the files there.
func StepFolder(dir, cmd string) string {
	in := ""
	for _, l := range leaves(dir, cmd, 0) {
		if in != "" && l.dir != in {
			return dir
		}
		in = l.dir
	}
	if in == "" {
		return dir
	}
	return in
}

// buildsOnly says whether the root's build does nothing but build the parts in folders.
func buildsOnly(root string, pkg *nodePkg, folders []string) bool {
	theirs := map[leaf]bool{}
	for _, f := range folders {
		dir := filepath.Join(root, f)
		if sub := ReadJSONPkg(filepath.Join(dir, "package.json")); sub != nil && sub.Scripts["build"] != "" {
			for _, l := range leaves(dir, sub.Scripts["build"], 1) {
				theirs[l] = true
			}
		}
	}
	for _, l := range leaves(root, pkg.Scripts["build"], 1) {
		if !theirs[l] {
			return false
		}
	}
	return true
}
