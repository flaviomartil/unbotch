package plan

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestUnsupportedStacksAreNamed(t *testing.T) {
	node := `{"name":"x","scripts":{"dev":"node a.js"}}`
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string // in the plan's text; "" means no word of another stack
	}{
		{"rails", map[string]string{"Gemfile": "gem \"rails\"\n", "app/x.rb": ""}, "This is a Ruby project (Gemfile)"},
		{"rails with a package.json for its assets", map[string]string{"Gemfile": "gem 'rails', '~> 8'\n", "package.json": `{"name":"assets","devDependencies":{"x":"1"}}`}, "This is a Ruby project"},
		{"php", map[string]string{"composer.json": "{}"}, "This is a PHP project"},
		{"elixir", map[string]string{"mix.exs": ""}, "This is a Elixir project"},
		{".net in a folder", map[string]string{"src/Shop.csproj": ""}, "This is a .NET project (src/Shop.csproj)"},
		{"laravel with vite", map[string]string{"composer.json": "{}", "package.json": node, "a.js": "require('http').createServer().listen(3000)"}, "There's also PHP here (composer.json)"},
		{"react native's Gemfile", map[string]string{"Gemfile": "gem 'cocoapods'\n", "package.json": node, "a.js": "1"}, ""},
		{"node alone", map[string]string{"package.json": node, "a.js": "1"}, ""},
		{"empty", map[string]string{"notes.txt": "x"}, "nothing to run"},
	} {
		t.Run(c.name, func(t *testing.T) {
			pl := ScanProject(testkit.Setup(t, c.files))
			if c.want == "" && strings.Contains(pl.Text, "support") || !strings.Contains(pl.Text, strings.Replace(c.want, "a Elixir", "an Elixir", 1)) {
				t.Errorf("want %q, got %q", c.want, pl.Text)
			}
		})
	}
}
