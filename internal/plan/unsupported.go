package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Projects unbotch can't run yet, by the file that gives each away. Saying "this is a Ruby
// project, which I don't support yet" is a better answer than "nothing to run".
var otherStacks = []struct{ glob, name string }{
	{"Gemfile", "Ruby"}, {"*.gemspec", "Ruby"}, {"composer.json", "PHP"}, {"artisan", "PHP"}, {"mix.exs", "Elixir"},
	{"*.sln", ".NET"}, {"*.slnx", ".NET"}, {"*.csproj", ".NET"}, {"*.fsproj", ".NET"},
	{"pubspec.yaml", "Dart or Flutter"}, {"Package.swift", "Swift"}, {"build.sbt", "Scala"}, {"project.clj", "Clojure"}, {"deps.edn", "Clojure"},
	{"stack.yaml", "Haskell"}, {"*.cabal", "Haskell"}, {"build.zig", "Zig"}, {"rebar.config", "Erlang"}, {"dune-project", "OCaml"},
	{"deno.json", "Deno"}, {"deno.jsonc", "Deno"},
}

// rubyApp is a Gemfile for an app. Many mobile and Node projects have one only for build tools.
var rubyApp = regexp.MustCompile(`(?m)^\s*gem\s+["'](?:rails|sinatra|hanami|puma|unicorn|rack|jekyll|roda|grape)["']`)

// halfKnown are languages unbotch runs, but not every project of.
var halfKnown = map[string]bool{"Ruby": true, "PHP": true, ".NET": true, "Elixir": true, "Dart or Flutter": true, "Swift": true, "Scala": true, "Clojure": true,
	"Haskell": true, "Zig": true}

// otherStack is a stack unbotch doesn't support, and the file that says it's here.
type otherStack struct{ Name, File string }

// unsupported finds such stacks in root and the folders right below it. alongside: other parts
// were found, so a Gemfile alone isn't enough to call it a Ruby project.
func unsupported(root string, alongside bool) []otherStack {
	dirs := []string{"."}
	es, _ := os.ReadDir(root)
	for _, e := range es {
		if e.IsDir() && !scanSkip[e.Name()] && !strings.HasPrefix(e.Name(), ".") {
			dirs = append(dirs, e.Name())
		}
	}
	var out []otherStack
	seen := map[string]bool{}
	for _, d := range dirs {
		for _, s := range otherStacks {
			fs, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, d)), s.glob))
			if len(fs) == 0 || seen[s.name] {
				continue
			}
			if halfKnown[s.name] {
				b, _ := os.ReadFile(fs[0])
				if alongside && s.name == "Ruby" && !rubyApp.Match(b) || knownPart(root, d, s.name) {
					continue
				}
			}
			sort.Strings(fs)
			rel, _ := filepath.Rel(root, fs[0])
			seen[s.name] = true
			out = append(out, otherStack{s.name, filepath.ToSlash(rel)})
		}
	}
	return out
}

// knownPart: the plan has this folder's Ruby, PHP or other half-known language already, as a part or a library.
func knownPart(root, dir, stack string) bool {
	scan := scanRuby
	dirs := []string{dir}
	switch stack {
	case "PHP":
		scan = scanPHP
	case "Ruby":
	case ".NET": // a solution's projects are in folders below it
		scan, dirs = scanDotnet, projectDirs(root)
	default:
		scan, dirs = map[string]func(string, string) ([]*Part, bool){"Elixir": scanElixir, "Dart or Flutter": scanDart, "Swift": scanSwift, "Scala": scanScala,
			"Clojure": scanClojure, "Haskell": scanHaskell, "Zig": scanZig}[stack], projectDirs(root)
	}
	for _, d := range dirs {
		if parts, lib := scan(root, d); lib || len(parts) > 0 {
			return true
		}
	}
	return false
}

// escapeGlob keeps a folder whose name has [ in it (Next.js routes do) from being read as a pattern.
func escapeGlob(dir string) string { return strings.ReplaceAll(dir, "[", "[[]") }

// Unsupported says, in a sentence, what's here that unbotch can't run yet, or "".
func Unsupported(root string, alongside bool) string {
	ss := unsupported(root, alongside)
	if len(ss) == 0 {
		return ""
	}
	var names, files []string
	for _, s := range ss {
		names, files = append(names, s.Name), append(files, s.File)
	}
	if alongside && len(ss) == 1 && halfKnown[names[0]] {
		return fmt.Sprintf("There's also %s here (%s), but nothing says how it starts: this plan leaves it out.", names[0], files[0])
	}
	if alongside {
		return fmt.Sprintf("There's also %s here (%s), which I don't support yet: this plan leaves it out.", listAnd(names), strings.Join(files, ", "))
	}
	if len(ss) == 1 && halfKnown[names[0]] {
		return fmt.Sprintf("This is %s %s project (%s), but nothing in it says how it starts. Its README is the best place to look. "+
			"I can still run a command you give me and explain its errors: unbotch <command>", article(names[0]), names[0], files[0])
	}
	return fmt.Sprintf("This is %s %s project (%s), which I don't support yet. Its README is the best place to start. "+
		"I can still run a command you give me and explain errors I know, like a busy port: unbotch <command>", article(names[0]), listAnd(names), strings.Join(files, ", "))
}

func article(name string) string {
	if strings.ContainsRune("AEIO", rune(name[0])) {
		return "an"
	}
	return "a"
}

func listAnd(s []string) string {
	if len(s) == 1 {
		return s[0]
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}
