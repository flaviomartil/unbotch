package services

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Each service takes the login its app's settings hold, by name only.
func TestWiderServiceLogins(t *testing.T) {
	for _, c := range []struct{ svc, env, key, want string }{
		{"neo4j", "NEO4J_URI=bolt://localhost:7687\nNEO4J_USER=neo4j\nNEO4J_PASSWORD=secret-12\n", "NEO4J_URI", "NEO4J_AUTH=neo4j/secret-12"},
		{"neo4j", "NEO4J_URI=bolt://localhost:7687\n", "NEO4J_URI", "NEO4J_AUTH=none"},
		{"couchdb", "COUCH=http://bob:pw-one@localhost:5984\n", "COUCH", "COUCHDB_USER=bob COUCHDB_PASSWORD=pw-one"},
		{"typesense", "TYPESENSE_URL=http://localhost:8108\nTYPESENSE_API_KEY=key-one\n", "TYPESENSE_URL", "TYPESENSE_API_KEY=key-one"},
		{"influxdb", "INFLUX_URL=http://localhost:8086\nINFLUX_TOKEN=tok-one\nINFLUX_ORG=shop\nINFLUX_BUCKET=m\n", "INFLUX_URL",
			"DOCKER_INFLUXDB_INIT_ORG=shop DOCKER_INFLUXDB_INIT_BUCKET=m DOCKER_INFLUXDB_INIT_ADMIN_TOKEN=tok-one"},
		{"vault", "VAULT_ADDR=http://localhost:8200\nVAULT_TOKEN=tok-two\n", "VAULT_ADDR", "VAULT_DEV_ROOT_TOKEN_ID=tok-two"},
		{"sqlserver", "DATABASE_URL=sqlserver://sa:Strong-Pw-1@localhost:1433\n", "DATABASE_URL", "MSSQL_SA_PASSWORD=Strong-Pw-1"},
	} {
		s := oneStart(t, c.env, plan.Need{Service: c.svc, Port: 4000, From: ".env:1 " + c.key})
		got := strings.Join(s.secretEnv, " ")
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: want %q, got %q", c.svc, c.want, got)
		}
		run := strings.Join(s.runArgs(), " ")
		for _, secret := range []string{"secret-12", "pw-one", "key-one", "tok-one", "tok-two", "Strong-Pw-1"} {
			if strings.Contains(run, secret) {
				t.Errorf("%s: a secret on the command line: %s", c.svc, run)
			}
		}
	}
}

// SQL Server's image takes no user but sa and refuses a weak password: a container the app
// couldn't log in to isn't offered. When it is, the question names Microsoft's licence.
func TestSQLServerContainer(t *testing.T) {
	for _, env := range []string{
		"DATABASE_URL=sqlserver://shop:Strong-Pw-1@localhost:1433\n",
		"DATABASE_URL=sqlserver://sa:weak@localhost:1433\n",
		"DATABASE_URL=sqlserver://localhost:1433\n",
	} {
		root := testkit.Setup(t, map[string]string{".env": env})
		if st := planStarts(root, "Shop", []string{"."}, []plan.Need{{Service: "sqlserver", Port: 1433, From: ".env:1 DATABASE_URL"}}, func(string) string { return "" }); len(st) != 0 {
			t.Errorf("%s: %+v", env, st)
		}
	}
	s := oneStart(t, "DATABASE_URL=sqlserver://sa:Strong-Pw-1@localhost:1433\n", plan.Need{Service: "sqlserver", Port: 1433, From: ".env:1 DATABASE_URL"})
	if q := s.question(); !strings.Contains(q, "licence") {
		t.Errorf("question: %s", q)
	}
}

// A project's own client or migrations can need another image than the usual one.
func TestImageForProject(t *testing.T) {
	for _, c := range []struct {
		svc   string
		files map[string]string
		want  string
	}{
		{"elasticsearch", map[string]string{"package.json": `{"dependencies":{"@opensearch-project/opensearch":"2"}}`}, "opensearchproject/opensearch:"},
		{"elasticsearch", map[string]string{"package.json": `{"dependencies":{"@elastic/elasticsearch":"8"}}`}, "elasticsearch:"},
		{"postgres", map[string]string{"migrations/1.sql": "CREATE EXTENSION IF NOT EXISTS postgis;"}, "postgis/postgis:"},
		{"postgres", map[string]string{"migrations/1.sql": "create extension timescaledb;"}, "timescale/timescaledb:"},
		{"postgres", map[string]string{"migrations/1.sql": "create extension vector;"}, "pgvector/pgvector:"},
		{"postgres", map[string]string{"migrations/1.sql": "create extension pgcrypto;"}, "postgres:"},
	} {
		root := testkit.Setup(t, c.files)
		st := planStarts(root, "Shop", []string{"."}, []plan.Need{{Service: c.svc, Port: 5555, From: "package"}}, func(string) string { return "" })
		if len(st) != 1 || !strings.HasPrefix(st[0].image, c.want) {
			t.Errorf("%s %v: want %s, got %+v", c.svc, c.files, c.want, st)
		}
	}
}

// Every service unbotch names can start in a container, and has a way to tell when it's ready.
func TestEveryServiceStarts(t *testing.T) {
	for svc := range plan.ServicePort {
		img, ok := containerImages[svc]
		if !ok || img.image == "" || img.port == 0 {
			t.Errorf("%s: no container", svc)
		}
		if strings.HasSuffix(img.image, ":latest") {
			t.Errorf("%s: a version, not latest: %s", svc, img.image)
		}
	}
}
