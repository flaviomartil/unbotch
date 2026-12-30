package plan

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// The services added after 0.9: found by their clients, by their addresses, and, on ports many
// programs use (3000, 8000, 8080), only by a setting's name.
func TestScanWiderServices(t *testing.T) {
	node := func(deps string) map[string]string {
		return map[string]string{"package.json": `{"name":"api","scripts":{"start":"node a.js"},"dependencies":{` + deps + `}}`, "a.js": "x"}
	}
	env := func(s string) map[string]string {
		f := node("")
		f[".env"] = s
		return f
	}
	py := func(deps string) map[string]string {
		return map[string]string{"requirements.txt": "fastapi\n" + deps, "main.py": "from fastapi import FastAPI\napp = FastAPI()\n"}
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node cassandra", node(`"cassandra-driver":"4"`), "cassandra"},
		{"node neo4j", node(`"neo4j-driver":"5"`), "neo4j"},
		{"node sql server", node(`"mssql":"11"`), "sqlserver"},
		{"node mqtt, an extra", node(`"mqtt":"5"`), ""},
		{"node mqtt, connected to", func() map[string]string {
			f := node(`"mqtt":"5"`)
			f["a.js"] = "const c = require('mqtt').connect('mqtt://localhost:1883')\n"
			return f
		}(), "mqtt"},
		{"node temporal", node(`"@temporalio/worker":"1"`), "temporal"},
		{"node opensearch", node(`"@opensearch-project/opensearch":"2"`), "elasticsearch"},
		{"python neo4j and influx", py("neo4j\ninfluxdb-client\n"), "neo4j"},
		{"go cassandra", map[string]string{"go.mod": "module app\n\ngo 1.22\n\nrequire github.com/gocql/gocql v1.6.0\n", "main.go": "package main\n\nfunc main() {}\n"}, "cassandra"},
		{"addresses with their own scheme", env("A=bolt://localhost:7687\nB=mqtt://localhost:1883\nC=neo4j://localhost\n"), "mqtt,neo4j"},
		{"addresses on their own port", env("A=http://localhost:5984\nB=http://localhost:8108\nC=http://localhost:8086\nD=http://localhost:4566\n"), "couchdb,influxdb,localstack,typesense"},
		{"S3 on LocalStack's port", env("S3_ENDPOINT=http://localhost:4566\n"), "localstack"},
		{"a shared port and a telling name", env("WEAVIATE_URL=http://localhost:8080\nCHROMA_URL=http://localhost:8000\n"), "chroma,weaviate"},
		{"DynamoDB on its own machine", env("DYNAMODB_ENDPOINT=http://localhost:8000\n"), "dynamodb"},
		{"a shared port and a plain name", env("API_URL=http://localhost:8000\nWEB=http://localhost:8080\nHOOK=http://localhost:3000\nX_HOST=localhost\nX_PORT=8000\n"), ""},
		{"a hosted one", env("WEAVIATE_URL=https://x.weaviate.cloud\nINFLUX_URL=https://eu.influxdata.com\n"), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			pl := ScanProject(testkit.Setup(t, c.files))
			if len(pl.Parts) != 1 || strings.Join(pl.Parts[0].Needs, ",") != c.want {
				t.Errorf("want needs %q:\n%s", c.want, pl.RunMD())
			}
			if strings.Contains(c.name, "hosted") && len(pl.Parts[0].Remote) > 0 {
				t.Errorf("a hosted service isn't checked: %v", pl.Parts[0].Remote)
			}
		})
	}
}

// Every service has a name, a usual port and a way to be told apart from the others.
func TestEveryServiceIsNamed(t *testing.T) {
	ports := map[string]string{}
	for _, k := range serviceKinds {
		if ServicePort[k.name] == "" || ServiceNames[k.name] == "" {
			t.Errorf("%s: no port or name", k.name)
		}
		if o := ports[ServicePort[k.name]]; o != "" && !(sharedPort[k.name] && sharedPort[o]) {
			t.Errorf("%s and %s have the same port", k.name, o)
		}
		ports[ServicePort[k.name]] = k.name
	}
	for s := range ServicePort {
		if serviceOfPortOnly := serviceAtPort(atoiTest(ServicePort[s])); sharedPort[s] && serviceOfPortOnly != "" {
			t.Errorf("%s's port alone says %s", s, serviceOfPortOnly)
		}
	}
}

func atoiTest(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
