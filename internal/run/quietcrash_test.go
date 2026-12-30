package run

import (
	"testing"

	"github.com/pritam-ago/unbotch/internal/rules"
)

// mvn spring-boot:run ended with BUILD SUCCESS and exit 0 though the app had failed to start
// (cloudfavorites/favorites-web, 2026-12-30).
func TestQuietCrash(t *testing.T) {
	out := "2026-12-30 07:48:58.001 ERROR 5012 --- [  restartedMain] o.s.boot.SpringApplication               : Application run failed\n\njava.lang.NoClassDefFoundError: Could not initialize class org.codehaus.groovy.runtime.InvokerHelper\n[INFO] BUILD SUCCESS\n"
	for _, c := range []struct {
		out   string
		ports []int
		want  bool
	}{{out, nil, true}, {out, []int{8080}, false}, {"[INFO] BUILD SUCCESS\n", nil, false}} {
		if got := quietCrash(&rules.Target{SeenPorts: c.ports}, &rules.Result{Out: c.out}); got != c.want {
			t.Errorf("%q, ports %v: %v", c.out, c.ports, got)
		}
	}
}
