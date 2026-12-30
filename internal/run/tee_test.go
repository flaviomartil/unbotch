package run

import (
	"strings"
	"testing"
)

// These print their errors on stdout, which unbotch otherwise leaves alone.
func TestPrintsErrorsOnStdout(t *testing.T) {
	for cmd, want := range map[string]bool{"pytest -x": true, ".venv/bin/pytest": true, "python -m pytest": true, "python app.py": false, "uv run pytest": true,
		"npm test": true, "tsc": true, "npx tsc": true, "vitest run": true, "go test ./...": true, "go run .": false, "node --test": true, "node app.js": false,
		"poetry run pytest": true, "mypy .": true, "dotnet test": true, "cargo test": true, "cargo run": false, "phpunit": true, "python manage.py runserver": false, "./gradlew build": true} {
		if got := errorsOnStdout(strings.Fields(cmd)); got != want {
			t.Errorf("%s: %v, want %v", cmd, got, want)
		}
	}
}
