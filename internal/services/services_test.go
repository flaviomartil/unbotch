package services

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// What to start for the missing services: the project's compose file first, one entry per file
// naming all it covers, with its one-shot helpers, and a port variable for this run when the
// app expects another port. The rest: a new container, for the four databases unbotch knows.
func TestPlanStarts(t *testing.T) {
	root := testkit.Gumbo(t, map[string]string{
		"worker/package.json": `{"name":"worker","dependencies":{"pg":"8","ioredis":"5","kafkajs":"2"}}`,
	})
	missing := []plan.Need{
		{Service: "mongodb", Port: 27018, From: "server/.env:2 MONGODB_URI"},
		{Service: "s3", Port: 9000, From: "server/.env:3 S3_ENDPOINT"},
		{Service: "postgres", Port: 5433, From: "worker/w.js:1"},
		{Service: "redis", Port: 6379, From: "package"},
		{Service: "kafka", Port: 9092, From: "package"},
	}
	starts := planStarts(root, "Folder Gumbo", []string{"server", "worker"}, missing, func(string) string { return "" })
	if len(starts) != 4 {
		t.Fatalf("compose for mongodb and s3; containers for postgres, redis and kafka: %+v", starts)
	}
	c := starts[0]
	if c.kind != "compose" || strings.Join(c.names, ",") != "minio,createbucket,mongo" || !checks.Contains(c.env, "MONGO_PORT=27018") {
		t.Errorf("compose: %+v", c)
	}
	if q := c.question(); !strings.Contains(q, "MongoDB") || !strings.Contains(q, "MinIO") || !strings.Contains(q, "MONGO_PORT=27018") {
		t.Errorf("one question naming them all: %q", q)
	}
	pg := starts[1]
	if pg.kind != "container" || pg.container != "unbotch-folder-gumbo-postgres" || pg.port != 5433 || pg.target != 5432 ||
		pg.volume != "unbotch-folder-gumbo-postgres-data" || pg.image == "" {
		t.Errorf("postgres container: %+v", pg)
	}
	if r := starts[2]; r.kind != "container" || r.container != "unbotch-folder-gumbo-redis" {
		t.Errorf("redis container: %+v", r)
	}
	if k := starts[3]; k.kind != "container" || k.image != "apache/kafka:4.1.1" || !checks.Contains(k.settings, "KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://localhost:9092,INSIDE://localhost:19092") {
		t.Errorf("kafka container: %+v", k)
	}
	for _, s := range starts {
		for _, a := range s.runArgs() {
			if strings.Contains(a, "0.0.0.0") {
				t.Errorf("127.0.0.1 only: %q", s.runArgs())
			}
		}
	}
}

// A Windows service that's installed but stopped comes before a new container.
func TestPlanStartsWindowsService(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"api/package.json": `{"name":"api","dependencies":{"mongoose":"7"}}`})
	starts := planStarts(root, "shop", []string{"api"}, []plan.Need{{Service: "mongodb", Port: 27017, From: "package"}},
		func(svc string) string { return map[string]string{"mongodb": "MongoDB"}[svc] })
	if len(starts) != 1 || starts[0].kind != "winservice" || starts[0].winName != "MongoDB" {
		t.Fatalf("%+v", starts)
	}
	if h := starts[0].adminHint(); !strings.Contains(h, "Start-Service MongoDB") || !strings.Contains(h, "admin") {
		t.Errorf("show the admin command, don't elevate: %q", h)
	}
}

// Login details for a new container come from .env, by name: never in its command line.
func TestContainerLogin(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"api/.env": "DATABASE_URL=postgres://shop:s3cret-pw@localhost:5432/shopdb\n"})
	ns := plan.FindNeeds(root, "api", []string{"postgres"}, nil)
	starts := planStarts(root, "shop", []string{"api"}, ns, func(string) string { return "" })
	if len(starts) != 1 {
		t.Fatalf("%+v", starts)
	}
	s := starts[0]
	args := strings.Join(s.runArgs(), " ")
	if strings.Contains(args, "s3cret-pw") || strings.Contains(args, "shop:") {
		t.Errorf("no login details in the command line: %s", args)
	}
	env := strings.Join(s.secretEnv, "\n")
	for _, w := range []string{"POSTGRES_USER=shop", "POSTGRES_PASSWORD=s3cret-pw", "POSTGRES_DB=shopdb"} {
		if !strings.Contains(env, w) || !strings.Contains(args, "-e "+strings.SplitN(w, "=", 2)[0]) {
			t.Errorf("%s passed by name: %s / %q", w, args, s.secretEnv)
		}
	}
	if q := s.question(); strings.Contains(q, "s3cret") {
		t.Errorf("not in the question either: %q", q)
	}
}

// The services past the four databases: what each container is started with.
func TestMoreContainers(t *testing.T) {
	root := t.TempDir()
	start := func(svc string, port int) svcStart {
		st := planStarts(root, "Shop", []string{"."}, []plan.Need{{Service: svc, Port: port, From: "RUN.md"}}, func(string) string { return "" })
		if len(st) != 1 || st[0].kind != "container" {
			t.Fatalf("%s: %+v", svc, st)
		}
		return st[0]
	}
	mail := start("mail", 2525)
	if a := strings.Join(mail.runArgs(), " "); strings.Contains(a, " -v ") || !strings.Contains(a, "127.0.0.1:2525:1025") || mail.volume != "" {
		t.Errorf("Mailpit keeps no data, so no volume: %s", a)
	}
	if q := mail.question(); !strings.Contains(q, "it keeps no data") || strings.Contains(q, "volume") {
		t.Errorf("question: %q", q)
	}
	rabbit := start("rabbitmq", 5673)
	if a := strings.Join(rabbit.runArgs(), " "); !strings.Contains(a, "--hostname unbotch-shop-rabbitmq") || !strings.Contains(a, "-v unbotch-shop-rabbitmq-data:/var/lib/rabbitmq") {
		t.Errorf("RabbitMQ keeps its data under a fixed host name: %s", a)
	}
	kafka := start("kafka", 29092)
	if a := strings.Join(kafka.runArgs(), " "); !strings.Contains(a, "-e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://localhost:29092,") || !strings.Contains(a, "127.0.0.1:29092:9092") {
		t.Errorf("Kafka tells clients the app's own port: %s", a)
	}
	if kafka.inPort() != kafkaInside || readyCommand("kafka", kafka.inPort()) == nil || readyCommand("kafka", 9092) != nil {
		t.Errorf("only unbotch's own Kafka is asked inside, on its inside listener")
	}
	if nats := start("nats", 4222); strings.Join(nats.cmd, " ") != "-js -sd /data" {
		t.Errorf("NATS with JetStream, stored in its volume: %v", nats.cmd)
	}
}

// RabbitMQ's login comes from the app's amqp:// URL; guest:guest is the image's own.
func TestRabbitMQLogin(t *testing.T) {
	root := testkit.Setup(t, map[string]string{".env": "AMQP_URL=amqp://shop:pw@localhost:5672/orders\nOTHER=amqp://guest:guest@localhost:5672\n"})
	env, _ := containerLogin(root, plan.Need{Service: "rabbitmq", From: ".env:1 AMQP_URL"})
	if strings.Join(env, " ") != "RABBITMQ_DEFAULT_USER=shop RABBITMQ_DEFAULT_PASS=pw RABBITMQ_DEFAULT_VHOST=orders" {
		t.Errorf("login: %v", env)
	}
	if env, _ := containerLogin(root, plan.Need{Service: "rabbitmq", From: ".env:2 OTHER"}); env != nil {
		t.Errorf("guest is the image's own: %v", env)
	}
	if u := execUser("rabbitmq"); strings.Join(u, " ") != "-u rabbitmq" {
		t.Errorf("RabbitMQ's tools run as its own user: %v", u)
	}
}
