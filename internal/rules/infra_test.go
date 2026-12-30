package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Real output, Docker 29.10 and postgres:16 on Linux.
const (
	pgRoleOut      = "psql: error: connection to server on socket \"/var/run/postgresql/.s.PGSQL.5432\" failed: FATAL:  role \"nobody\" does not exist\n"
	pgSocketOut    = "psql: error: connection to server on socket \"/var/run/postgresql/.s.PGSQL.5432\" failed: No such file or directory\n\tIs the server running locally and accepting connections on that socket?\n"
	pgVectorOut    = "ERROR:  extension \"vector\" is not available\nDETAIL:  Could not open extension control file \"/usr/share/postgresql/16/extension/vector.control\": No such file or directory.\nHINT:  The extension must first be installed on the system where PostgreSQL is running.\n"
	composeNoneOut = "no configuration file provided: not found\n"
	nameTakenOut   = "docker: Error response from daemon: Conflict. The container name \"/dup\" is already in use by container \"b10b223a2beb89542af8d0a69c6793eb9ad65d761c398de34f438a8887ee5765\". You have to remove (or rename) that container to be able to reuse that name.\n\nRun 'docker run --help' for more information\n"
	manifestOut    = "Error response from daemon: no matching manifest for linux/s390x in the manifest list entries: no match for platform in manifest: not found\n"
)

var infraCases = []ruleCase{
	{name: "postgres role missing", out: pgRoleOut, want: `PostgreSQL has no user (role) called "nobody"`},
	{name: "postgres role missing: make it", out: pgRoleOut, want: "createuser --superuser nobody"},
	{name: "postgres extension", out: pgVectorOut, want: "doesn't have the vector extension installed"},
	{name: "postgres extension: the image", out: pgVectorOut, want: "pgvector/pgvector:pg16"},
	{name: "compose: none anywhere", out: composeNoneOut, want: "none in the folders below it either", files: map[string]string{"README.md": "x"}},
	{name: "compose: one below", out: composeNoneOut, want: "docker compose -f deploy/docker-compose.yml up",
		files: map[string]string{"deploy/docker-compose.yml": "services: {}\n", "node_modules/x/compose.yaml": "services: {}\n"}},
	{name: "container name taken", out: nameTakenOut, want: "a container named dup already exists"},
	{name: "container name taken: never removed for you", out: nameTakenOut, want: "I won't do it for you"},
	{name: "no build for this platform", out: manifestOut, want: "the image has no build for linux/s390x"},
	{name: "no arm64 build", out: "no matching manifest for linux/arm64/v8 in the manifest list entries\n", want: "platform: linux/amd64"},
}

func TestInfraRules(t *testing.T) {
	for _, c := range infraCases {
		t.Run(c.name, func(t *testing.T) {
			if c.files == nil {
				c.files = map[string]string{"x.txt": "x"}
			}
			c.lang = "node"
			checkRule(t, c)
		})
	}
}

// With nothing on 127.0.0.1:5432, no server on the socket says how to start one; with
// PostgreSQL on 5432 (in Docker, say), it says to connect over TCP.
func TestPgNoSocket(t *testing.T) {
	d := pgNoSocket(&Target{}, &Result{Out: pgSocketOut})
	if d == nil || !strings.Contains(d.Cause, "/var/run/postgresql/.s.PGSQL.5432") && !strings.Contains(d.Cause, "127.0.0.1:5432") {
		t.Fatalf("%+v", d)
	}
	all := strings.Join(append(d.Checks, d.Advice...), "\n")
	if !strings.Contains(all, "start it") && !strings.Contains(all, "host to localhost") {
		t.Errorf("start it, or connect over TCP: %s", all)
	}
}

// Near misses stay quiet: a database (not a role) that doesn't exist is db.go's, and a socket
// error with a TCP address isn't the socket rule's.
func TestInfraRulesQuiet(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	for _, out := range []string{
		"psql: error: connection to server at \"127.0.0.1\", port 5432 failed: FATAL:  database \"nodb\" does not exist\n",
		"error: password authentication failed for user \"nobody\"\n",
		"Error: Conflict. The container name is fine\n",
	} {
		if d := infraRules(&Target{}, &Result{Out: out}); d != nil {
			t.Errorf("%q: %s", out, d.Cause)
		}
	}
}
