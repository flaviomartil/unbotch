package plan

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

var hashComment = regexp.MustCompile(`(?m)^\s*#.*$`)

// gemServices are gems that need a service to do their work. A Rails app often has the redis gem
// for production only, so it isn't here.
var gemServices = []struct{ gem, svc string }{{"sidekiq", "redis"}, {"resque", "redis"}, {"mongoid", "mongodb"}, {"mongo", "mongodb"},
	{"bunny", "rabbitmq"}, {"ruby-kafka", "kafka"}, {"rdkafka", "kafka"}, {"elasticsearch-rails", "elasticsearch"}, {"meilisearch-rails", "meilisearch"}}

var sqlAdapters = map[string]string{"postgresql": "postgres", "postgis": "postgres", "pgsql": "postgres", "pg": "postgres",
	"mysql2": "mysql", "trilogy": "mysql", "mysql": "mysql", "mariadb": "mysql"}

func scanRuby(root, dir string) ([]*Part, bool) {
	gemfile := hashComment.ReplaceAllString(readIn(root, dir, "Gemfile"), "")
	gems, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, dir)), "*.gemspec"))
	if gemfile == "" {
		return nil, len(gems) > 0
	}
	has := func(gem string) bool {
		return regexp.MustCompile(`(?m)^\s*gem[\s(]+["']` + regexp.QuoteMeta(gem) + `["']`).MatchString(gemfile)
	}
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, Install: "bundle install", role: "backend"}
	p.guess("install", "Gemfile")
	switch {
	case ExistsIn(root, dir, "config/application.rb") && ExistsIn(root, dir, "bin/rails"):
		p.Run, p.Port = "ruby bin/rails server", 3000
		p.guess("run", "bin/rails: a Rails app")
		p.guess("port", "Rails's default")
		if f, l, m := GrepIn(root, dir, 1, []string{".rb"}, regexp.MustCompile(`^\s*port\s+\(?ENV\.fetch\(["']PORT["']\)?\s*[,{]\s*["']?(\d{2,5})`)); f != "" {
			p.Port = checks.Atoi(m[1])
			p.guess("port", fmt.Sprintf("%s:%d", f, l))
		}
		p.Setup = []string{"ruby bin/rails db:prepare"}
		if m := checks.Find(`(?m)^    rails \((\d+)\.`, readIn(root, dir, "Gemfile.lock")); m != nil && checks.Atoi(m[1]) < 6 {
			p.Setup = []string{"ruby bin/rails db:create db:migrate"}
		}
		p.guess("setup", "Rails's database tasks")
		found := false
		for _, f := range []string{"config/database.yml", "config/database.yml.sample", "config/database.yml.example"} {
			// adapter: mysql2, or adapter: <%= ENV['DATABASE_ADAPTER'] || "mysql2" %>
			if m := checks.Find(`(?m)^\s*adapter:\s*(?:["']?(\w+)|<%=.*["'](\w+)["']\s*\)?\s*%>)`, readIn(root, dir, f)); m != nil {
				p.needFrom(sqlAdapters[m[1]+m[2]], filepath.ToSlash(filepath.Join(dir, f))+" "+m[1]+m[2])
				found = true
				break
			}
		}
		for _, g := range []string{"pg", "mysql2", "trilogy"} {
			if !found && has(g) && !has("sqlite3") {
				p.needPkg(sqlAdapters[g], "gem "+g)
				found = true
			}
		}
	case ExistsIn(root, dir, "_config.yml") && (has("jekyll") || has("github-pages")):
		p.Run, p.Port, p.role = "bundle exec jekyll serve", 4000, "frontend"
		p.guess("run", "_config.yml: a Jekyll site")
		p.guess("port", "Jekyll's default")
	case ExistsIn(root, dir, "config.ru"):
		p.Run, p.Port = "bundle exec rackup", 9292
		if has("puma") {
			p.Run = "bundle exec puma"
		}
		p.guess("run", "config.ru: a Rack app")
		p.guess("port", "Rack's default")
		if m := checks.Find(`(?m)^\s*port\s+\(?(?:ENV\.fetch\(["']PORT["']\)?\s*[,{]\s*)?["']?(\d{2,5})`, readIn(root, dir, "config/puma.rb")); m != nil && has("puma") {
			p.Port = checks.Atoi(m[1])
			p.guess("port", filepath.ToSlash(filepath.Join(dir, "config/puma.rb")))
		}
	default:
		f, _, _ := GrepIn(root, dir, 0, []string{".rb"}, regexp.MustCompile(`^\s*require\s+["']sinatra["']`))
		if f == "" {
			return nil, len(gems) > 0
		}
		p.Run, p.Port = "bundle exec ruby "+filepath.Base(f), 4567
		p.guess("run", "Sinatra app in "+f)
		p.guess("port", "Sinatra's default")
		for i, l := range strings.Split(readIn(root, ".", f), "\n") {
			if m := checks.Find(`^\s*set\s+:port,\s*(\d{2,5})`, l); m != nil {
				p.Port = checks.Atoi(m[1])
				p.guess("port", fmt.Sprintf("%s:%d", f, i+1))
			}
		}
	}
	switch {
	case ExistsIn(root, dir, "spec"):
		p.Test = "bundle exec rspec"
		p.guess("test", "a spec folder")
	case ExistsIn(root, dir, "test") && strings.Contains(p.Run, "bin/rails"):
		p.Test = "ruby bin/rails test"
		p.guess("test", "a test folder")
	}
	for _, s := range gemServices {
		if has(s.gem) {
			p.needPkg(s.svc, "gem "+s.gem)
		}
	}
	envNeeds(root, dir, p)
	return []*Part{p}, false
}

func scanPHP(root, dir string) ([]*Part, bool) {
	composer := readIn(root, dir, "composer.json")
	if composer == "" && (dir != "." || !ExistsIn(root, dir, "index.php")) {
		return nil, false // a stray .php file in another project
	}
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, role: "backend"}
	if composer != "" {
		p.Install = "composer install"
		p.guess("install", "composer.json")
	}
	p.Port = 8000
	switch {
	case ExistsIn(root, dir, "artisan"):
		p.Run, p.Test = "php artisan serve", ""
		p.guess("run", "artisan: a Laravel app")
		p.guess("port", "Laravel's default")
		if !hasAppKey(filepath.Join(root, dir)) {
			p.Setup = append(p.Setup, "php artisan key:generate")
		}
		p.Setup = append(p.Setup, "php artisan migrate")
		p.guess("setup", "Laravel's app key and migrations")
		if ExistsIn(root, dir, "tests") {
			p.Test = "php artisan test"
			if m := checks.Find(`"laravel/framework"\s*:\s*"[^\d"]*(\d+)`, composer); m != nil && checks.Atoi(m[1]) < 7 {
				p.Test = "php vendor/bin/phpunit" // artisan test came with Laravel 7
			}
			p.guess("test", "a tests folder")
		}
		if f, l, m := GrepIn(root, dir, 3, []string{".php"}, regexp.MustCompile(`^\s*'default'\s*=>\s*env\('DB_CONNECTION',\s*'(\w+)'\)`)); f != "" && !laravelPicksDB(filepath.Join(root, dir)) {
			p.needFrom(sqlAdapters[m[1]], fmt.Sprintf("%s:%d", f, l))
		}
		env, from := laravelSettings(filepath.Join(root, dir))
		for _, k := range checks.SortedKeys(env) {
			if svc := laravelService(k, env[k]); svc != "" {
				p.needFrom(svc, filepath.ToSlash(filepath.Join(dir, from))+" "+k)
			}
		}
	case ExistsIn(root, dir, "public/index.php"):
		p.Run = "php -S localhost:8000 -t public"
		p.guess("run", "public/index.php, with PHP's own server")
		p.guess("port", "chosen for PHP's own server")
	case ExistsIn(root, dir, "index.php"):
		p.Run = "php -S localhost:8000"
		p.guess("run", "index.php, with PHP's own server")
		p.guess("port", "chosen for PHP's own server")
	default:
		return nil, regexp.MustCompile(`"type"\s*:\s*"(?:library|\w+-(?:plugin|bundle|module))"|"autoload"\s*:`).MatchString(composer) && !strings.Contains(composer, `"type": "project"`)
	}
	if p.Test == "" && strings.Contains(composer, `"pestphp/pest"`) {
		p.Test = "php vendor/bin/pest"
		p.guess("test", "Pest in composer.json")
	}
	if p.Test == "" && composer != "" && (ExistsIn(root, dir, "phpunit.xml") || ExistsIn(root, dir, "phpunit.xml.dist") || ExistsIn(root, dir, "phpunit.dist.xml")) && strings.Contains(composer, "phpunit") {
		p.Test = "php vendor/bin/phpunit"
		p.guess("test", "PHPUnit's settings file")
	}
	if !strings.Contains(p.Run, "artisan") {
		if f, l, m := GrepIn(root, dir, 3, []string{".php"}, regexp.MustCompile(`\bnew\s+\\?(mysqli)\s*\(|\bmysqli_(connect)\s*\(|["'](mysql|pgsql):\w+=`)); f != "" {
			svc := "mysql"
			if m[3] == "pgsql" {
				svc = "postgres"
			}
			p.needFrom(svc, fmt.Sprintf("%s:%d", f, l))
		}
		envNeeds(root, dir, p)
	}
	return []*Part{p}, false
}

// laravelPicksDB: its .env, or the example, says which database, so the config's default doesn't count.
func laravelPicksDB(dir string) bool {
	env, _ := laravelSettings(dir)
	return env != nil
}

var (
	nodeRun    = regexp.MustCompile(`^(?:npm|pnpm|yarn|bun)\b`)
	rubyPHPRun = regexp.MustCompile(`^(?:ruby|bundle|rails|php)\b`)
)

// buildsAssets: p is the package.json scripts of a Ruby or PHP app in the same folder. They build
// its CSS and JavaScript, and share its .env without talking to its database.
func buildsAssets(p *Part, all []*Part) bool {
	if !nodeRun.MatchString(p.Run) {
		return false
	}
	for _, q := range all {
		if q != p && q.Folder == p.Folder && rubyPHPRun.MatchString(q.Run) {
			return true
		}
	}
	return false
}

// hasAppKey: Laravel's .env has its key. Making another would lock the app out of what the
// first one encrypted.
func hasAppKey(dir string) bool {
	return checks.ParseEnvFile(filepath.Join(dir, ".env"))["APP_KEY"] != ""
}

// HasAppKey is hasAppKey for a part that's about to run.
func HasAppKey(dir string) bool { return hasAppKey(dir) }

// laravelSettings is the project's .env, or its example, when it's Laravel's; and which it was.
func laravelSettings(dir string) (map[string]string, string) {
	for _, f := range []string{".env", ".env.example"} {
		env := checks.ParseEnvFile(filepath.Join(dir, f))
		if _, ok := env["APP_KEY"]; ok && env["DB_CONNECTION"] != "" {
			return env, f
		}
	}
	return nil, ""
}

// laravelService is the service one of Laravel's choices names, like QUEUE_CONNECTION=redis.
func laravelService(key, value string) string {
	switch key {
	case "DB_CONNECTION":
		return sqlAdapters[value]
	case "SESSION_DRIVER", "CACHE_STORE", "CACHE_DRIVER", "QUEUE_CONNECTION", "BROADCAST_DRIVER", "BROADCAST_CONNECTION":
		return map[string]string{"redis": "redis", "memcached": "memcached"}[value]
	}
	return ""
}

// laravelUses says whether Laravel's settings choose svc: its example names the address of Redis
// and MySQL whether the app uses them or not. ok is false when they aren't Laravel's.
func laravelUses(env map[string]string, svc string) (uses, ok bool) {
	if _, key := env["APP_KEY"]; !key || env["DB_CONNECTION"] == "" {
		return false, false
	}
	for k, v := range env {
		if laravelService(k, v) == svc {
			return true, true
		}
	}
	return false, databases[svc] || svc == "redis" || svc == "memcached"
}

// composerHooks are the scripts of composer.json an install runs by itself, as text.
func composerHooks(b []byte) map[string]string {
	var c struct{ Scripts map[string]json.RawMessage }
	if json.Unmarshal(b, &c) != nil {
		return nil
	}
	out := map[string]string{}
	for _, h := range []string{"pre-install-cmd", "post-install-cmd", "pre-autoload-dump", "post-autoload-dump"} {
		var one string
		var many []string
		if json.Unmarshal(c.Scripts[h], &one) == nil && one != "" {
			out[h] = one
		} else if json.Unmarshal(c.Scripts[h], &many) == nil && len(many) > 0 {
			out[h] = strings.Join(many, " && ")
		}
	}
	return out
}
