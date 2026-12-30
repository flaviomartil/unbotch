// Package services starts the databases a project needs, says when they are ready, and stops the ones it
// started: compose, containers of its own, and Windows services. It never replaces or deletes one.
package services

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// svcStart is one way to start missing services: the project's compose file, an installed
// Windows service, or a new container.
type svcStart struct {
	kind  string      // "compose", "winservice", "container", or "unreachable": not started, note says why
	needs []plan.Need // what it starts
	run   *svcRun     // the unbotch up run it belongs to: Ctrl+C ends its waits

	// compose
	file   string
	svcs   []plan.ComposeSvc    // the file's services
	wanted map[string]plan.Need // its services the app needs, by name
	names  []string             // what starts, in the file's order: wanted, what they depend on, their one-time helpers
	deps   map[string]bool      // in names only because something there depends on it
	env    []string             // variables for this run, like MONGO_PORT=27018

	// winservice
	winName string

	// unreachable
	note string

	// container
	container, volume, image, dataDir string
	port, target                      int
	secretEnv                         []string // NAME=value login details, passed to docker by name only
	cmd                               []string // the container's command, if not the image's
	settings                          []string // NAME=value settings that aren't secret, like Kafka's listeners
	hostname                          bool     // run it with the container's name as its host name
	ui                                int      // a web page it serves on this port, published when free
	uiName                            string
	also                              int      // a second port clients use, published when free
	ask                               string   // what the question adds, like a licence
	buckets                           []string // S3 buckets the app names, made once it is ready
}

// containerImage is how unbotch starts one kind of service in a new container: its image, the
// port it listens on inside, the folder its data lives in ("" for one that keeps none, so no
// volume), its command when not the image's own, settings that aren't secret, and a web page
// it serves (published only when that port is free on this machine).
type containerImage struct {
	image, dataDir string
	port           int
	cmd            []string
	env            func(hostPort int) []string
	hostname       bool // a fixed host name: RabbitMQ keeps its data under the node's name
	ui             int
	uiName         string // what the web page is, for people
	also           int    // a second port clients use, published when free
	slow           bool   // it can take minutes to start
	note           string // what to know before saying yes
}

// containerImages are the services unbotch may start in a new container.
var containerImages = map[string]containerImage{
	"mongodb":     {image: "mongo:7", dataDir: "/data/db", port: 27017},
	"postgres":    {image: "postgres:16", dataDir: "/var/lib/postgresql/data", port: 5432},
	"mysql":       {image: "mysql:8.4", dataDir: "/var/lib/mysql", port: 3306},
	"redis":       {image: "redis:7", dataDir: "/data", port: 6379},
	"mail":        {image: "axllent/mailpit:v1.27", port: 1025, ui: 8025, uiName: "Mailpit's inbox"},
	"memcached":   {image: "memcached:1", port: 11211},
	"nats":        {image: "nats:2", dataDir: "/data", port: 4222, cmd: []string{"-js", "-sd", "/data"}},
	"meilisearch": {image: "getmeili/meilisearch:v1.16", dataDir: "/meili_data", port: 7700},
	"rabbitmq":    {image: "rabbitmq:4-management", dataDir: "/var/lib/rabbitmq", port: 5672, hostname: true, ui: 15672, uiName: "RabbitMQ's management page (guest, or the app's login)"},
	"kafka":       {image: "apache/kafka:4.1.1", dataDir: "/var/lib/kafka/data", port: 9092, env: kafkaEnv},
	"clickhouse":  {image: "clickhouse/clickhouse-server:25.8", dataDir: "/var/lib/clickhouse", port: 8123},
	"qdrant":      {image: "qdrant/qdrant:v1.15.5", dataDir: "/qdrant/storage", port: 6333},
	// MinIO's images are gone from Docker Hub. This one speaks S3 too, and a folder is a bucket.
	"s3": {image: "versity/versitygw:v1.12.0", dataDir: "/data", port: 9000, cmd: []string{"--port", ":9000", "posix", "/data"}},
	"elasticsearch": {image: "elasticsearch:8.19.9", dataDir: "/usr/share/elasticsearch/data", port: 9200, env: func(int) []string {
		return []string{"discovery.type=single-node", "xpack.security.enabled=false", "ES_JAVA_OPTS=-Xms512m -Xmx512m"}
	}, slow: true},
	"sqlserver": {image: "mcr.microsoft.com/mssql/server:2022-CU21-ubuntu-22.04", dataDir: "/var/opt/mssql", port: 1433, env: fixed("ACCEPT_EULA=Y"), slow: true,
		note: "Starting it accepts Microsoft's licence for SQL Server, https://go.microsoft.com/fwlink/?LinkId=746388"},
	"cassandra": {image: "cassandra:5.0", dataDir: "/var/lib/cassandra", port: 9042, env: fixed("MAX_HEAP_SIZE=512M", "HEAP_NEWSIZE=128M"), slow: true},
	"neo4j":     {image: "neo4j:5-community", dataDir: "/data", port: 7687, ui: 7474, uiName: "Neo4j's browser", slow: true},
	"couchdb":   {image: "couchdb:3.5", dataDir: "/opt/couchdb/data", port: 5984},
	"mqtt":      {image: "eclipse-mosquitto:2", port: 1883, cmd: []string{"mosquitto", "-c", "/mosquitto-no-auth.conf"}},
	"typesense": {image: "typesense/typesense:29.0", dataDir: "/data", port: 8108, cmd: []string{"--data-dir", "/data"}},
	"influxdb":  {image: "influxdb:2.7", dataDir: "/var/lib/influxdb2", port: 8086, env: fixed("DOCKER_INFLUXDB_INIT_MODE=setup")},
	"etcd": {image: "gcr.io/etcd-development/etcd:v3.6.5", dataDir: "/etcd-data", port: 2379,
		cmd: []string{"etcd", "--data-dir", "/etcd-data", "--listen-client-urls", "http://0.0.0.0:2379", "--advertise-client-urls", "http://127.0.0.1:2379"}},
	"consul":     {image: "hashicorp/consul:1.21", port: 8500, cmd: []string{"agent", "-dev", "-client", "0.0.0.0"}},
	"vault":      {image: "hashicorp/vault:1.20", port: 8200, env: fixed("SKIP_SETCAP=1"), cmd: []string{"server", "-dev", "-dev-listen-address=0.0.0.0:8200"}},
	"localstack": {image: "localstack/localstack:4.9", port: 4566, slow: true},
	"temporal": {image: "temporalio/temporal:1.5.0", port: 7233, cmd: []string{"server", "start-dev", "--ip", "0.0.0.0"},
		ui: 8233, uiName: "Temporal's web page"},
	"arangodb":  {image: "arangodb:3.12", dataDir: "/var/lib/arangodb3", port: 8529},
	"zookeeper": {image: "zookeeper:3.9", dataDir: "/data", port: 2181},
	"weaviate": {image: "semitechnologies/weaviate:1.33.4", dataDir: "/var/lib/weaviate", port: 8080, also: 50051,
		env: fixed("AUTHENTICATION_ANONYMOUS_ACCESS_ENABLED=true", "PERSISTENCE_DATA_PATH=/var/lib/weaviate", "CLUSTER_HOSTNAME=node1")},
	"chroma":    {image: "chromadb/chroma:1.3.0", dataDir: "/data", port: 8000},
	"dynamodb":  {image: "amazon/dynamodb-local:3.1.0", port: 8000, cmd: []string{"-jar", "DynamoDBLocal.jar", "-inMemory", "-sharedDb"}},
	"surrealdb": {image: "surrealdb/surrealdb:v2.3", port: 8000, cmd: []string{"start"}},
	"gotenberg": {image: "gotenberg/gotenberg:8", port: 3000},
}

// fixed are settings that don't depend on the port.
func fixed(env ...string) func(int) []string { return func(int) []string { return env } }

// kafkaInside is a second listener for tools inside the container: the first one tells clients
// to come back on the host's port, which inside the container nothing listens on.
const kafkaInside = 19092

// kafkaEnv runs one KRaft node (broker and controller, no ZooKeeper) that tells clients to
// connect to localhost on the port the app uses.
func kafkaEnv(hostPort int) []string {
	return []string{
		"KAFKA_NODE_ID=1",
		"KAFKA_PROCESS_ROLES=broker,controller",
		"KAFKA_LISTENERS=PLAINTEXT://:9092,INSIDE://:" + strconv.Itoa(kafkaInside) + ",CONTROLLER://:9093",
		fmt.Sprintf("KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://localhost:%d,INSIDE://localhost:%d", hostPort, kafkaInside),
		"KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT,INSIDE:PLAINTEXT",
		"KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER",
		"KAFKA_INTER_BROKER_LISTENER_NAME=INSIDE",
		"KAFKA_CONTROLLER_QUORUM_VOTERS=1@localhost:9093",
		"KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1",
		"KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1",
		"KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1",
		"KAFKA_LOG_DIRS=/var/lib/kafka/data",
	}
}

// slug makes a name fit for a container: lower case, letters, digits and dashes.
func slug(s string) string {
	s = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(s), "-")
	if s = strings.Trim(s, "-"); s == "" {
		return "project"
	}
	return s
}

// planStarts works out how to start each missing local service: the project's compose files
// (from each part's folder up to root), then an installed Windows service (winService names
// one, or ""), then a new container for a service in containerImages. What none of these
// covers is left out: unbotch only says how to start it.
func planStarts(root, project string, dirs []string, missing []plan.Need, winService func(svc string) string) []svcStart {
	var out []svcStart
	covered := map[string]bool{}
	var files []string
	for _, d := range dirs {
		for _, f := range plan.ComposeFiles(root, d) {
			if !checks.Contains(files, f) {
				files = append(files, f)
			}
		}
	}
	for _, f := range files {
		s := svcStart{kind: "compose", file: f, svcs: plan.ReadCompose(f), wanted: map[string]plan.Need{}}
		for _, n := range missing {
			if covered[n.Service] {
				continue
			}
			if c, ok := composeFor(s.svcs, n); ok {
				covered[n.Service] = true
				if note := UnreachableNote(root, f, c, n); note != "" {
					out = append(out, svcStart{kind: "unreachable", needs: []plan.Need{n}, file: f, note: note})
					continue
				}
				s.wanted[c.Name] = n
				s.needs = append(s.needs, n)
			}
		}
		if len(s.wanted) == 0 {
			continue
		}
		s.fill()
		out = append(out, s)
	}
	for _, n := range missing {
		if covered[n.Service] {
			continue
		}
		if w := winService(n.Service); w != "" {
			covered[n.Service] = true
			out = append(out, svcStart{kind: "winservice", needs: []plan.Need{n}, winName: w})
			continue
		}
		img, ok := containerImages[n.Service]
		if !ok {
			continue
		}
		img = imageFor(n.Service, img, root, dirs)
		covered[n.Service] = true
		name := "unbotch-" + slug(project) + "-" + n.Service
		s := svcStart{kind: "container", needs: []plan.Need{n}, container: name, image: img.image,
			dataDir: img.dataDir, port: n.Port, target: img.port}
		if img.dataDir != "" {
			s.volume = name + "-data"
		}
		s.secretEnv, s.cmd = containerLogin(root, n)
		if n.Service == "sqlserver" && len(s.secretEnv) == 0 {
			covered[n.Service] = false
			continue // its image takes only sa, with a strong password, and the app logs in as someone else
		}
		if n.Service == "s3" {
			s.buckets = s3Buckets(root, n)
		}
		if n.Service == "clickhouse" && n.Port == clickhouseNative {
			s.target = clickhouseNative
		}
		if s.cmd == nil {
			s.cmd = img.cmd
		}
		if img.env != nil {
			s.settings = img.env(n.Port)
		}
		s.hostname, s.ui, s.uiName, s.also, s.ask = img.hostname, img.ui, img.uiName, img.also, img.note
		out = append(out, s)
	}
	return out
}

// UnreachableNote says why the app couldn't reach c if it were started: it publishes no port,
// or a port written in the file that isn't the one the app expects. A port set by a variable
// isn't a problem: unbotch sets the variable to the app's port. "" when the app can reach it.
func UnreachableNote(root, f string, c plan.ComposeSvc, n plan.Need) string {
	cf := filepath.ToSlash(plan.RelTo(root, f))
	p, ok := c.PortFor(n.Service)
	if !ok || p.Published == 0 {
		target, _ := strconv.Atoi(plan.ServicePort[n.Service])
		if ok && p.Target > 0 {
			target = p.Target
		}
		return fmt.Sprintf("%s publishes no port in %s: the app %s, and couldn't reach it from outside Docker, so unbotch won't start it. "+
			"To use it, publish it in %s (under %s, ports: - \"%d:%d\").", c.Name, cf, n.Expects(), cf, c.Name, n.Port, target)
	}
	if p.Var != "" || p.Published == n.Port {
		return ""
	}
	wants := fmt.Sprintf("expects %d", n.Port)
	if n.Usual {
		wants = n.Expects()
	} else if n.From != "" && n.From != "package" {
		wants += " (" + n.From + ")"
	}
	msg := fmt.Sprintf("%s publishes port %d, but the app %s. Started like that, the app couldn't reach it, so unbotch won't start it.",
		c.Name, p.Published, wants)
	if n.Usual {
		msg += fmt.Sprintf(" To use it as it is, give the app port %d in its settings.", p.Published)
	} else if line := plan.EnvLinePort(root, n.From, n.Port, p.Published); line != "" {
		msg += fmt.Sprintf(" To use it as it is, change that line to: %s.", line)
	} else {
		msg += fmt.Sprintf(" To use it as it is, use port %d in the app.", p.Published)
	}
	return msg + fmt.Sprintf(" Or publish it on %d in %s:%d: \"%d:%d\".", n.Port, cf, p.Line, n.Port, p.Target)
}

func allIn(names []string, set map[string]bool) bool {
	for _, n := range names {
		if !set[n] {
			return false
		}
	}
	return true
}

// composeFor finds the compose service that meets n: one of its kind that publishes n's port,
// else one that publishes a port, else any.
func composeFor(svcs []plan.ComposeSvc, n plan.Need) (plan.ComposeSvc, bool) {
	best, score := plan.ComposeSvc{}, -1
	for _, c := range svcs {
		if c.Service != n.Service {
			continue
		}
		sc := 0
		if len(c.Ports) > 0 {
			sc = 1
		}
		if p, ok := c.PortFor(n.Service); ok && p.Published == n.Port {
			sc = 2
		}
		if sc > score {
			best, score = c, sc
		}
	}
	return best, score >= 0
}

func (s svcStart) svc(name string) (plan.ComposeSvc, bool) {
	for _, c := range s.svcs {
		if c.Name == name {
			return c, true
		}
	}
	return plan.ComposeSvc{}, false
}

// fill works out everything that starts with the wanted services, as Compose would start it:
// what they depend on, all the way down, and their one-time helpers, like a job that makes a
// bucket. And the variables that put a new container on the port the app expects.
func (s *svcStart) fill() {
	chosen := map[string]bool{}
	s.deps, s.env, s.names = map[string]bool{}, nil, nil
	var add func(name string, dep bool)
	add = func(name string, dep bool) {
		if chosen[name] {
			return
		}
		chosen[name], s.deps[name] = true, dep
		c, _ := s.svc(name)
		for _, d := range c.DependsOn {
			add(d, true)
		}
	}
	wanted := map[string]bool{}
	for _, c := range s.svcs {
		n, ok := s.wanted[c.Name]
		if !ok {
			continue
		}
		wanted[c.Name] = true
		add(c.Name, false)
		if p, ok := c.PortFor(n.Service); ok && p.Published != n.Port && p.Var != "" && p.VarFrom != "shell" {
			s.env = append(s.env, fmt.Sprintf("%s=%d", p.Var, n.Port))
		}
	}
	for _, c := range s.svcs {
		if !chosen[c.Name] && len(c.Ports) == 0 && len(c.DependsOn) > 0 && allIn(c.DependsOn, wanted) {
			chosen[c.Name] = true
		}
	}
	for _, c := range s.svcs {
		if chosen[c.Name] {
			s.names = append(s.names, c.Name)
		}
	}
}

// containerLogin reads the login details the app uses from the .env line the need came from,
// and gives them as the image's own settings, so the new database accepts them. Without any,
// the database is set up to need none: it listens on 127.0.0.1 only.
func containerLogin(root string, n plan.Need) (env []string, cmd []string) {
	var u *url.URL
	if file, key, ok := envSource(n.From); ok {
		for _, e := range plan.EnvEntries(filepath.Join(root, file)) {
			if e.Key == key {
				u, _ = url.Parse(e.Value)
			}
		}
	}
	user, pass, db := "", "", ""
	if file, name, ok := strings.Cut(n.From, " ConnectionStrings:"); ok { // an ASP.NET project
		s := plan.ConnectionString(filepath.Join(root, file), name)
		user = plan.ConnectionPart(s, "Username", "User Id", "User", "Uid")
		pass = plan.ConnectionPart(s, "Password", "Pwd")
		db = plan.ConnectionPart(s, "Database", "Initial Catalog")
	}
	if u != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
		db = strings.TrimPrefix(u.Path, "/")
	}
	add := func(k, v string) {
		if v != "" {
			env = append(env, k+"="+v)
		}
	}
	beside := func(name string) string { return besideNeed(root, n, regexp.MustCompile("(?i)"+name+"$")) }
	switch n.Service {
	case "mongodb":
		if user != "" && pass != "" {
			add("MONGO_INITDB_ROOT_USERNAME", user)
			add("MONGO_INITDB_ROOT_PASSWORD", pass)
		}
		add("MONGO_INITDB_DATABASE", db)
	case "postgres":
		add("POSTGRES_USER", user)
		add("POSTGRES_DB", db)
		if pass != "" {
			add("POSTGRES_PASSWORD", pass)
		} else {
			add("POSTGRES_HOST_AUTH_METHOD", "trust")
		}
	case "mysql":
		add("MYSQL_DATABASE", db)
		switch {
		case user == "root" && pass != "":
			add("MYSQL_ROOT_PASSWORD", pass)
		case user != "" && pass != "":
			add("MYSQL_USER", user)
			add("MYSQL_PASSWORD", pass)
			add("MYSQL_RANDOM_ROOT_PASSWORD", "yes")
		default:
			add("MYSQL_ALLOW_EMPTY_PASSWORD", "yes")
		}
	case "redis":
		if pass != "" {
			add("REDIS_PASSWORD", pass)
			cmd = []string{"sh", "-c", `exec redis-server --requirepass "$REDIS_PASSWORD"`}
		}
	case "s3":
		id, key := "minioadmin", "minioadmin" // MinIO's own defaults, which much code falls back to
		if a, b := besideNeed(root, n, s3KeyID), besideNeed(root, n, s3Secret); a != "" && b != "" {
			id, key = a, b
		}
		add("ROOT_ACCESS_KEY", id)
		add("ROOT_SECRET_KEY", key)
	case "clickhouse":
		if u == nil || u.Scheme != "clickhouse" { // an http address: the login has settings of its own
			user = besideNeed(root, n, regexp.MustCompile(`(?i)CLICKHOUSE_?USER(?:NAME)?$`))
			pass = besideNeed(root, n, regexp.MustCompile(`(?i)CLICKHOUSE_?PASS(?:WORD)?$`))
			db = besideNeed(root, n, regexp.MustCompile(`(?i)CLICKHOUSE_?(?:DB|DATABASE)(?:_?NAME)?$`))
		}
		add("CLICKHOUSE_USER", user)
		add("CLICKHOUSE_PASSWORD", pass)
		add("CLICKHOUSE_DB", db)
		if pass == "" {
			add("CLICKHOUSE_SKIP_USER_SETUP", "1") // else the image lets a user without a password in only from inside
		}
	case "sqlserver":
		if strings.EqualFold(user, "sa") && strongPassword(pass) {
			add("MSSQL_SA_PASSWORD", pass)
		}
	case "neo4j": // its first user is always neo4j, and it refuses the default password
		if pass == "" {
			user, pass = beside("NEO4J_USER(?:NAME)?"), beside("NEO4J_PASS(?:WORD)?")
		}
		if (user == "" || user == "neo4j") && len(pass) >= 8 && pass != "password" {
			add("NEO4J_AUTH", "neo4j/"+pass)
		} else {
			add("NEO4J_AUTH", "none")
		}
	case "couchdb": // it doesn't start without an admin
		if pass == "" {
			user, pass = beside("COUCH(?:DB)?_USER(?:NAME)?"), beside("COUCH(?:DB)?_PASS(?:WORD)?")
		}
		add("COUCHDB_USER", orElse(user, "admin"))
		add("COUCHDB_PASSWORD", orElse(pass, "password"))
	case "typesense":
		add("TYPESENSE_API_KEY", orElse(beside("TYPESENSE_(?:ADMIN_)?(?:API_)?KEY"), "xyz")) // xyz is its docs' own
	case "influxdb":
		add("DOCKER_INFLUXDB_INIT_USERNAME", orElse(beside("INFLUX(?:DB)?_USER(?:NAME)?"), "admin"))
		add("DOCKER_INFLUXDB_INIT_PASSWORD", longEnough(beside("INFLUX(?:DB)?_PASS(?:WORD)?")))
		add("DOCKER_INFLUXDB_INIT_ORG", orElse(beside("INFLUX(?:DB)?_ORG(?:ANIZATION)?"), "local"))
		add("DOCKER_INFLUXDB_INIT_BUCKET", orElse(beside("INFLUX(?:DB)?_BUCKET"), "local"))
		add("DOCKER_INFLUXDB_INIT_ADMIN_TOKEN", beside(`INFLUX(?:DB)?_(?:ADMIN_|API_)?TOKEN`))
	case "vault":
		add("VAULT_DEV_ROOT_TOKEN_ID", orElse(beside("VAULT_(?:DEV_ROOT_)?TOKEN(?:_ID)?"), "root"))
	case "arangodb":
		if pass == "" {
			pass = beside("ARANGO(?:DB)?_(?:ROOT_)?PASS(?:WORD)?")
		}
		if pass != "" {
			add("ARANGO_ROOT_PASSWORD", pass)
		} else {
			add("ARANGO_NO_AUTH", "1")
		}
	case "surrealdb":
		add("SURREAL_USER", orElse(beside("SURREAL(?:DB)?_USER(?:NAME)?"), "root"))
		add("SURREAL_PASS", orElse(beside("SURREAL(?:DB)?_PASS(?:WORD)?"), "root"))
	case "rabbitmq": // without these, the image's own guest login, which the app most likely uses
		if user != "" && pass != "" && !(user == "guest" && pass == "guest") {
			add("RABBITMQ_DEFAULT_USER", user)
			add("RABBITMQ_DEFAULT_PASS", pass)
		}
		if db != "" && db != "%2F" {
			add("RABBITMQ_DEFAULT_VHOST", db)
		}
	}
	return env, cmd
}

func orElse(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

// longEnough is s, or a password InfluxDB accepts: it wants 8 characters or more.
func longEnough(s string) string {
	if len(s) < 8 {
		return "local-only"
	}
	return s
}

// strongPassword is SQL Server's own rule: 8 characters or more, of three kinds.
func strongPassword(s string) bool {
	kinds := 0
	for _, re := range []string{`[a-z]`, `[A-Z]`, `[0-9]`, `[^A-Za-z0-9]`} {
		if regexp.MustCompile(re).MatchString(s) {
			kinds++
		}
	}
	return len(s) >= 8 && kinds >= 3
}

// clickhouseNative is ClickHouse's other port, for clients that speak its own protocol.
const clickhouseNative = 9000

var (
	s3KeyID    = regexp.MustCompile(`(?i)(?:S3|AWS|MINIO)\w*ACCESS_?KEY(?:_?ID)?$|MINIO_ROOT_USER$`)
	s3Secret   = regexp.MustCompile(`(?i)(?:S3|AWS|MINIO)\w*SECRET(?:_?ACCESS)?(?:_?KEY)?$|MINIO_ROOT_PASSWORD$`)
	s3Bucket   = regexp.MustCompile(`(?i)BUCKET(?:_?NAME)?$`)
	bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
)

// besideNeed is the first setting whose name matches, in the .env file the need came from.
func besideNeed(root string, n plan.Need, name *regexp.Regexp) string {
	file, _, ok := envSource(n.From)
	if !ok {
		return ""
	}
	for _, e := range plan.EnvEntries(filepath.Join(root, file)) {
		if e.Value != "" && name.MatchString(e.Key) && !(name == s3KeyID && strings.Contains(strings.ToUpper(e.Key), "SECRET")) {
			return e.Value
		}
	}
	return ""
}

// s3Buckets are the buckets the app's settings name.
func s3Buckets(root string, n plan.Need) []string {
	var out []string
	if file, _, ok := envSource(n.From); ok {
		for _, e := range plan.EnvEntries(filepath.Join(root, file)) {
			if s3Bucket.MatchString(e.Key) && bucketName.MatchString(e.Value) && !checks.Contains(out, e.Value) {
				out = append(out, e.Value)
			}
		}
	}
	return out
}

// envSource splits a need's From, "api/.env:1 DATABASE_URL", into file and key.
func envSource(from string) (file, key string, ok bool) {
	m := regexp.MustCompile(`^(\S*\.env[\w.]*):\d+ (\w+)$`).FindStringSubmatch(from)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// labels names the services a start covers, for people: "MongoDB and MinIO/S3 storage".
func (s svcStart) labels() string {
	var l []string
	for _, n := range s.needs {
		l = append(l, plan.ServiceLabel(n.Service))
	}
	switch len(l) {
	case 0:
		return ""
	case 1:
		return l[0]
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}

// question is what the user is asked before this start. It never holds login details.
func (s svcStart) question() string {
	switch s.kind {
	case "compose":
		q := fmt.Sprintf("Start %s with the project's compose file (%s: %s)", s.labels(), filepath.Base(s.file), strings.Join(s.names, ", "))
		for _, d := range s.names {
			if s.deps[d] {
				q += fmt.Sprintf("; %s starts because %s depends on it", d, strings.Join(s.dependents(d), " and "))
			}
		}
		if len(s.env) > 0 {
			q += fmt.Sprintf(", with %s for this run, so it's on the port the app expects", strings.Join(s.env, " "))
		}
		return q + "?"
	case "container":
		if s.ask != "" {
			return fmt.Sprintf("Start %s in a new Docker container, %s, on 127.0.0.1:%d, with its data kept in the volume %s? %s.",
				s.labels(), s.container, s.port, s.volume, s.ask)
		}
		if s.volume == "" {
			return fmt.Sprintf("Start %s in a new Docker container, %s, on 127.0.0.1:%d (it keeps no data)?", s.labels(), s.container, s.port)
		}
		return fmt.Sprintf("Start %s in a new Docker container, %s, on 127.0.0.1:%d, with its data kept in the volume %s?",
			s.labels(), s.container, s.port, s.volume)
	}
	return ""
}

// dependents names what in this start depends on d, directly.
func (s svcStart) dependents(d string) []string {
	var out []string
	for _, n := range s.names {
		if c, _ := s.svc(n); checks.Contains(c.DependsOn, d) {
			out = append(out, n)
		}
	}
	return out
}

// adminHint is how to start an installed Windows service. unbotch doesn't elevate itself.
func (s svcStart) adminHint() string {
	return fmt.Sprintf("%s is installed as the Windows service %q, but it isn't running. Start it from a PowerShell opened as administrator: Start-Service %s",
		s.labels(), s.winName, s.winName)
}

// runArgs is the docker command that makes the new container. Login details go by name only
// ("-e POSTGRES_PASSWORD"): docker reads their values from its own environment.
func (s svcStart) runArgs() []string {
	a := []string{"run", "-d", "--name", s.container, "-p", fmt.Sprintf("127.0.0.1:%d:%d", s.port, s.target)}
	if s.ui > 0 && checks.BindErr(s.ui) == nil {
		a = append(a, "-p", fmt.Sprintf("127.0.0.1:%d:%d", s.ui, s.ui))
	}
	if s.also > 0 && checks.BindErr(s.also) == nil {
		a = append(a, "-p", fmt.Sprintf("127.0.0.1:%d:%d", s.also, s.also))
	}
	if s.volume != "" {
		a = append(a, "-v", s.volume+":"+s.dataDir)
	}
	a = append(a, "--label", "made-by=unbotch")
	if s.hostname {
		a = append(a, "--hostname", s.container)
	}
	for _, e := range s.settings {
		a = append(a, "-e", e)
	}
	for _, e := range s.secretEnv {
		a = append(a, "-e", strings.SplitN(e, "=", 2)[0])
	}
	a = append(a, s.image)
	return append(a, s.cmd...)
}

// composeArgs is the docker command that starts the compose services.
// --no-recreate: a container that exists is started as it is, never replaced, even when the
// file or the variables changed since it was made; replacing it deletes what's inside it.
func (s svcStart) composeArgs() []string {
	return append([]string{"compose", "-f", s.file, "up", "-d", "--no-recreate"}, s.names...)
}

// winServices finds installed Windows services for a service kind, by their usual names.
var winServicePatterns = map[string]*regexp.Regexp{
	"mongodb":  regexp.MustCompile(`(?i)^MongoDB$`),
	"postgres": regexp.MustCompile(`(?i)^postgresql`),
	"mysql":    regexp.MustCompile(`(?i)^MySQL\d*$`),
	"redis":    regexp.MustCompile(`(?i)^(Redis|Memurai)$`),
}

// stoppedWinService names an installed Windows service for svc that isn't running, or "".
func stoppedWinService(svc string) string {
	re := winServicePatterns[svc]
	if runtime.GOOS != "windows" || re == nil {
		return ""
	}
	out, _ := checks.Quiet(10*time.Second, nil, "sc", "query", "state=", "inactive")
	for _, l := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(l), "SERVICE_NAME: "); ok && re.MatchString(strings.TrimSpace(name)) {
			return strings.TrimSpace(name)
		}
	}
	return ""
}
