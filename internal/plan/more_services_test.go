package plan

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Client packages for the services unbotch up can now start in a container of its own.
func TestScanMoreServiceClients(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node meilisearch and memjs", map[string]string{"package.json": `{"name":"api","scripts":{"start":"node a.js"},"dependencies":{"meilisearch":"0.44","memjs":"1"}}`, "a.js": "x"}, "meilisearch,memcached"},
		{"python elasticsearch and pymemcache", map[string]string{"requirements.txt": "fastapi\nelasticsearch==8.15\npymemcache\n", "main.py": "from fastapi import FastAPI\napp = FastAPI()\n"}, "elasticsearch,memcached"},
		{"node clickhouse and qdrant", map[string]string{"package.json": `{"name":"api","scripts":{"start":"node a.js"},"dependencies":{"@clickhouse/client":"1","@qdrant/js-client-rest":"1"}}`, "a.js": "x"}, "clickhouse,qdrant"},
		{"python clickhouse and qdrant", map[string]string{"requirements.txt": "fastapi\nclickhouse-connect\nqdrant-client\n", "main.py": "from fastapi import FastAPI\napp = FastAPI()\n"}, "clickhouse,qdrant"},
		{"addresses in .env", map[string]string{"package.json": `{"name":"api","scripts":{"start":"node a.js"}}`, "a.js": "x", ".env": "QDRANT_URL=http://localhost:6333\nCH=clickhouse://localhost:9000/x\n"}, "clickhouse:9000,qdrant"},
		{"go meilisearch", map[string]string{"go.mod": "module app\n\ngo 1.22\n\nrequire github.com/meilisearch/meilisearch-go v0.29.0\n", "main.go": "package main\n\nfunc main() {}\n"}, "meilisearch"},
	} {
		t.Run(c.name, func(t *testing.T) {
			pl := ScanProject(testkit.Setup(t, c.files))
			if len(pl.Parts) != 1 || strings.Join(pl.Parts[0].Needs, ",") != c.want {
				t.Errorf("want needs %s:\n%s", c.want, pl.RunMD())
			}
		})
	}
}
