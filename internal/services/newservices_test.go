package services

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

func oneStart(t *testing.T, env string, n plan.Need) svcStart {
	t.Helper()
	root := testkit.Setup(t, map[string]string{".env": env})
	st := planStarts(root, "Shop", []string{"."}, []plan.Need{n}, func(string) string { return "" })
	if len(st) != 1 || st[0].kind != "container" {
		t.Fatalf("want one container, got %+v", st)
	}
	return st[0]
}

// S3 storage takes the app's own keys, and gets the bucket its settings name.
func TestS3Container(t *testing.T) {
	s := oneStart(t, "S3_ENDPOINT=http://localhost:9100\nS3_ACCESS_KEY_ID=shopkey\nS3_SECRET_ACCESS_KEY=shop-secret\nS3_BUCKET=shop-uploads\n",
		plan.Need{Service: "s3", Port: 9100, From: ".env:1 S3_ENDPOINT"})
	if got := strings.Join(s.secretEnv, " "); got != "ROOT_ACCESS_KEY=shopkey ROOT_SECRET_KEY=shop-secret" {
		t.Errorf("keys: %q", got)
	}
	if got := strings.Join(s.buckets, " "); got != "shop-uploads" {
		t.Errorf("buckets: %q", got)
	}
	run := strings.Join(s.runArgs(), " ")
	if !strings.Contains(run, "127.0.0.1:9100:9000") || strings.Contains(run, "shop-secret") {
		t.Errorf("run: %s", run)
	}
}

func TestS3ContainerWithoutKeys(t *testing.T) {
	s := oneStart(t, "MINIO_ENDPOINT=http://localhost:9000\nMINIO_BUCKET=../../etc\n", plan.Need{Service: "s3", Port: 9000, From: ".env:1 MINIO_ENDPOINT"})
	if got := strings.Join(s.secretEnv, " "); got != "ROOT_ACCESS_KEY=minioadmin ROOT_SECRET_KEY=minioadmin" {
		t.Errorf("MinIO's own defaults, which code falls back to: %q", got)
	}
	if len(s.buckets) != 0 {
		t.Errorf("not a bucket's name: %q", s.buckets)
	}
}

func TestClickHouseContainer(t *testing.T) {
	s := oneStart(t, "CLICKHOUSE_URL=http://localhost:8123\nCLICKHOUSE_USER=shop\nCLICKHOUSE_PASSWORD=pw1\nCLICKHOUSE_DATABASE=events\n",
		plan.Need{Service: "clickhouse", Port: 8123, From: ".env:1 CLICKHOUSE_URL"})
	if got := strings.Join(s.secretEnv, " "); got != "CLICKHOUSE_USER=shop CLICKHOUSE_PASSWORD=pw1 CLICKHOUSE_DB=events" {
		t.Errorf("login: %q", got)
	}
	// The native protocol's address: the same server, on its other port.
	s = oneStart(t, "CH=clickhouse://shop:pw2@localhost:9000/events\n", plan.Need{Service: "clickhouse", Port: 9000, From: ".env:1 CH"})
	if got := strings.Join(s.secretEnv, " "); s.target != 9000 || got != "CLICKHOUSE_USER=shop CLICKHOUSE_PASSWORD=pw2 CLICKHOUSE_DB=events" {
		t.Errorf("target %d, login %q", s.target, got)
	}
	s = oneStart(t, "CLICKHOUSE_URL=http://localhost:8123\n", plan.Need{Service: "clickhouse", Port: 8123, From: ".env:1 CLICKHOUSE_URL"})
	if got := strings.Join(s.secretEnv, " "); got != "CLICKHOUSE_SKIP_USER_SETUP=1" {
		t.Errorf("no login in the settings: none needed, got %q", got)
	}
}

// An ASP.NET project's login is in its connection string.
func TestConnectionStringLogin(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"api/appsettings.json": "\ufeff" + `{"ConnectionStrings":{"Db":"Host=localhost;Port=5433;Database=shop;Username=u;Password=secret1"}}`,
		"api/api.csproj": `<Project Sdk="Microsoft.NET.Sdk.Web"><PackageReference Include="Npgsql" /></Project>`})
	ns := plan.FindNeeds(root, "api", nil, nil)
	if len(ns) != 1 || ns[0].Port != 5433 {
		t.Fatalf("needs: %+v", ns)
	}
	if env, _ := containerLogin(root, ns[0]); strings.Join(env, " ") != "POSTGRES_USER=u POSTGRES_DB=shop POSTGRES_PASSWORD=secret1" {
		t.Errorf("login: %q", env)
	}
}
