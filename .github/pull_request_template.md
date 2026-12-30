## What this changes

<!-- One or two sentences. For a new rule: the error, and what unbotch now says or does. -->

## For a new or changed rule

- [ ] The test has real error text, from: <!-- tool and version -->
- [ ] I saw the test fail before writing the rule
- [ ] Output it shouldn't react to stays quiet (a test or an existing case covers it)
- [ ] A fix marked `Safe` changes only this run
- [ ] If it changes what a problem in docs/problems.md scores: its entry in `tools/errorpages/errors.py`, and `python3 tools/errorpages/build.py .` run

## Checks

- [ ] `gofmt -l .` prints nothing
- [ ] `go vet ./...` and `go test ./...` pass

Closes #<!-- issue number, if there is one. Bigger change? Link the issue where it was agreed. -->
