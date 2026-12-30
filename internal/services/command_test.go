package services

import (
	"strings"
	"testing"
)

// docker ps -a --no-trunc --filter label=made-by=unbotch, as Docker 29 printed it (real output).
const madeOut = "unbotch-shop-memcached\tmemcached:1\texited\t\t\nunbotch-shop-redis\tredis:7\trunning\t127.0.0.1:6390->6379/tcp\tunbotch-shop-redis-data\n"

func TestParseMade(t *testing.T) {
	ms := parseMade(madeOut)
	if len(ms) != 2 {
		t.Fatalf("%+v", ms)
	}
	if m := ms[1]; m.name != "unbotch-shop-redis" || m.state != "running" || m.ports != "127.0.0.1:6390" || m.volume != "unbotch-shop-redis-data" {
		t.Errorf("redis: %+v", m)
	}
	if m := ms[0]; m.volume != "" || m.ports != "" {
		t.Errorf("memcached keeps no data, and is stopped: %+v", m)
	}
	if ms := parseMade("unbotch-x-memcached\tmemcached:1\texited"); len(ms) != 1 || ms[0].state != "exited" {
		t.Errorf("a last line trimmed of its empty fields: %+v", ms)
	}
	if h := hostAddrs("127.0.0.1:8025->8025/tcp, 127.0.0.1:2525->1025/tcp"); h != "127.0.0.1:8025 127.0.0.1:2525" {
		t.Errorf("both of Mailpit's: %q", h)
	}
	if v := parseMade("unbotch-a-postgres\tpostgres:16\trunning\t\tabc123def,unbotch-a-postgres-data\n")[0].volume; v != "unbotch-a-postgres-data" {
		t.Errorf("its own volume, not an anonymous one: %q", v)
	}
}

func TestPickByName(t *testing.T) {
	ms := parseMade(madeOut)
	if p, err := pick(ms, "unbotch-shop-redis"); err != nil || len(p) != 1 {
		t.Errorf("whole name: %v %v", p, err)
	}
	if p, err := pick(ms, "redis"); err != nil || p[0].name != "unbotch-shop-redis" {
		t.Errorf("a part that matches one: %v %v", p, err)
	}
	if _, err := pick(ms, "shop"); err == nil || !strings.Contains(err.Error(), "unbotch-shop-memcached, unbotch-shop-redis") {
		t.Errorf("a part that matches two does nothing, and names them: %v", err)
	}
	if _, err := pick(ms, "mongo"); err == nil {
		t.Error("no match")
	}
}

func TestServicesCommandUsage(t *testing.T) {
	if c := ServicesCommand([]string{"remove", "x"}); c != 2 {
		t.Errorf("no remove command: exit %d", c)
	}
	if c := ServicesCommand([]string{"help"}); c != 0 {
		t.Errorf("help: exit %d", c)
	}
}
