package rules

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// portConfigs are framework settings files that can name the port, which win over PORT.
var portConfigs = []string{"vite.config.*", "nuxt.config.*", "angular.json", "vue.config.js", "webpack.config.*",
	"application.properties", "application.yml", "application.yaml",
	"src/main/resources/application.properties", "src/main/resources/application.yml", "src/main/resources/application.yaml"}

// fixedPort finds where port is set by a flag or a settings file, so that setting PORT would
// change nothing: the file or command, and the words that set it.
func fixedPort(t *Target, port int) (where, how string) {
	n := strconv.Itoa(port)
	flag := regexp.MustCompile(`(?:^|\s)((?:--port|-p|--server\.port|-Dserver\.port)[= ]` + n + `|--(?:bind|host|listen)[= ]\S*:` + n + `)(?:\s|$)`)
	cmd := strings.Join(t.Cmd, " ")
	if m := flag.FindStringSubmatch(cmd); m != nil {
		return "the command", m[1]
	}
	if name := scriptName(t.Cmd); name != "" {
		if pkg := plan.ReadJSONPkg("package.json"); pkg != nil {
			if m := flag.FindStringSubmatch(pkg.Scripts[name]); m != nil {
				return "the " + name + " script in package.json", m[1]
			}
		}
	}
	set := regexp.MustCompile(`["']?\bport["']?\s*[:=]\s*["']?` + n + `\b`)
	for _, g := range portConfigs {
		fs, _ := filepath.Glob(g)
		for _, f := range fs {
			for _, l := range checks.ReadLines(f) {
				if c := strings.TrimSpace(l); strings.HasPrefix(c, "//") || strings.HasPrefix(c, "#") {
					continue
				}
				if m := set.FindString(l); m != "" {
					return filepath.ToSlash(f), m
				}
			}
		}
	}
	return "", ""
}

// scriptName is the package.json script a command runs: "dev" for npm run dev, "start" for npm start.
func scriptName(cmd []string) string {
	if len(cmd) < 2 {
		return ""
	}
	switch checks.ToolName(cmd[0]) {
	case "npm", "pnpm", "yarn", "bun":
		if cmd[1] == "run" && len(cmd) > 2 {
			return cmd[2]
		}
		return cmd[1]
	}
	return ""
}
