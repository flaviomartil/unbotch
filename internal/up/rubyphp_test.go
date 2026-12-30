package up

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestMovePortRubyPHP(t *testing.T) {
	for run, want := range map[string]string{
		"ruby bin/rails server":                 "ruby bin/rails server -p 3001",
		"bundle exec puma":                      "bundle exec puma -p 3001",
		"bundle exec rackup":                    "bundle exec rackup -p 3001",
		"bundle exec jekyll serve":              "bundle exec jekyll serve --port 3001",
		"php artisan serve":                     "php artisan serve --port=3001",
		"php -S localhost:8000 -t public":       "php -S localhost:3001 -t public",
		"morbo script/app":                      "morbo -l http://*:3001 script/app",
		"plackup app.psgi":                      "plackup -p 3001 app.psgi",
		"lein ring server-headless":             "lein ring server-headless 3001",
		`Rscript -e "shiny::runApp(port=3838)"`: `Rscript -e "shiny::runApp(port=3001)"`,
		"bundle exec ruby app.rb":               "",
		"dotnet run":                            "dotnet run -- --urls http://localhost:3001",
		"dotnet run --project a.csproj":         "dotnet run --project a.csproj -- --urls http://localhost:3001",
		"dotnet run -- --seed":                  "",
		"php artisan serve --port=8000":         "",
		"ruby bin/rails server -p 3000 -e":      "",
	} {
		p := &plan.UpPart{Part: &plan.Part{Run: run}}
		how, apply := movePort(p, 3001)
		if want == "" {
			if how != "" {
				t.Errorf("%s: no way is known, got %q", run, how)
			}
			continue
		}
		if how == "" {
			t.Errorf("%s: no way found", run)
			continue
		}
		if apply(); p.Run != want {
			t.Errorf("%s: %q, want %q", run, p.Run, want)
		}
	}
}

// A second key would lock the app out of what the first one encrypted.
func TestKeyGenerateOnlyWithoutAKey(t *testing.T) {
	for env, want := range map[string]int{"APP_KEY=\n": 2, "APP_KEY=base64:abc\n": 1} {
		dir := testkit.Setup(t, map[string]string{".env": env, "artisan": ""})
		p := &plan.UpPart{Part: &plan.Part{Run: "php artisan serve", Setup: []string{"php artisan key:generate", "php artisan migrate"}}, Kind: "php", Dir: dir}
		if getReady(p); len(p.Setup) != want {
			t.Errorf("%q: %v", env, p.Setup)
		}
	}
}

// unbotch up makes the key itself, so it doesn't ask anyone to fill it in.
func TestAppKeyIsNotAskedFor(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{".env": "APP_KEY=\nMAIL_TOKEN=\n", ".env.example": "APP_KEY=\nMAIL_TOKEN=\n"})
	names := func(setup ...string) string {
		p := &plan.UpPart{Part: &plan.Part{Setup: setup}, Dir: dir}
		assets := &plan.UpPart{Part: &plan.Part{}, Dir: dir} // Laravel's package.json, in the same folder
		return strings.Join(leftEmpty([]*plan.UpPart{assets, p}, filepath.Join(dir, ".env"), filepath.Join(dir, ".env.example")), " ")
	}
	if got := names("php artisan key:generate"); got != "MAIL_TOKEN" {
		t.Errorf("got %q", got)
	}
	if got := names(); got != "APP_KEY MAIL_TOKEN" {
		t.Errorf("nothing makes it here, got %q", got)
	}
}

// Laravel's example has AWS settings, which only S3 storage reads.
func TestLaravelAWSOnlyWithS3(t *testing.T) {
	for disk, want := range map[string]string{"local": "", "s3": "AWS_BUCKET"} {
		env := "APP_KEY=x\nFILESYSTEM_DISK=" + disk + "\nAWS_BUCKET=\n"
		dir := testkit.Setup(t, map[string]string{".env": env, ".env.example": env})
		if got := strings.Join(leftEmpty(nil, filepath.Join(dir, ".env"), filepath.Join(dir, ".env.example")), " "); got != want {
			t.Errorf("%s: %q, want %q", disk, got, want)
		}
	}
}

// Two parts in one folder read the same .env: it's asked about once.
func TestEnvAskedOnce(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{".env": "TOKEN=\n", ".env.example": "TOKEN=\n"})
	a, b := &plan.UpPart{Part: &plan.Part{Name: "a"}, Dir: dir, Root: dir}, &plan.UpPart{Part: &plan.Part{Name: "b"}, Dir: dir, Root: dir}
	all := []*plan.UpPart{a, b}
	testkit.CaptureStderr(t, func() {
		for _, p := range all {
			checkPart(p, all, map[int]string{})
		}
	})
	if a.Warnings != 1 || b.Warnings != 0 {
		t.Errorf("warnings %d and %d, want 1 and 0", a.Warnings, b.Warnings)
	}
}

func TestRubyPHPReinstallWhenTheLockChanges(t *testing.T) {
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	for kind, lock := range map[string]string{"ruby": "Gemfile.lock", "php": "composer.lock"} {
		dir := testkit.Setup(t, map[string]string{lock: "", "package.json": "{}"})
		p := &plan.UpPart{Part: &plan.Part{Install: "x"}, Kind: kind, Dir: dir}
		if kind == "php" {
			os.MkdirAll(filepath.Join(dir, "vendor"), 0o755)
		}
		mark(p, "install")
		if need, why := needsInstall(p); need {
			t.Errorf("%s: %s", kind, why)
		}
		later := time.Now().Add(time.Minute)
		os.Chtimes(filepath.Join(dir, lock), later, later)
		if need, _ := needsInstall(p); !need {
			t.Errorf("%s: %s changed", kind, lock)
		}
	}
	p := &plan.UpPart{Part: &plan.Part{Install: "composer install"}, Kind: "php", Dir: testkit.Setup(t, map[string]string{"composer.lock": ""})}
	mark(p, "install")
	if need, why := needsInstall(p); !need || !strings.Contains(why, "vendor") {
		t.Errorf("vendor was deleted: %v %q", need, why)
	}
}
