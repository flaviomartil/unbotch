package rules

import (
	"os"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Refusals that aren't about a file: each used to be called one.
func TestAccessRules(t *testing.T) {
	for _, c := range []struct{ name, goos, out, want string }{
		{"docker socket", "linux", "permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock: Get \"http://%2Fvar%2Frun%2Fdocker.sock/v1.47/containers/json\": dial unix /var/run/docker.sock: connect: permission denied\n", "docker group"},
		{"docker socket from node", "linux", "Error: connect EACCES /var/run/docker.sock\n    at PipeConnectWrap.afterConnect [as oncomplete] (node:net:1611:16)\n", "docker group"},
		{"git ssh key", "linux", "git@github.com: Permission denied (publickey).\r\nfatal: Could not read from remote repository.\n", "github.com didn't accept an SSH key"},
		{"git ssh key, more ways", "linux", "git@gitlab.com: Permission denied (publickey,password).\n", "ssh -T git@gitlab.com"},
		{"low port, node", "linux", "Error: listen EACCES: permission denied 0.0.0.0:80\n    at Server.setupListenHandle [as _listen2] (node:net:1911:21)\n", "port 80 needs administrator rights"},
		{"low port, go", "linux", "2026/12/29 20:00:00 listen tcp :443: bind: permission denied\nexit status 1\n", "port 443 needs administrator rights"},
		{"reserved port, windows", "windows", "listen tcp 0.0.0.0:5000: bind: An attempt was made to access a socket in a way forbidden by its access permissions.\n", "Windows has port 5000 reserved or blocked"},
		{"reserved port, node on windows", "windows", "Error: listen EACCES: permission denied 0.0.0.0:3000\n", "excludedportrange"},
		{"port 80 on windows", "windows", "Error: listen EACCES: permission denied 0.0.0.0:80\n", "administrator rights: iisreset"},
		{"high port, linux", "linux", "Error: listen EACCES: permission denied 0.0.0.0:3000\n", "refused port 3000"},
		{"a file still is one", "linux", "Error: EACCES: permission denied, open '/etc/shadow'\n", "refused access to a file: /etc/shadow"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := accessRefused(c.out, c.goos)
			if d == nil {
				d = system(&Target{Lang: "node"}, &Result{Out: c.out, Exit: 1})
			}
			if d == nil {
				t.Fatal("nothing said")
			}
			if got := d.Cause + "\n" + strings.Join(d.Advice, "\n"); !strings.Contains(got, c.want) {
				t.Errorf("want %q in:\n%s", c.want, got)
			}
		})
	}
}

// The port rule sees these first: a refused port isn't one that was taken and is free again.
func TestPortRefusedNotTaken(t *testing.T) {
	wd, _ := os.Getwd()
	os.Chdir(testkit.Setup(t, map[string]string{"app.js": "require('http').createServer().listen(process.env.PORT || 59871)\n"}))
	defer os.Chdir(wd)
	for _, out := range []string{
		"listen tcp 0.0.0.0:59871: bind: An attempt was made to access a socket in a way forbidden by its access permissions.\n",
		"Error: listen EACCES: permission denied 0.0.0.0:59871\n",
	} {
		d := portRule(&Target{Lang: "node"}, &Result{Out: out, Exit: 1})
		if d == nil || strings.Contains(d.Cause, "it's free") || !strings.Contains(d.Cause, "59871") {
			t.Fatalf("%s: %+v", out, d)
		}
		if len(d.Fixes) == 0 || !strings.Contains(d.Fixes[0].Desc, "run on port") {
			t.Errorf("the code reads PORT, so another port should be offered: %+v", d.Fixes)
		}
	}
}
