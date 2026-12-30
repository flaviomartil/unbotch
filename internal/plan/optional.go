package plan

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// A package on its own says a program can talk to a service, not that it must: monitoring tools
// ship every database's driver, and many apps use Redis or Kafka only when a setting names one.
// Those are listed as optional, with why, and unbotch up doesn't start them.

// needPkg adds a service only a package points at.
func (p *Part) needPkg(service, why string) {
	if service == "" {
		return
	}
	had := checks.Contains(p.Needs, service)
	p.needFrom(service, why)
	if !had {
		if p.pkgOnly == nil {
			p.pkgOnly = map[string]string{}
		}
		p.pkgOnly[service] = why
	}
}

// databases are the services an app keeps its data in: it uses one of them.
var databases = map[string]bool{"postgres": true, "mysql": true, "sqlserver": true, "mongodb": true,
	"cassandra": true, "neo4j": true, "couchdb": true, "arangodb": true, "surrealdb": true}

// sqliteDriver is a package or module that opens SQLite files.
var sqliteDriver = regexp.MustCompile(`"(?:better-sqlite3|sqlite3|@libsql/client|@louislam/sqlite3)"\s*:|modernc\.org/sqlite|mattn/go-sqlite3|glebarez/(?:go-)?sqlite|gorm\.io/driver/sqlite|(?m)^\s*rusqlite\b`)

// sideServices are ones an app often has a client for as an extra: notifications over MQTT, a
// search box, metrics. A package alone doesn't make them needed; an address does.
var sideServices = map[string]bool{"mqtt": true, "typesense": true, "influxdb": true, "etcd": true, "zookeeper": true, "weaviate": true}

// envWords are the words a service's settings have in their names.
var envWords = map[string]string{"redis": "REDIS", "kafka": "KAFKA", "mongodb": "MONGO", "postgres": "POSTGRES|PG_|DATABASE", "mysql": "MYSQL",
	"rabbitmq": "RABBIT|AMQP", "elasticsearch": "ELASTIC", "nats": "NATS", "memcached": "MEMCACHE", "meilisearch": "MEILI",
	"clickhouse": "CLICKHOUSE", "qdrant": "QDRANT",
	"cassandra": "CASSANDRA", "neo4j": "NEO4J", "couchdb": "COUCH", "mqtt": "MQTT", "typesense": "TYPESENSE", "influxdb": "INFLUX",
	"etcd": "ETCD", "consul": "CONSUL", "vault": "VAULT", "temporal": "TEMPORAL", "arangodb": "ARANGO", "zookeeper": "ZOOKEEPER|ZK_",
	"weaviate": "WEAVIATE", "surrealdb": "SURREAL", "sqlserver": "MSSQL|SQLSERVER"}

// onlyWhenSet finds code that turns a service on only when its setting is there, like
// const enabled = !!process.env.REDIS_URL, and gives the place and the setting.
func onlyWhenSet(root, dir, service string) (string, string) {
	w := envWords[service]
	if w == "" {
		return "", ""
	}
	name := `(\w*(?:` + w + `)\w*)`
	re := regexp.MustCompile(`(?:!!\s*|\bBoolean\(\s*|\bif\s*\(\s*)(?:process\.env\.)` + name + `\b` +
		`|process\.env\.` + name + `\s*(?:\?[^?.]|&&)` +
		`|\bif\s+os\.(?:environ\.get|getenv)\(\s*["']` + name + `["']\s*\)\s*:` +
		`|\bif\s+(?:\w+\.)*config(?:\[|\.get\()["']` + name + `["'][\])]\s*(?::|else\b)` + // x if app.config['REDIS_URL'] else None
		`|os\.Getenv\("` + name + `"\)\s*!=\s*""`)
	f, l, m := GrepIn(root, dir, 5, sourceExts, re)
	if f == "" {
		return "", ""
	}
	for _, s := range m[1:] {
		if s != "" {
			return fmt.Sprintf("%s:%d", f, l), s
		}
	}
	return "", ""
}

// settleOptional moves the needs only a package points at to Optional, when the project shows it
// runs without them. located are the services an address says where to find.
func settleOptional(root string, p *Part, located map[string]bool) {
	weak := map[string]bool{}
	dbs, sureDB := 0, ""
	for _, n := range p.Needs {
		weak[n] = p.pkgOnly[n] != "" && !located[n]
		if databases[n] {
			dbs++
			if !weak[n] {
				sureDB = n
			}
		}
	}
	for s := range located {
		if databases[s] && !checks.Contains(p.Needs, s) {
			sureDB = s
		}
	}
	files := ""
	for _, f := range []string{"package.json", "go.mod", "Cargo.toml"} {
		files += readIn(root, p.Folder, f) + "\n"
	}
	files = regexp.MustCompile(`(?m)^.*// indirect.*$`).ReplaceAllString(files, "")
	sqlite := sqliteDriver.MatchString(files)
	weakAll := len(p.Needs) + len(p.Optional)
	for _, n := range p.Needs {
		if !weak[n] {
			weakAll = 0
		}
	}
	many := weakAll >= 4 && len(located) == 0 // a monitoring or admin tool: it talks to whatever you point it at
	var keep, why []string
	for _, n := range p.Needs {
		reason := ""
		if weak[n] {
			switch {
			case databases[n] && sureDB != "":
				reason = "its settings use " + ServiceLabel(sureDB)
			case databases[n] && n != "mongodb" && sqlite, databases[n] && dbs > 1 && sqlite:
				reason = "it has SQLite too, which needs no server"
			case databases[n] && dbs > 1:
				reason = fmt.Sprintf("it has drivers for %d databases, and nothing says which one it uses", dbs)
			case many:
				reason = fmt.Sprintf("it has clients for %d services, and no setting names one", weakAll)
			case sideServices[n]:
				reason = "nothing in its settings or code names one"
			default:
				if at, key := onlyWhenSet(root, p.Folder, n); at != "" {
					reason = "used only when " + key + " is set, " + at
				}
			}
		}
		if reason == "" {
			keep = append(keep, n)
			continue
		}
		p.Optional = append(p.Optional, n)
		why = append(why, p.pkgOnly[n]+" ("+reason+")")
	}
	if len(p.Optional) == 0 {
		return
	}
	sort.Strings(p.Optional)
	p.Needs = keep
	p.guess("optional", strings.Join(why, "; "))
	var left []string
	for _, w := range strings.Split(p.Why["needs"], "; ") {
		dropped := false
		for _, o := range p.Optional {
			dropped = dropped || w == p.pkgOnly[o]
		}
		if !dropped && w != "" {
			left = append(left, w)
		}
	}
	p.Why["needs"] = strings.Join(left, "; ")
}
