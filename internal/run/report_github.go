package run

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
)

// unbotch report --github writes for GitHub Actions: a job summary in GitHub's Markdown, and
// one error annotation on the line that broke. The unbotch GitHub Action runs it.

const githubHead = "### unbotch: why this step failed"

func githubText(t *rules.Target, r *rules.Result, d *checks.Diagnosis, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", githubHead)
	unknown := strings.HasPrefix(d.Cause, "I don't recognise")
	if unknown {
		b.WriteString("unbotch doesn't recognise this error, so it won't guess. The output below is the best clue.\n")
	} else if d.Likely {
		fmt.Fprintf(&b, "**Likely, not certain: %s**\n", d.Cause)
	} else {
		fmt.Fprintf(&b, "**%s**\n", d.Cause)
	}
	if d.File != "" {
		name := d.File
		if rel := workspacePath(d.File); rel != "" {
			name = rel
		} else if rel := checks.RelPath(d.File); rel != "" {
			name = rel
		}
		fmt.Fprintf(&b, "\nAt `%s:%d`: `%s`\n", filepath.ToSlash(name), d.Line, strings.ReplaceAll(rules.SrcLine(d.File, d.Line), "`", "'"))
	}
	if len(d.Checks)+len(d.Advice)+len(d.Fixes)+len(d.Earlier) > 0 {
		b.WriteString("\n")
	}
	for _, c := range d.SharedChecks() {
		fmt.Fprintf(&b, "- checked: %s\n", c)
	}
	if d.Earlier != "" {
		fmt.Fprintf(&b, "- %s\n", d.EarlierNote())
	}
	for _, a := range d.Advice {
		if !unknown {
			fmt.Fprintf(&b, "- try: %s\n", a)
		}
	}
	for _, f := range d.Fixes {
		fmt.Fprintf(&b, "- on your own machine, `unbotch` can do this for you: %s\n", f.Desc)
	}

	lines := strings.Split(strings.TrimRight(r.Out, "\n"), "\n")
	if len(lines) > 80 {
		lines = lines[len(lines)-80:]
	}
	wd, _ := os.Getwd()
	if rel := workspacePath(wd); rel != "" {
		wd = rel
	}
	fmt.Fprintf(&b, "\n<details><summary>Command, system and the last %d lines of output</summary>\n\n", len(lines))
	fmt.Fprintf(&b, "~~~~\n%s\n~~~~\n\nin `%s`, ", t.String(), filepath.ToSlash(wd))
	switch {
	case r.StartErr != nil:
		fmt.Fprintf(&b, "couldn't start: %v.", r.StartErr)
	default:
		fmt.Fprintf(&b, "exit code %d.", r.Exit)
	}
	fmt.Fprintf(&b, " %s %s", runtime.GOOS, runtime.GOARCH)
	for _, tool := range langTools[t.Lang] { // only the language's own tools: a summary stays short
		if v := toolVersion(tool); v != "" {
			fmt.Fprintf(&b, ", %s: %s", tool, v)
		}
	}
	fmt.Fprintf(&b, "\n\n~~~~\n%s\n~~~~\n\n</details>\n", strings.Join(lines, "\n"))
	return b.String()
}

func githubFoot(n removed, version string) string {
	s := fmt.Sprintf("\nExplained by [unbotch](https://github.com/pritam-ago/unbotch) %s, offline and with no AI.", version)
	if all := n.env + n.urls + n.secrets + n.names; all > 0 {
		s += fmt.Sprintf(" It took out %d secrets and personal details before writing this.", all)
	}
	return s + "\n\n"
}

// annotation is the workflow command that puts the cause on the line that broke, or on the
// step when there's no line. An error unbotch doesn't recognise gets none: it would only
// repeat the program's own error.
func annotation(d *checks.Diagnosis, env map[string]string) string {
	if d == nil || d.Echo || strings.HasPrefix(d.Cause, "I don't recognise") {
		return ""
	}
	msg, _ := redact(d.Cause, env)
	props := "title=unbotch"
	if f := workspacePath(d.File); f != "" && d.Line > 0 {
		props = fmt.Sprintf("file=%s,line=%d,%s", escapeProp(filepath.ToSlash(f)), d.Line, props)
	}
	return "::error " + props + "::" + escapeData(msg)
}

// workspacePath is file relative to the repository GitHub checked out, or "" outside it.
func workspacePath(file string) string {
	ws := os.Getenv("GITHUB_WORKSPACE")
	if file == "" || ws == "" {
		return ""
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(ws, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return rel
}

// GitHub's workflow commands escape these, so a message can't end the command or start another.
func escapeData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func escapeProp(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}
