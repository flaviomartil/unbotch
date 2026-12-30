package services

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// The services past the four databases, each in a real container: started, ready, stopped
// (not removed), and started again from what it kept. CI only, like realservices_linux_test.go.
func TestRealMoreServices(t *testing.T) {
	realDocker(t)
	for _, svc := range []string{"mail", "memcached", "nats", "meilisearch", "rabbitmq", "kafka", "elasticsearch", "s3", "clickhouse", "qdrant"} {
		t.Run(svc, func(t *testing.T) { startsTwice(t, svc) })
	}
}

// The services added after 0.9, the same way. A CI job of its own: their images are big, so each
// goes when its test ends.
func TestRealWiderServices(t *testing.T) {
	realDocker(t)
	for _, svc := range []string{"cassandra", "neo4j", "couchdb", "mqtt", "typesense", "influxdb", "etcd", "consul", "vault", "localstack", "temporal",
		"arangodb", "zookeeper", "weaviate", "chroma", "dynamodb", "surrealdb", "gotenberg"} {
		t.Run(svc, func(t *testing.T) {
			dropImage(t, containerImages[svc].image)
			startsTwice(t, svc)
		})
	}
}

// dropImage removes an image after the test on GitHub's runners, whose disks are small.
func dropImage(t *testing.T, image string) {
	if os.Getenv("GITHUB_ACTIONS") != "" {
		t.Cleanup(func() { exec.Command("docker", "rmi", "-f", image).Run() })
	}
}

func startsTwice(t *testing.T, svc string) {
	t.Helper()
	port := testkit.FreePort(t)
	root := filepath.Join(t.TempDir(), "more "+svc)
	os.MkdirAll(filepath.Join(root, "api"), 0o755)
	os.WriteFile(filepath.Join(root, "api", "package.json"), []byte(`{"name":"api"}`), 0o644)
	parts := []*plan.UpPart{{Part: &plan.Part{Name: "api", Folder: "api", Run: "node a.js", Needs: []string{svc + ":" + strconv.Itoa(port)}},
		Kind: "node", Dir: filepath.Join(root, "api"), Root: root}}
	container := "unbotch-" + slug(filepath.Base(root)) + "-" + svc
	t.Cleanup(func() {
		exec.Command("docker", "rm", "-f", container).Run()
		exec.Command("docker", "volume", "rm", container+"-data").Run()
	})
	upkit.Typed(t, upkit.Key("y\n"))
	start := time.Now()
	var started []startedSvc
	out := testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
	if !strings.Contains(out, container+" is ready") || !checks.Listening("127.0.0.1:"+strconv.Itoa(port)) {
		t.Fatalf("first start (%s):\n%s", time.Since(start), out)
	}
	t.Logf("%s ready after %s:\n%s", svc, time.Since(start).Round(time.Second), out)
	StopServices(started)
	if st := inspectState(container); !strings.HasPrefix(st, "exited") {
		t.Errorf("stopped, not removed: %q", st)
	}
	kept := containerImages[svc].dataDir != ""
	if err := exec.Command("docker", "volume", "inspect", container+"-data").Run(); (err == nil) != kept {
		t.Errorf("a volume only for a service that keeps data (%v): %v", kept, err)
	}
	upkit.Typed(t, upkit.Key("y\n"))
	out = testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
	if !strings.Contains(out, "docker start "+container) || !strings.Contains(out, "is ready") {
		t.Errorf("started again:\n%s", out)
	}
	StopServices(started)
}

// RabbitMQ with the app's own login and vhost: the login is checked, the user made in it is
// still there after a stop and a start (it keeps its data under a fixed host name), and a
// changed password is explained.
func TestRealRabbitMQLogin(t *testing.T) {
	realDocker(t)
	db := realDB{"rabbitmq", "amqp://shop:first-pw@127.0.0.1:PORT/shopvh",
		`rabbitmqctl -q add_user keepme other`, `rabbitmqctl -q list_users`}
	parts, port, container := realProject(t, db, "real rabbit")
	root := parts[0].Root
	upkit.Typed(t, upkit.Key("y\n"))
	var started []startedSvc
	out := testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
	if !strings.Contains(out, container+" is ready") || !checks.Listening("127.0.0.1:"+strconv.Itoa(port)) || strings.Contains(out, "first-pw") {
		t.Fatalf("first start:\n%s", out)
	}
	inContainer(t, container, db.write)
	StopServices(started)
	upkit.Typed(t, upkit.Key("y\n"))
	out = testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
	if v := inContainer(t, container, db.read); !strings.Contains(v, "keepme") || !strings.Contains(out, "is ready") {
		t.Errorf("data kept (%q):\n%s", v, out)
	}
	StopServices(started)
	env := filepath.Join(root, "api", ".env")
	b, _ := os.ReadFile(env)
	os.WriteFile(env, []byte(strings.Replace(string(b), "first-pw", "other-pw", 1)), 0o644)
	upkit.Typed(t, upkit.Key("y\n"))
	out = testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
	if !strings.Contains(out, "refuses the login details") {
		t.Errorf("wrong password:\n%s", out)
	}
	StopServices(started)
}

// S3 storage with the app's own keys: its bucket is there, and what's put in it is kept.
func TestRealS3(t *testing.T) {
	realDocker(t)
	port := testkit.FreePort(t)
	root := filepath.Join(t.TempDir(), "real s3")
	os.MkdirAll(filepath.Join(root, "api"), 0o755)
	at := "http://127.0.0.1:" + strconv.Itoa(port)
	os.WriteFile(filepath.Join(root, "api", "package.json"), []byte(`{"name":"api"}`), 0o644)
	os.WriteFile(filepath.Join(root, "api", ".env"), []byte("S3_ENDPOINT="+at+"\nS3_ACCESS_KEY=shopkey\nS3_SECRET_KEY=shop-secret-1\nS3_BUCKET=shop-uploads\n"), 0o644)
	parts := []*plan.UpPart{{Part: &plan.Part{Name: "api", Folder: "api", Run: "node a.js"}, Kind: "node", Dir: filepath.Join(root, "api"), Root: root}}
	container := "unbotch-real-s3-s3"
	t.Cleanup(func() {
		exec.Command("docker", "rm", "-f", container).Run()
		exec.Command("docker", "volume", "rm", container+"-data").Run()
	})
	s3 := func(args ...string) string {
		out, _ := exec.Command("curl", append([]string{"-s", "--user", "shopkey:shop-secret-1", "--aws-sigv4", "aws:amz:us-east-1:s3"}, args...)...).CombinedOutput()
		return string(out)
	}
	for _, first := range []bool{true, false} {
		upkit.Typed(t, upkit.Key("y\n"))
		var started []startedSvc
		out := testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
		if !strings.Contains(out, container+" is ready") || strings.Contains(out, "shop-secret-1") {
			t.Fatalf("start:\n%s", out)
		}
		if first {
			if !strings.Contains(out, "shop-uploads") {
				t.Errorf("says which bucket it made:\n%s", out)
			}
			s3("-X", "PUT", "-d", "hello", at+"/shop-uploads/a.txt")
		}
		if got := s3(at + "/shop-uploads/a.txt"); got != "hello" {
			t.Errorf("first %v: %q", first, got)
		}
		StopServices(started)
	}
}

// Services that take the app's own login: the login the settings hold works, a wrong one doesn't,
// and the images a project's own extensions need have them.
func TestRealWiderLogins(t *testing.T) {
	realDocker(t)
	for _, c := range []struct{ name, svc, env, sql, ask, want string }{
		{"sql server", "sqlserver", "DATABASE_URL=sqlserver://sa:Strong-Pw-1@localhost:PORT\n", "",
			`/opt/mssql-tools18/bin/sqlcmd -C -S 127.0.0.1 -U sa -P Strong-Pw-1 -h -1 -Q "select 40+2"`, "42"},
		{"neo4j", "neo4j", "NEO4J_URI=bolt://localhost:PORT\nNEO4J_USERNAME=neo4j\nNEO4J_PASSWORD=shop-pw-1\n", "",
			`cypher-shell -u neo4j -p shop-pw-1 "return 40+2"`, "42"},
		{"influxdb", "influxdb", "INFLUX_URL=http://localhost:PORT\nINFLUX_TOKEN=shop-tok\nINFLUX_ORG=shop\nINFLUX_BUCKET=metrics\n", "",
			`influx bucket list --org shop --token shop-tok --host http://localhost:8086`, "metrics"},
		{"postgis", "postgres", "DATABASE_URL=postgres://shop:pw-1@localhost:PORT/shop\n", "create extension postgis;",
			`psql -U shop -d shop -tAc "create extension if not exists postgis; select postgis_version()"`, "3."},
		{"timescaledb", "postgres", "DATABASE_URL=postgres://shop:pw-1@localhost:PORT/shop\n", "create extension timescaledb;",
			`psql -U shop -d shop -tAc "create extension if not exists timescaledb; select extname from pg_extension where extname='timescaledb'"`, "timescaledb"},
		{"opensearch", "elasticsearch", "OPENSEARCH_URL=http://localhost:PORT\n", "", `curl -s http://localhost:9200`, "opensearch"},
	} {
		t.Run(c.name, func(t *testing.T) {
			port := testkit.FreePort(t)
			root := filepath.Join(t.TempDir(), "wider "+c.name)
			os.MkdirAll(filepath.Join(root, "api"), 0o755)
			pkg := `{"name":"api"}`
			if c.name == "opensearch" {
				pkg = `{"name":"api","dependencies":{"@opensearch-project/opensearch":"2"}}`
			}
			os.WriteFile(filepath.Join(root, "api", "package.json"), []byte(pkg), 0o644)
			os.WriteFile(filepath.Join(root, "api", "1.sql"), []byte(c.sql), 0o644)
			os.WriteFile(filepath.Join(root, "api", ".env"), []byte(strings.ReplaceAll(c.env, "PORT", strconv.Itoa(port))), 0o644)
			parts := []*plan.UpPart{{Part: &plan.Part{Name: "api", Folder: "api", Run: "node a.js", Needs: []string{c.svc + ":" + strconv.Itoa(port)}},
				Kind: "node", Dir: filepath.Join(root, "api"), Root: root}}
			container := "unbotch-" + slug(filepath.Base(root)) + "-" + c.svc
			t.Cleanup(func() {
				exec.Command("docker", "rm", "-f", container).Run()
				exec.Command("docker", "volume", "rm", container+"-data").Run()
			})
			upkit.Typed(t, upkit.Key("y\n"))
			var started []startedSvc
			start := time.Now()
			out := testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
			if !strings.Contains(out, container+" is ready") {
				t.Fatalf("start (%s):\n%s", time.Since(start), out)
			}
			t.Logf("ready after %s", time.Since(start).Round(time.Second))
			if v := inContainer(t, container, c.ask); !strings.Contains(v, c.want) {
				t.Errorf("want %q, got %q", c.want, v)
			}
			StopServices(started)
		})
	}
}
