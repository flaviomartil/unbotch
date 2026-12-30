package rules

import (
	"os"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Each error text was printed on 2026-12-29 by the tool named, on a small project made for it.
// Paths are shortened. Ruby 3.3.6, Bundler 4.0, Rails 8.1, PHP 8.3, Laravel 13, pip 26.3,
// uvicorn, Flask 3, cargo 1.100, Next.js 16, node-gyp 11.
var newLangCases = []ruleCase{
	{name: "ruby gem not installed", lang: "ruby", out: "/lib/bundler/resolver.rb:367:in `raise_not_found!': Could not find gem 'sinatra (= 3.0.0)' in locally installed gems. (Bundler::GemNotFound)\n\tfrom /lib/bundler/resolver.rb:529:in `block in prepare_dependencies'\n",
		want: "a gem in the Gemfile isn't installed: sinatra", fix: "?", files: map[string]string{"Gemfile": "gem 'sinatra', '3.0.0'\n"}},
	{name: "ruby version", lang: "ruby", out: "Your Ruby version is 3.3.6, but your Gemfile specified 2.7.0\n", want: "wants Ruby 2.7.0, and this is Ruby 3.3.6"},
	{name: "ruby require, no Gemfile", lang: "ruby", out: "<internal:/lib/ruby/3.3.0/rubygems/core_ext/kernel_require.rb>:136:in `require': cannot load such file -- sinatra (LoadError)\n\tfrom lone.rb:1:in `<main>'\n", want: "gem install sinatra"},
	{name: "ruby require, own file", lang: "ruby", out: "a.rb:1:in `require_relative': cannot load such file -- /app/lib/cart (LoadError)\n", want: "that's a file of the project"},
	{name: "ruby require, not in the Gemfile", lang: "ruby", out: "a.rb:1:in `require': cannot load such file -- sinatra (LoadError)\n", want: "bundle add sinatra", files: map[string]string{"Gemfile": "gem 'rack'\n"}},
	{name: "rails adapter gem", lang: "ruby", out: "/lib/bundler/rubygems_integration.rb:215:in `block (2 levels) in replace_gem': Error loading the 'postgresql' Active Record adapter. Missing a gem it depends on? pg is not part of the bundle. Add it to your Gemfile. (LoadError)\n", want: "bundle add pg"},
	{name: "rails already running", lang: "ruby", out: "=> Booting Puma\nA server is already running (pid: 30774, file: /blog/tmp/pids/server.pid).\nExiting\n", want: "process 30774"},
	{name: "rails pending migration", lang: "ruby", out: "ActiveRecord::PendingMigrationError (\n\nMigrations are pending. To resolve this issue, run:\n\n        bin/rails db:migrate\n\nYou have 1 pending migration:\n", want: "ruby bin/rails db:migrate", fix: "run the migrations", files: map[string]string{"bin/rails": ""}},
	{name: "rails no table", lang: "ruby", out: "/gems/sqlite3-2.12.0/lib/sqlite3/statement.rb:36:in `prepare': SQLite3::SQLException: no such table: posts: (ActiveRecord::StatementInvalid)\nSELECT COUNT(*) FROM \"posts\"\n", want: "no table posts yet", fix: "run the migrations (ruby bin/rails db:migrate)", files: map[string]string{"bin/rails": ""}},
	{name: "ruby nil", lang: "ruby", out: "n.rb:1:in `a': undefined method `upcase' for nil (NoMethodError)\n\ndef a; nil.upcase; end\n          ^^^^^^^\n\tfrom n.rb:2:in `<main>'\n", want: "something is nil", files: map[string]string{"n.rb": "def a; nil.upcase; end\na\n"}},
	{name: "ruby 3.4 quotes", lang: "ruby", out: "n.rb:1:in 'Object#a': undefined method 'upcase' for nil (NoMethodError)\n\tfrom n.rb:2:in '<main>'\n", want: "something is nil"},
	{name: "ruby ENV.fetch", lang: "ruby", out: "e.rb:1:in `fetch': key not found: \"SECRET_KEY\" (KeyError)\n\tfrom e.rb:1:in `<main>'\n", want: "environment variable SECRET_KEY isn't set", files: map[string]string{"e.rb": "ENV.fetch(\"SECRET_KEY\")\n"}},
	{name: "ruby syntax", lang: "ruby", out: "s.rb: --> s.rb\nUnmatched keyword, missing `end' ?\n> 1  def a\ns.rb:2: syntax error, unexpected end-of-input, expecting `end' or dummy end (SyntaxError)\n  puts 1\n        ^\n", want: "has no end"},
	{name: "ruby refused", lang: "ruby", out: "c.rb:2:in `initialize': Connection refused - connect(2) for \"127.0.0.1\" port 5432 (Errno::ECONNREFUSED)\n\tfrom c.rb:2:in `<main>'\n", want: "127.0.0.1:5432", fix: "?"},

	{name: "php vendor missing", lang: "php", out: "PHP Warning:  require(/app/vendor/autoload.php): Failed to open stream: No such file or directory in /app/index.php on line 2\nPHP Fatal error:  Uncaught Error: Failed opening required '/app/vendor/autoload.php' (include_path='.:/usr/share/php') in /app/index.php:2\nStack trace:\n#0 {main}\n  thrown in /app/index.php on line 2\n",
		want: "packages aren't installed", fix: "?", files: map[string]string{"composer.json": "{}"}},
	{name: "composer extension", lang: "php", out: "Your requirements could not be resolved to an installable set of packages.\n\n  Problem 1\n    - Root composer.json requires PHP extension ext-imagick * but it is missing from your system. Install or enable PHP's imagick extension.\n", want: "needs the PHP extension imagick"},
	{name: "composer php version", lang: "php", out: "PHP Fatal error:  Uncaught RuntimeException: Composer detected issues in your platform: Your Composer dependencies require a PHP version \">= 8.3.0\". You are running 8.1.2. in /app/vendor/composer/platform_check.php:22\n", want: "need PHP >= 8.3.0, and this is PHP 8.1.2"},
	{name: "laravel key", lang: "php", out: "[2026-12-29 19:27:36] production.ERROR: No application encryption key has been specified. {\"exception\":\"[object] (Illuminate\\\\Encryption\\\\MissingAppKeyException(code: 0)\n", want: "APP_KEY", fix: "php artisan key:generate", files: map[string]string{"artisan": "", ".env": "APP_KEY=\n"}},
	{name: "laravel key, no .env", lang: "php", out: "No application encryption key has been specified.\n", want: "copy .env.example to .env", files: map[string]string{"artisan": ""}},
	{name: "laravel database down", lang: "php", out: "   Illuminate\\Database\\QueryException \n\n  SQLSTATE[HY000] [2002] Connection refused (Connection: mysql, Host: 127.0.0.1, Port: 3306, Database: laravel, SQL: select 1)\n", want: "127.0.0.1:3306", fix: "?"},
	{name: "php driver", lang: "php", out: "PHP Fatal error:  Uncaught PDOException: could not find driver in /app/pdo.php:2\nStack trace:\n#0 /app/pdo.php(2): PDO->__construct()\n#1 {main}\n  thrown in /app/pdo.php on line 2\n", want: "no driver for pgsql: the extension pdo_pgsql", files: map[string]string{".env": "DB_CONNECTION=pgsql\n"}},
	{name: "php class", lang: "php", out: "PHP Fatal error:  Uncaught Error: Class \"Foo\\Bar\" not found in /app/cl.php:2\nStack trace:\n#0 {main}\n  thrown in /app/cl.php on line 2\n", want: "composer dump-autoload"},
	{name: "php syntax", lang: "php", out: "PHP Parse error:  syntax error, unexpected token \"echo\", expecting \",\" or \";\" in /app/sy.php on line 3\n", want: "semicolon"},
	{name: "php own function", lang: "php", out: "PHP Fatal error:  Uncaught Error: Call to undefined function bcrypt_all() in /app/a.php:2\n", want: "no function has that name"},
	{name: "php server port", lang: "php", out: "[Tue Dec 29 19:27:00 2026] Failed to listen on 127.0.0.1:59999 (reason: Address already in use)\n", want: "port 59999", fix: "?"},

	{name: "pg_config", lang: "python", out: "Error: pg_config executable not found.\n\npg_config is required to build psycopg2 from source.\n", want: "psycopg2-binary"},
	{name: "libpq-fe.h", lang: "python", out: "      ./psycopg/psycopg.h:36:10: fatal error: libpq-fe.h: No such file or directory\n         36 | #include <libpq-fe.h>\n      compilation terminated.\n", want: "psycopg2-binary"},
	{name: "no release for this python", lang: "python", out: "ERROR: Ignored the following versions that require a different python version: 1.10.0 Requires-Python >=3.8,<3.12; 1.6.2 Requires-Python >=3.7,<3.10\nERROR: Could not find a version that satisfies the requirement scipy==1.6.2 (from versions: 1.14.1, 1.15.0)\nERROR: No matching distribution found for scipy==1.6.2\n",
		want: "like >=3.7,<3.10"},
	{name: "a name pip doesn't know", lang: "python", out: "ERROR: Could not find a version that satisfies the requirement reqeusts (from versions: none)\nERROR: No matching distribution found for reqeusts\n", want: "one letter off requests"},
	{name: "uvicorn module", lang: "python", out: "ERROR:    Error loading ASGI app. Could not import module \"main\".\n", want: "uvicorn app.main:api", files: map[string]string{"app/main.py": "from fastapi import FastAPI\napi = FastAPI()\n"}},
	{name: "uvicorn attribute", lang: "python", out: "ERROR:    Error loading ASGI app. Attribute \"app\" not found in module \"m\".\n", want: "uvicorn m:api", files: map[string]string{"m.py": "api = FastAPI()\n"}},
	{name: "flask app", lang: "python", out: "Usage: flask run [OPTIONS]\nTry 'flask run --help' for help.\n\nError: Could not locate a Flask application. Use the 'flask --app' option, 'FLASK_APP' environment variable, or a 'wsgi.py' or 'app.py' file in the current directory.\n", want: "flask --app shop run", files: map[string]string{"shop.py": "from flask import Flask\nsite = Flask(__name__)\n"}},

	{name: "rust linker", lang: "rust", out: "   Compiling a v0.1.0 (/app)\nerror: linker `cc` not found\n  |\n  = note: No such file or directory (os error 2)\n\nerror: could not compile `a` (bin \"a\") due to 1 previous error\n", want: "C toolchain"},
	{name: "rust openssl", lang: "rust", out: "error: failed to run custom build command for `openssl-sys v0.9.119`\n\nCaused by:\n  process didn't exit successfully\n", want: "OpenSSL's development files"},
	{name: "rust too old", lang: "rust", out: "error: rustc 1.100.1 is not supported by the following package:\n  a@0.1.0 requires rustc 1.999\n", want: "needs Rust 1.999 or newer, and this is Rust 1.100.1"},

	{name: "next start, no build", lang: "node", out: "Error: Could not find a production build in the '.next' directory. Try building your app with 'next build' before starting the production server. https://nextjs.org/docs/messages/production-start-no-build-id\n    at setupFsCheck (/app/node_modules/next/dist/server/lib/router-utils/filesystem.js:264:19)\n",
		want: "there isn't one yet", fix: "build it first", files: map[string]string{"package.json": `{"scripts":{"build":"next build","start":"next start"}}`}},
	{name: "gyp finds no python", lang: "node", out: "npm error path /app/node_modules/bcrypt\nnpm error gyp ERR! find Python \nnpm error gyp ERR! find Python Python is not set from command line or npm configuration\nnpm error gyp ERR! find Python You need to install the latest version of Python.\nnpm error gyp ERR! configure error \n", want: "bcrypt has to be built here"},
}

func TestNewLanguages(t *testing.T) {
	for _, c := range newLangCases {
		t.Run(c.name, func(t *testing.T) { checkRule(t, c) })
		t.Run(c.name+", language unknown", func(t *testing.T) { c.lang = ""; checkRule(t, c) }) // as unbotch explain sees it
	}
}

// Near misses that must stay with other rules, or with none.
func TestNewLanguagesQuiet(t *testing.T) {
	for _, c := range []struct{ name, lang, out string }{
		{"a build exists", "node", "Error: Could not find a production build of the parser\n"},
		{"rails says it started", "ruby", "=> Booting Puma\n* Listening on http://127.0.0.1:3000\n"},
		{"php only warns", "php", "PHP Warning:  Undefined variable $a in /app/a.php on line 3\n"},
	} {
		if d := firstMatch(&Target{Lang: c.lang}, &Result{Exit: 1, Out: c.out}); known(d) {
			t.Errorf("%s: %q", c.name, d.Cause)
		}
	}
}

// The fix for a server told the wrong module changes only the name it was given.
func TestServerTargetFix(t *testing.T) {
	inProject(t, map[string]string{"app/main.py": "api = FastAPI()\n"})
	tg := &Target{Lang: "python", Cmd: []string{"uvicorn", "main:app", "--reload"}}
	d := Diagnose(tg, &Result{Exit: 1, Out: "ERROR:    Error loading ASGI app. Could not import module \"main\".\n"})
	if len(d.Fixes) != 1 || d.Fixes[0].Apply() != nil || tg.Cmd[1] != "app.main:api" || tg.Cmd[2] != "--reload" {
		t.Errorf("%v %+v", tg.Cmd, d.Fixes)
	}
}

func inProject(t *testing.T, files map[string]string) {
	t.Helper()
	wd, _ := os.Getwd()
	os.Chdir(testkit.Setup(t, files))
	t.Cleanup(func() { os.Chdir(wd) })
}

func TestToolInstall(t *testing.T) {
	for _, c := range [][3]string{{"uv", "linux", "astral.sh"}, {"uv", "windows", "powershell"}, {"poetry", "linux", "pipx install poetry"},
		{"bundle", "windows", "gem install bundler"}, {"composer", "darwin", "brew install composer"}, {"php", "linux", "php-cli"}, {"ruby", "windows", "rubyinstaller.org"}} {
		if got := ToolInstall(c[0], c[1]); !strings.Contains(got, c[2]) {
			t.Errorf("%s on %s: %q", c[0], c[1], got)
		}
	}
	if got := ToolInstall("left-pad", "linux"); got != "" {
		t.Errorf("a tool it doesn't know: %q", got)
	}
}
