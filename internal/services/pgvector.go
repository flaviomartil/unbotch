package services

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The official postgres image doesn't have these extensions, and CREATE EXTENSION fails there:
// PostgreSQL 16 with each, for projects that use it.
const (
	pgvectorImage  = "pgvector/pgvector:pg16"
	postgisImage   = "postgis/postgis:16-3.5"
	timescaleImage = "timescale/timescaledb:2.22.1-pg16"
)

var (
	pgvectorPackage = regexp.MustCompile(`(?i)["'\s/=]pgvector(?:-go|-python)?\b|pgvector/pgvector-go`)
	vectorExtension = regexp.MustCompile(`(?i)create\s+extension[^;\n]*\bvector\b|extensions\s*=\s*\[[^\]]*\b(?:pg)?vector\b`)

	postgisExtension   = regexp.MustCompile(`(?i)create\s+extension[^;\n]*\bpostgis\b|extensions\s*=\s*\[[^\]]*\bpostgis\b|django\.contrib\.gis\.db\.backends\.postgis`)
	timescaleExtension = regexp.MustCompile(`(?i)create\s+extension[^;\n]*\btimescaledb\b`)
	openSearchClient   = regexp.MustCompile(`@opensearch-project/opensearch|opensearch-py|opensearch-project/opensearch-go|opensearch-java|opensearch-rest`)
	noMatch            = regexp.MustCompile(`$^`)
)

// openSearch takes the place of Elasticsearch, whose own clients refuse it, for a project with
// OpenSearch's client, which refuses Elasticsearch.
var openSearch = containerImage{image: "opensearchproject/opensearch:2.19.3", dataDir: "/usr/share/opensearch/data", port: 9200, slow: true,
	env: fixed("discovery.type=single-node", "DISABLE_SECURITY_PLUGIN=true", "DISABLE_INSTALL_DEMO_CONFIG=true", "OPENSEARCH_JAVA_OPTS=-Xms512m -Xmx512m")}

// imageFor is img, or the image a project needs in its place.
func imageFor(svc string, img containerImage, root string, dirs []string) containerImage {
	switch {
	case svc == "elasticsearch" && uses(root, dirs, openSearchClient, noMatch):
		return openSearch
	case svc != "postgres":
	case usesPgvector(root, dirs):
		img.image = pgvectorImage
	case uses(root, dirs, noMatch, timescaleExtension):
		img.image = timescaleImage
	case uses(root, dirs, noMatch, postgisExtension):
		img.image = postgisImage
	}
	return img
}

// usesPgvector says whether a part's folder (or the project's root) uses pgvector: a client
// package in its manifest, or a migration or Prisma schema that creates the extension.
func usesPgvector(root string, dirs []string) bool {
	return uses(root, dirs, pgvectorPackage, vectorExtension)
}

// uses says whether a part's folder (or the project's root) has a manifest that matches pkg, or
// a migration, schema or source file that matches code.
func uses(root string, dirs []string, pkg, code *regexp.Regexp) bool {
	manifests := []string{"package.json", "requirements.txt", "pyproject.toml", "Pipfile", "go.mod", "pom.xml", "build.gradle", "build.gradle.kts"}
	for _, d := range append([]string{"."}, dirs...) {
		base := filepath.Join(root, d)
		for _, m := range manifests {
			if b, err := os.ReadFile(filepath.Join(base, m)); err == nil && pkg.Match(b) {
				return true
			}
		}
		found := false
		filepath.WalkDir(base, func(p string, e fs.DirEntry, err error) error {
			if err != nil || found {
				return filepath.SkipDir
			}
			if e.IsDir() {
				rel, _ := filepath.Rel(base, p)
				if n := e.Name(); p != base && (strings.HasPrefix(n, ".") || n == "node_modules" || n == "vendor" || n == "venv" || strings.Count(rel, string(filepath.Separator)) >= 4) {
					return filepath.SkipDir
				}
				return nil
			}
			if ext := filepath.Ext(p); ext != ".sql" && ext != ".prisma" && ext != ".py" && ext != ".ts" && ext != ".js" {
				return nil
			}
			if st, err := e.Info(); err != nil || st.Size() > 1<<20 {
				return nil
			}
			if b, err := os.ReadFile(p); err == nil && code.Match(b) {
				found = true
			}
			return nil
		})
		if found {
			return true
		}
	}
	return false
}
