package run

import (
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// A CI step is often a small shell script: `bash -c "npm ci && npm test"`. Rules look at the
// command that ran (npm ci, go test), so unbotch report reads the commands out of the script.

var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true}

// shellFlag is -c, or a cluster of short flags that ends in c, like -ec or -euc.
var shellFlag = regexp.MustCompile(`^-[a-z]*c$`)

// shellScript returns the script of `bash -c SCRIPT`, or "" when cmd isn't one.
func shellScript(cmd []string) string {
	if len(cmd) < 3 || !shells[checks.ToolName(cmd[0])] {
		return ""
	}
	for i := 1; i < len(cmd)-1; i++ {
		if shellFlag.MatchString(cmd[i]) {
			return cmd[i+1]
		}
		if !strings.HasPrefix(cmd[i], "-") {
			return "" // bash script.sh
		}
		if !strings.HasPrefix(cmd[i], "--") && strings.HasSuffix(cmd[i], "o") { // -o pipefail, -eo pipefail
			i++
		}
	}
	return ""
}

// Words that start a command but aren't the program, and commands that run nothing worth diagnosing.
var (
	wrappers = map[string]bool{"sudo": true, "time": true, "env": true, "exec": true, "command": true, "nohup": true}
	builtins = map[string]bool{"cd": true, "export": true, "set": true, "echo": true, "printf": true, "source": true, ".": true,
		"true": true, "false": true, "exit": true, "test": true, "[": true, "mkdir": true, "rm": true, "cp": true, "mv": true,
		"ls": true, "cat": true, "unset": true, "trap": true, "if": true, "then": true, "else": true, "fi": true, "do": true,
		"done": true, "for": true, "while": true}
)

// scriptCommands splits a shell script into its simple commands, each as words, in order. It
// understands quotes, comments, newlines, ; && || | and backslash line ends, which covers
// what CI steps usually hold. Shell builtins, variable assignments and wrappers like sudo are
// left out, so `cd web && CI=1 npm ci` gives [npm ci].
func scriptCommands(script string) [][]string {
	var cmds [][]string
	var words []string
	var word strings.Builder
	inWord := false
	endWord := func() {
		if inWord {
			words = append(words, word.String())
			word.Reset()
			inWord = false
		}
	}
	endCmd := func() {
		endWord()
		for len(words) > 0 && (assign.MatchString(words[0]) || wrappers[words[0]]) {
			w := words[0]
			words = words[1:]
			for wrappers[w] && len(words) > 0 && strings.HasPrefix(words[0], "-") { // sudo -E
				words = words[1:]
			}
		}
		if len(words) > 0 && !builtins[checks.ToolName(words[0])] {
			cmds = append(cmds, words)
		}
		words = nil
	}
	quote := byte(0)
	for i := 0; i < len(script); i++ {
		c := script[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' && i+1 < len(script) {
				i++
				word.WriteByte(script[i])
			} else {
				word.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote, inWord = c, true
		case c == '\\' && i+1 < len(script):
			i++
			if script[i] != '\n' { // a backslash at a line end continues the command
				word.WriteByte(script[i])
				inWord = true
			}
		case c == '#' && !inWord:
			for i < len(script) && script[i] != '\n' {
				i++
			}
			endCmd()
		case c == '\n' || c == ';' || c == '&' || c == '|' || c == '(' || c == ')':
			endCmd()
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	endCmd()
	return cmds
}

// shellLang is the language of the first command in the script that has one.
func shellLang(script string) string {
	for _, c := range scriptCommands(script) {
		if l := checks.LangOfCmd(c); l != "" {
			return l
		}
	}
	return ""
}
