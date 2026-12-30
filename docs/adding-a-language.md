# Adding a language or framework

A language in unbotch has up to five pieces. Each one is useful on its own, so a language
can land one small pull request at a time. Open a "new language" issue first, so the
pieces get a tracking issue and nobody builds the same one twice.

| Piece | What it does | Where |
|---|---|---|
| 1. Detect | Knows a command or file belongs to the language | `internal/checks/tools.go` |
| 2. Rules | Turns its errors into a cause and, when safe, a fix | `internal/rules/<lang>.go` |
| 3. plan | Reads a project's files: how to install, set up, run and test it, its port, the services it needs | `internal/plan/scan_<lang>.go` |
| 4. up | Starts its parts with `unbotch up` | `internal/up/` |
| 5. Score | A problem list and break cases, so progress is measured, not guessed | `docs/`, `break_test.go` |

The README's coverage table shows which pieces each language has today.

## 1. Detect

`LangOfExt` maps a file extension to a language, and `LangOfCmd` maps a command
(`python`, `cargo`, `mvn`...) to one. `Diagnose` in `internal/rules/diagnose.go` uses
that name to pick which rules to ask, in its `switch t.Lang`. A new language adds a line
to each, and its own case in the switch. Until then, the `default` case lets every
language's rules have a look.

## 2. Rules

[CONTRIBUTING](../CONTRIBUTING.md) walks through one rule from start to finish: the
real error text, a test that fails first, the rule, a test that a near miss stays
quiet, and its page on the site. A new language puts its rules in its own file,
`internal/rules/<lang>.go`, as one function per group of errors, added to the
language's case in `Diagnose`. Its test cases go in `more_rules_test.go`, with
`lang` set to the new name.

For errors that need only the right words, and nothing looked up on the machine, add a line to
the table in `internal/rules/morelangs.go` instead: the pattern, the cause and what to try.

Start with the errors a newcomer hits before their code even runs: the tool isn't
installed, the wrong version, a package not installed, a port taken, a service not
running. Those are where checking the machine helps most.

## 3. plan

`scanDir` in `internal/plan/scan.go` asks each scanner in turn about each folder. A
scanner is `func(root, dir string) ([]*Part, bool)`: it returns the parts it found, and
`true` when the folder is a library (something to build, but nothing to run).

Fill in the `Part` (in `internal/plan/plan.go`): `Install`, `Build`, `Test`, `Run`,
`Setup` (one-time steps like migrations, never run without asking), `Port`, and the
services it needs with `p.needFrom(service, why)`. Each guess is recorded with
`p.guess(key, why)`, saying which file it came from, because `unbotch plan` shows it.
`scan_python.go` is a good one to copy: it finds the package manager from the lockfile
(uv, Poetry, Pipenv, pip) and the framework from the dependencies.

Test it on real projects. `docs/scores/scan-scores.md` explains how plans are judged
against a project's README, on projects chosen before any scan.

## 4. up

`partKind` in `internal/up/languages.go` decides from the run command whether `unbotch up`
can start a part, and a part it doesn't know is skipped with a note. Adding a kind to `kindOf`
is the small part. The rest is what `up` does
before the run command for that kind:

- check the tool is installed (`upcheck.go`, where Node has its own check);
- decide when the install step can be skipped (`upsteps.go`, which looks for
  `node_modules`, or a Go build's state);
- for Python and the like, run inside the project's virtual environment.
  `usePython` and `makeVenv` in `languages.go` do that, and `getReady` is where a new
  language changes a command for this machine.

Tests for `up` live beside it in `internal/up/`. Many start real programs, so keep the
example projects tiny, like the ones in `testdata/`.

## 5. Score

[docs/problems.md](problems.md) is how the Node and Go numbers in the README were made:
100 common problems, each error text searched on GitHub issues, a random 70 worked on
and 30 held back, split with a fixed seed committed before any work. A new language
gets its own list made the same way, with its cases in `break_test.go`. Without it there
is no honest number to quote for that language.

Each problem it then fixes or explains gets its page on the site, from
`tools/errorpages/errors.py` (CONTRIBUTING step 6).

## And a try-it example

A tiny project broken on purpose, under `try-it/<lang>/`, so people can see it work in a
minute. `try-it/python` and `try-it/mern` show the size.
