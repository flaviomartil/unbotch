package services

import (
	"errors"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/plan"
)

// A check has three answers: yes, no, and "couldn't check". A check that couldn't run is
// never told as a no, or as a cause: unbotch says what it couldn't check, and why.

// notThere says whether a command failed because its program isn't there (in a container's
// image, say), rather than because it ran and answered no.
func notThere(out string, err error) bool {
	if err == nil {
		return false
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && (ee.ExitCode() == 126 || ee.ExitCode() == 127) {
		return true
	}
	return regexp.MustCompile(`executable file not found|: not found|command not found|No such file or directory`).MatchString(out)
}

// readyCommands are commands inside a container that work once the service accepts commands,
// newest tool first: older images have only the older one (mongo:4.2 has mongo, not mongosh).
// port is where it listens inside the container; 0 means its usual one.
func readyCommands(kind string, port int) [][]string {
	p := plan.ServicePort[kind]
	if port != 0 {
		p = strconv.Itoa(port)
	}
	switch kind {
	case "mongodb":
		ping := "db.runCommand({ping:1}).ok"
		return [][]string{{"mongosh", "--quiet", "--port", p, "--eval", ping}, {"mongo", "--quiet", "--port", p, "--eval", ping}}
	case "postgres":
		return [][]string{{"pg_isready", "-h", "127.0.0.1", "-p", p, "-q"}}
	case "mysql":
		return [][]string{{"mysqladmin", "ping", "-h", "127.0.0.1", "-P", p, "--silent"}, {"mariadb-admin", "ping", "-h", "127.0.0.1", "-P", p, "--silent"}}
	case "redis":
		return [][]string{{"redis-cli", "-p", p, "ping"}, {"valkey-cli", "-p", p, "ping"}}
	case "rabbitmq":
		return [][]string{{"rabbitmq-diagnostics", "-q", "check_port_listener", p}}
	case "kafka":
		// Only unbotch's own container, on its inside listener: a compose file's Kafka may tell the
		// tool to come back on an address that only works from outside, so there the port is asked.
		if port != kafkaInside {
			return nil
		}
		return [][]string{{"timeout", "10", "/opt/kafka/bin/kafka-broker-api-versions.sh", "--bootstrap-server", "localhost:" + p}}
	case "elasticsearch":
		return [][]string{{"curl", "-fs", "http://127.0.0.1:" + p + "/_cluster/health?wait_for_status=yellow&timeout=1s"}}
	case "clickhouse":
		return [][]string{{"wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8123/ping"}}
	case "qdrant": // its image has no curl or wget
		return [][]string{{"bash", "-c", "exec 3<>/dev/tcp/127.0.0.1/" + p + ` && printf 'GET /readyz HTTP/1.0\r\n\r\n' >&3 && grep -q ' 200 ' <&3`}}
	case "sqlserver": // its own password, from its own environment
		return [][]string{{"sh", "-c", `/opt/mssql-tools18/bin/sqlcmd -C -S 127.0.0.1,` + p + ` -U sa -P "$MSSQL_SA_PASSWORD" -b -Q "select 1"`}}
	case "cassandra":
		return [][]string{{"cqlsh", "127.0.0.1", p, "-e", "describe keyspaces"}}
	case "neo4j", "zookeeper": // docker's own proxy takes connections on the host before they listen
		return [][]string{{"bash", "-c", "exec 3<>/dev/tcp/127.0.0.1/" + p}}
	case "mqtt":
		return [][]string{{"mosquitto_pub", "-p", p, "-t", "unbotch/ready", "-n"}, {"emqx", "ctl", "status"}}
	case "etcd":
		return [][]string{{"etcdctl", "--endpoints=http://127.0.0.1:" + p, "endpoint", "health"}}
	case "temporal":
		return [][]string{{"temporal", "operator", "cluster", "health", "--address", "127.0.0.1:" + p}, {"tctl", "cluster", "health"}}
	case "meilisearch":
		return [][]string{{"curl", "-fs", "http://127.0.0.1:" + p + "/health"}}
	}
	return nil
}

// execUser is who the ready and login commands run as inside the container. RabbitMQ's tools,
// run as root before the server has started, make its .erlang.cookie as root, and the server
// (user rabbitmq) can't read it then: it stops with eacces.
func execUser(kind string) []string {
	if kind == "rabbitmq" {
		return []string{"-u", "rabbitmq"}
	}
	return nil
}

// readyCommand is the newest of readyCommands.
func readyCommand(kind string, port int) []string {
	if c := readyCommands(kind, port); c != nil {
		return c[0]
	}
	return nil
}

// toolNames names the programs of a list of commands, for "its image has no mongosh or mongo".
func toolNames(cmds [][]string) string {
	var n []string
	for _, c := range cmds {
		if c[0] == "sh" {
			n = append(n, strings.Fields(strings.TrimLeft(regexp.MustCompile(`^(?:\w+="[^"]*" )+`).ReplaceAllString(c[2], ""), " "))[0])
		} else {
			n = append(n, c[0])
		}
	}
	return strings.Join(n, " or ")
}

// askInside runs each command in the container until one is there to answer. It says yes or
// no from the first that ran; with none there, known is false.
func askInside(env []string, id string, cmds [][]string, extra ...string) (ok, known bool, said string) {
	for _, c := range cmds {
		args := append(append([]string{"exec"}, extra...), id)
		out, err := docker(env, append(args, c...)...)
		text := failText(out, err)
		if notThere(text, err) {
			continue
		}
		return err == nil, true, text
	}
	return false, false, ""
}

// loginRefused says whether a failed login check failed on the login details themselves.
var loginRefused = regexp.MustCompile(`(?i)authentication failed|failed to authenticate|password authentication failed|access denied|WRONGPASS|NOAUTH|invalid username|invalid password|AuthenticationFailed|login failed|bad auth`)

// readyPage is a page of the service's own that answers once it's ready, asked from this machine:
// many images have no curl to ask with inside. Any answer but a server error counts, so one that
// wants a login is ready too.
var readyPage = map[string]string{"couchdb": "/_up", "typesense": "/health", "influxdb": "/health", "consul": "/v1/status/leader",
	"vault": "/v1/sys/health", "localstack": "/_localstack/health", "arangodb": "/_api/version", "weaviate": "/v1/.well-known/ready",
	"chroma": "/api/v2/heartbeat", "dynamodb": "/", "surrealdb": "/health", "gotenberg": "/health"}

// pageAnswers says whether the service's page on port answers.
func pageAnswers(kind string, port int) bool {
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	r, err := c.Get("http://127.0.0.1:" + strconv.Itoa(port) + readyPage[kind])
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode < 500
}
