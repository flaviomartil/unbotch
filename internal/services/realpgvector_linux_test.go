package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A project whose migration creates the vector extension: the PostgreSQL unbotch starts has it.
func TestRealPgvector(t *testing.T) {
	realDocker(t)
	db := realDB{"postgres", "postgres://shop:first-pw@127.0.0.1:PORT/shopdb", "", ""}
	parts, _, container := realProject(t, db, "real vector")
	root := parts[0].Root
	os.MkdirAll(filepath.Join(root, "api", "migrations"), 0o755)
	os.WriteFile(filepath.Join(root, "api", "migrations", "001.sql"), []byte("CREATE EXTENSION IF NOT EXISTS vector;\n"), 0o644)
	upkit.Typed(t, upkit.Key("y\n"))
	var started []startedSvc
	out := testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
	defer StopServices(started)
	if !strings.Contains(out, pgvectorImage) || !strings.Contains(out, "is ready") {
		t.Fatalf("started with %s:\n%s", pgvectorImage, out)
	}
	v := inContainer(t, container, `psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -tAc "create extension if not exists vector; select '[1,2]'::vector"`)
	if !strings.Contains(v, "[1,2]") {
		t.Errorf("the vector extension works: %q", v)
	}
}
