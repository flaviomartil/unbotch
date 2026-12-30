# Security

## Reporting a problem

Please don't open a public issue for a security problem. Report it privately instead:
on this repository's **Security** tab, choose **Report a vulnerability**
([direct link](https://github.com/pritam-ago/unbotch/security/advisories/new)). If you
can't use that, email pritamsocrates@gmail.com. You'll get an answer as soon as possible.

Say which version (`unbotch -v`) and system you used, and how to make it happen.

Things worth reporting, for example:
- unbotch running, installing or stopping something it shouldn't, or without asking when
  it should ask;
- `unbotch report` leaving a secret in the report;
- `unbotch up` running a RUN.md that changed without asking again;
- `install.sh` or a release download that could be swapped or tampered with.

## Checking a download

Each release has a `SHA256SUMS` file, and `install.sh` checks it. That catches a broken
download, but not a tampered release, since the checksums are in the same release.
Signing the releases is planned in [#81](https://github.com/pritam-ago/unbotch/issues/81).

## Supported versions

Only the latest release gets fixes.
