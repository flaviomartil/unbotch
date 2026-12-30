package plan

import (
	"path/filepath"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// A root script that starts only dev servers needs no build first, when the build is only theirs.
func TestScanNoBuildForRootDevServers(t *testing.T) {
	for _, c := range []struct {
		name, build, server string
		want                bool
	}{
		{"the build is the client's", "cd client && npm run build", "nodemon server.js", false},
		{"both parts' builds", "npm run build --prefix client && npm run build --prefix server", "nodemon server.js", false},
		{"it builds a folder they share", "npm run build --prefix shared && npm run build --prefix client", "nodemon server.js", true},
		{"it does more", "cd client && npm run build && node gen.js", "nodemon server.js", true},
		{"the server runs built files", "cd client && npm run build", "node dist/server.js", true},
	} {
		pl := ScanProject(testkit.Setup(t, map[string]string{
			"package.json":        `{"name":"hqm","scripts":{"dev":"concurrently \"npm run server\" \"npm run client\"","server":"cd server && npm run dev","client":"cd client && npm run dev","build":"` + c.build + `"}}`,
			"server/package.json": `{"scripts":{"dev":"` + c.server + `","build":"tsc"},"dependencies":{"express":"5"}}`,
			"client/package.json": `{"scripts":{"dev":"next dev","build":"next build"},"dependencies":{"next":"15"}}`,
		}))
		if got := partOf(t, pl, "hqm").Build != ""; got != c.want {
			t.Errorf("%s: build step %v, want %v:\n%s", c.name, got, c.want, pl.RunMD())
		}
	}
}

// The folder a step really fails in, through cd, --prefix and the scripts it calls.
func TestStepFolder(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{
		"package.json":        `{"scripts":{"build":"cd client && npm run build","web":"npm run build --prefix client","both":"npm run build --prefix client && npm run build --prefix server"}}`,
		"client/package.json": `{"scripts":{"build":"next build"}}`, "server/package.json": `{"scripts":{"build":"tsc"}}`,
	})
	for cmd, want := range map[string]string{"npm run build": "client", "npm run web": "client", "cd client && npm run build": "client",
		"npm run both": "", "npm test": "", "cd nowhere && make": ""} {
		if got := StepFolder(dir, cmd); got != filepath.Join(dir, want) {
			t.Errorf("%s: %s, want %s", cmd, got, want)
		}
	}
}
