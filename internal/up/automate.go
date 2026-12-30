package up

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

// Steps unbotch up can do for you, each asked first: a secret that only has to be random, and a
// config file each person copies from its sample.

// ownSecret names a secret the app makes up for itself, to sign its own tokens and cookies. A
// name that another company's key could have, like ACCESS_TOKEN_SECRET (X) or APP_SECRET
// (Facebook), isn't here: a made-up value would look right and fail later.
var ownSecret = regexp.MustCompile(`^(?:(?:JWT|SESSION|COOKIE|CSRF|AUTH|NEXTAUTH|BETTER_AUTH)_SECRET(?:_KEY)?|(?:DJANGO_|FLASK_)?SECRET_KEY|SECRET_KEY_BASE)$`)

// makeSecrets offers to fill in the empty secrets among names with random values made here.
func makeSecrets(p *plan.UpPart, env, shown string, names []string) {
	var own []string
	for _, n := range names {
		if ownSecret.MatchString(n) {
			own = append(own, n)
		}
	}
	if len(own) == 0 {
		return
	}
	list, value := strings.Join(own, " and "), "a random value"
	if len(own) > 1 {
		list, value = strings.Join(own, ", "), "random values"
	}
	if term.Questions.Confirm(fmt.Sprintf("%s: %s: fill in %s with %s, made on this computer?", p.Name, shown, list, value)) != term.Yes {
		return
	}
	if err := fillSecrets(env, own); err != nil {
		p.Warn(term.Yellow("couldn't change "+shown+": ") + err.Error())
		return
	}
	plan.UpSay(p, "check", "filled in "+list+" in "+shown)
}

// fillSecrets gives each empty NAME= line of env a random value, and changes nothing else.
func fillSecrets(env string, names []string) error {
	b, err := os.ReadFile(env)
	if err != nil {
		return err
	}
	text := string(b)
	for _, n := range names {
		var r [32]byte
		if _, err := rand.Read(r[:]); err != nil {
			return err
		}
		empty := regexp.MustCompile(`(?m)^(\s*(?:export\s+)?` + regexp.QuoteMeta(n) + `[ \t]*=)[ \t]*(?:""|'')?[ \t]*(\r?)$`)
		text = empty.ReplaceAllString(text, "${1}"+hex.EncodeToString(r[:])+"${2}")
	}
	st, err := os.Stat(env)
	if err != nil {
		return err
	}
	return os.WriteFile(env, []byte(text), st.Mode().Perm())
}

// sampleConfig is a config file's sample: database.yml.sample, config.example.json.
var sampleConfig = regexp.MustCompile(`(?i)^(?:(.+\.(?:ya?ml|json|toml|ini|conf|cfg|py|js|ts|php|properties))\.(?:sample|example|template)|(.+)[._-](?:sample|example|template)(\.(?:ya?ml|json|toml|ini|conf|cfg|py|js|ts|php|properties)))$`)

// offerConfigs offers to copy a sample whose real file is missing and ignored by git: that the
// project ignores it says each person makes their own. It never replaces a file.
func offerConfigs(p *plan.UpPart) {
	for _, d := range []string{p.Dir, filepath.Join(p.Dir, "config")} {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			m := sampleConfig.FindStringSubmatch(e.Name())
			if m == nil || e.IsDir() {
				continue
			}
			to := filepath.Join(d, m[1]+m[2]+m[3])
			if checks.Exists(to) || !gitIgnores(to) {
				continue
			}
			from := filepath.Join(d, e.Name())
			shown, sample := rules.RelSlash(p.Dir, to), rules.RelSlash(p.Dir, from)
			if term.Questions.Confirm(fmt.Sprintf("%s: there's no %s, only %s. Create %s from it?", p.Name, shown, sample, shown)) != term.Yes {
				p.Warn(term.Yellow("no "+shown+": ") + "the app may miss its settings")
			} else if err := rules.CopyNew(from, to); err != nil {
				p.Warn(term.Yellow("couldn't create "+shown+": ") + err.Error())
			} else {
				plan.UpSay(p, "check", "created "+shown+" from "+sample+". Look through it: its values are the sample's")
			}
		}
	}
}

// gitIgnores asks git, which knows every ignore file. No git, or no repository: no.
func gitIgnores(file string) bool {
	return exec.Command("git", "-C", filepath.Dir(file), "check-ignore", "-q", "--", file).Run() == nil
}

// setupAll asks about several waiting one-time steps in one question. It says whether all may run;
// after a no, each is asked by itself.
func setupAll(p *plan.UpPart, steps []string) bool {
	if len(steps) < 2 {
		return false
	}
	return term.Questions.Confirm(fmt.Sprintf("%s: run these %d one-time setup steps: %s?", p.Name, len(steps), strings.Join(steps, ", then "))) == term.Yes
}
