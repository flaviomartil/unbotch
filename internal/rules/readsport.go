package rules

import (
	"path/filepath"
	"regexp"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// srcExts are the files PortFromEnv reads.
var srcExts = []string{".js", ".mjs", ".cjs", ".ts", ".jsx", ".tsx", ".go", ".py", ".java"}

// dotenvWins is a call that lets .env replace what the environment already sets.
var dotenvWins = regexp.MustCompile(`godotenv\.Overload\(|load_dotenv\([^)]*override\s*=\s*True|dotenv.*override\s*:\s*true`)

// Viper reads the environment only when it's told to.
var (
	viperEnv  = regexp.MustCompile(`\.AutomaticEnv\(\)`)
	viperPort = regexp.MustCompile(`(?i)\bget(?:string|int)?\(\s*"port"\s*\)|mapstructure:"port"`)
)

// PortFromEnv finds where the code in dir reads PORT from the environment, so that setting PORT
// for one run moves the program: the file and line, or "".
func PortFromEnv(dir string) (string, int) {
	if checks.ParseEnvFile(filepath.Join(dir, ".env"))["PORT"] != "" {
		if f, _, _ := plan.GrepIn(dir, ".", 3, srcExts, dotenvWins); f != "" {
			return "", 0
		}
	}
	if f, n, _ := plan.GrepIn(dir, ".", 3, srcExts, ReadsPort); f != "" {
		return f, n
	}
	if f, _, _ := plan.GrepIn(dir, ".", 3, []string{".go"}, viperEnv); f != "" {
		f, n, _ := plan.GrepIn(dir, ".", 3, []string{".go"}, viperPort)
		return f, n
	}
	return "", 0
}
