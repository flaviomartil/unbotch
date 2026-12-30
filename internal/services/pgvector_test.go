package services

import (
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// A project that uses pgvector gets PostgreSQL with the extension; one that doesn't gets the
// official image.
func TestPgvectorImage(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node client", map[string]string{"api/package.json": `{"dependencies":{"pg":"8","pgvector":"0.2"}}`}, pgvectorImage},
		{"python client", map[string]string{"api/requirements.txt": "psycopg[binary]\npgvector==0.3\n"}, pgvectorImage},
		{"prisma schema", map[string]string{"api/prisma/schema.prisma": "datasource db {\n  provider   = \"postgresql\"\n  extensions = [vector]\n}\n"}, pgvectorImage},
		{"sql migration", map[string]string{"api/migrations/001_init.sql": "CREATE EXTENSION IF NOT EXISTS vector;\n"}, pgvectorImage},
		{"plain postgres", map[string]string{"api/package.json": `{"dependencies":{"pg":"8"}}`, "api/migrations/001.sql": "create table vectors(id int);\n"}, "postgres:16"},
		{"in node_modules only", map[string]string{"api/package.json": `{"dependencies":{"pg":"8"}}`, "api/node_modules/x/init.sql": "CREATE EXTENSION vector;\n"}, "postgres:16"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := testkit.Setup(t, c.files)
			st := planStarts(root, "shop", []string{"api"}, []plan.Need{{Service: "postgres", Port: 5432, From: "package"}}, func(string) string { return "" })
			if len(st) != 1 || st[0].image != c.want {
				t.Errorf("want %s: %+v", c.want, st)
			}
		})
	}
}
