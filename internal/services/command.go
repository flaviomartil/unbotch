package services

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/pritam-ago/unbotch/internal/term"
)

const servicesUsage = `unbotch services                 list the containers unbotch made, for every project
unbotch services logs <name>     the last 50 lines of one's log (-n 200 for more)
unbotch services stop [name...]  stop them all, or the ones named
unbotch services start <name>    start one again, with the data it kept

A name can be the container's whole name or a part of it that matches one container,
like "postgres" or "shop-redis". unbotch never removes a container or its volume: it says how.
`

// made is one container unbotch made, as docker ps describes it.
type made struct {
	name, image, state, ports, volume string
}

// listMade asks Docker for the containers labelled made-by=unbotch. A variable, for tests.
var listMade = func() ([]made, error) {
	out, err := docker(nil, "ps", "-a", "--no-trunc", "--filter", "label=made-by=unbotch", "--format", "{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Ports}}\t{{.Mounts}}")
	if err != nil {
		return nil, fmt.Errorf("%s", lastLines(failText(out, err), 1))
	}
	return parseMade(out), nil
}

func parseMade(out string) []made {
	var ms []made
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 3 || f[0] == "" {
			continue
		}
		for len(f) < 5 { // the answer is trimmed: a last line's empty ports and mounts are gone
			f = append(f, "")
		}
		m := made{name: f[0], image: f[1], state: f[2], ports: hostAddrs(f[3])}
		for _, v := range strings.Split(f[4], ",") {
			if strings.HasPrefix(v, f[0]) { // its own named volume, not an anonymous one
				m.volume = v
			}
		}
		ms = append(ms, m)
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].name < ms[j].name })
	return ms
}

// hostAddrs keeps the host side of docker's port list: "127.0.0.1:5433->5432/tcp" is 127.0.0.1:5433.
func hostAddrs(ports string) string {
	var out []string
	for _, p := range strings.Split(ports, ", ") {
		if host, _, ok := strings.Cut(p, "->"); ok && !strings.HasPrefix(host, "[::]") && !strings.HasPrefix(host, ":::") {
			out = append(out, host)
		}
	}
	return strings.Join(out, " ")
}

// pick finds the containers a name means: the whole name, else the ones it's a part of.
func pick(ms []made, name string) ([]made, error) {
	var part []made
	for _, m := range ms {
		if m.name == name {
			return []made{m}, nil
		}
		if strings.Contains(m.name, name) {
			part = append(part, m)
		}
	}
	switch len(part) {
	case 0:
		return nil, fmt.Errorf("no container unbotch made matches %q (unbotch services lists them)", name)
	case 1:
		return part, nil
	}
	var names []string
	for _, m := range part {
		names = append(names, m.name)
	}
	return nil, fmt.Errorf("%q matches more than one: %s. Use more of the name", name, strings.Join(names, ", "))
}

// ServicesCommand is unbotch services: what unbotch up started in containers of its own, their
// logs, and stopping or starting them. It never removes anything.
func ServicesCommand(args []string) int {
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	if sub == "-h" || sub == "--help" || sub == "help" {
		fmt.Print(servicesUsage)
		return 0
	}
	if !map[string]bool{"list": true, "ls": true, "logs": true, "stop": true, "start": true}[sub] {
		fmt.Fprintf(os.Stderr, "unknown services command %q\n\n%s", sub, servicesUsage)
		return 2
	}
	if why := DockerDown(); why != "" {
		fmt.Fprintln(os.Stderr, term.Red("unbotch services: ")+why)
		return 1
	}
	ms, err := listMade()
	if err != nil {
		fmt.Fprintln(os.Stderr, term.Red("unbotch services: ")+"I couldn't ask Docker: "+err.Error())
		return 1
	}
	switch sub {
	case "list", "ls":
		return listServices(ms)
	case "logs":
		n := "50"
		var names []string
		for i := 0; i < len(args); i++ {
			if args[i] == "-n" && i+1 < len(args) {
				n, i = args[i+1], i+1
				continue
			}
			names = append(names, args[i])
		}
		if len(names) != 1 {
			fmt.Fprint(os.Stderr, "name one container: unbotch services logs <name>\n\n"+servicesUsage)
			return 2
		}
		p, err := pick(ms, names[0])
		if err != nil {
			fmt.Fprintln(os.Stderr, term.Red("unbotch services: ")+err.Error())
			return 1
		}
		// The container's own stdout and stderr, as docker logs gives them.
		c := exec.Command("docker", "logs", "--tail", n, p[0].name)
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if c.Run() != nil {
			return 1
		}
		return 0
	case "stop", "start":
		todo := ms
		if len(args) > 0 {
			todo = nil
			for _, a := range args {
				p, err := pick(ms, a)
				if err != nil {
					fmt.Fprintln(os.Stderr, term.Red("unbotch services: ")+err.Error())
					return 1
				}
				todo = append(todo, p...)
			}
		} else if sub == "start" {
			fmt.Fprint(os.Stderr, "name what to start: unbotch services start <name>\n\n"+servicesUsage)
			return 2
		}
		code, did := 0, 0
		for _, m := range todo {
			running := m.state == "running"
			if (sub == "stop") != running {
				continue // already as asked
			}
			term.Say(term.Dim("services: docker " + sub + " " + m.name))
			if out, err := docker(nil, sub, m.name); err != nil {
				term.Say(term.Red("services: docker "+sub+" failed: ") + lastLines(failText(out, err), 5))
				code = 1
				continue
			}
			did++
		}
		if did == 0 && code == 0 {
			state := map[string]string{"stop": "stopped", "start": "running"}[sub]
			term.Say(fmt.Sprintf("Nothing to do: %s already %s.", plural(len(todo), "it's", "they're"), state))
		}
		return code
	}
	return 0
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func listServices(ms []made) int {
	if len(ms) == 0 {
		fmt.Println("unbotch hasn't made any containers. unbotch up offers to, when a project needs a service that isn't running.")
		return 0
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "CONTAINER\tIMAGE\tSTATE\tADDRESS\tDATA IN")
	stopped := 0
	for _, m := range ms {
		vol := m.volume
		if vol == "" {
			vol = "-"
		}
		on := m.ports
		if on == "" {
			on = "-"
		}
		if m.state != "running" {
			stopped++
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", m.name, m.image, m.state, on, vol)
	}
	w.Flush()
	fmt.Println()
	fmt.Println("unbotch services logs <name> shows one's log; stop and start take names too.")
	if stopped > 0 {
		fmt.Println("To remove one for good: docker rm <container>, then docker volume rm <volume>. The second deletes its data.")
	}
	return 0
}
