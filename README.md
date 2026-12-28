# unbotch

Runs a project you just cloned. When it breaks, unbotch checks your machine, tells you why
in one line and fixes the setup. No LLM inside, nothing sent anywhere.

![unbotch up on a project with no .env: it offers to create one, installs both parts, starts the server, then the client](docs/demo.gif)

**[Website](https://pritam-ago.github.io/unbotch/)** · ![tests](https://github.com/pritam-ago/unbotch/actions/workflows/test.yml/badge.svg) · [![release](https://img.shields.io/github/v/release/pritam-ago/unbotch)](https://github.com/pritam-ago/unbotch/releases/latest)

When something breaks, it checks before it says why. Here another program holds the port
(real output, Windows):

    > unbotch node server.js
    Error: listen EADDRINUSE: address already in use 127.0.0.1:8000

    Why it failed: port 8000 is already in use
      checked  python.exe (PID 10640) is listening on it
      checked  your code reads the PORT variable (server.js:3)
      try      if you don't need it: taskkill /PID 10640 /F
    Fix: run on port 8001 instead
    Apply it and run again? [y/N] y

    Fixing: run on port 8001 instead
    > [PORT=8001] node server.js
    listening on 8001

## Try it in a minute

Install it on macOS or Linux with [Homebrew](https://brew.sh) or one line of shell
([Windows](#install) uses Scoop):

    brew install pritam-ago/tap/unbotch
    # or
    curl -fsSL https://raw.githubusercontent.com/pritam-ago/unbotch/main/install.sh | sh

Then run it on a project that's broken on purpose:

    git clone --depth 1 https://github.com/pritam-ago/unbotch
    cd unbotch/try-it/mern
    unbotch up

That one is an Express API and a Vite app with the `.env` missing and nothing installed.
[try-it](try-it/README.md) has a Python one too, and how to try a busy port.

## Why not just ask an AI?

For an error nobody has written a rule for, an AI agent will often do better. For the
everyday setup failures, unbotch is the quicker, safer first step:

| | unbotch | Pasting the error into a chatbot | An AI coding agent |
| --- | --- | --- | --- |
| Looks at your machine | Yes: who holds the port, which Python ran, what's installed | No, it guesses from the text | Yes, by running commands |
| Speed | Milliseconds, offline | Seconds, plus copy and paste | Tens of seconds |
| Your code leaves your machine | Never | Yes | Yes |
| Same error, same answer | Yes: rules, each with a test | Not always | Not always |
| Changes your code | Never | Suggests changes | Yes |

## What a run looks like

A folder with an Express `server/` and a Vite `client/`, no config, first run
(real output, Windows):

    > unbotch up
    unbotch up will run these commands (from a scan of this folder (there's no RUN.md), new or changed since you last said yes):
      client     install  npm install
      client     run      npm run dev
      server     install  npm install
      server     run      npm start
    Run them? [y/N] y
    client     wait     for server
    server     run      npm start
    server | api listening on 4000
    server     ready    http://localhost:4000
    client     run      npm run dev
    client |   VITE v5.4.21  ready in 362 ms
    client     ready    http://localhost:5173

    unbotch up: stopping every part
    unbotch up: everything stopped

The client waits: `vite.config.js` points at the server's port.

Some output is cut from the demos.

## Install

**Windows, with [Scoop](https://scoop.sh)** (the easiest way; it puts unbotch on your PATH and
checks the download's checksum):

    scoop bucket add unbotch https://github.com/pritam-ago/scoop-unbotch
    scoop install unbotch/unbotch

**macOS or Linux, with [Homebrew](https://brew.sh):**

    brew install pritam-ago/tap/unbotch

**macOS or Linux, without Homebrew** (installs to `~/.local/bin` after checking the download's
checksum; add `-s -- --global` after `sh` for `/usr/local/bin`):

    curl -fsSL https://raw.githubusercontent.com/pritam-ago/unbotch/main/install.sh | sh

To check `install.sh` itself before running it, download it and `SHA256SUMS` from the
latest release, verify the checksum, then run it:

    curl -fsSLO https://github.com/pritam-ago/unbotch/releases/latest/download/install.sh
    curl -fsSLO https://github.com/pritam-ago/unbotch/releases/latest/download/SHA256SUMS
    sha256sum -c --ignore-missing SHA256SUMS
    sh install.sh

On macOS, where `sha256sum` is usually not installed, check the hash with
`shasum -a 256 install.sh` and compare it with the `install.sh` line in `SHA256SUMS`.

Or, on any system, no Go needed, pick the file for your computer:

| Your computer | Download |
| --- | --- |
| Windows (most PCs, Intel or AMD) | [windows-amd64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-windows-amd64.zip) |
| Windows on ARM (Snapdragon) | [windows-arm64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-windows-arm64.zip) |
| Mac with Apple chip (M1 or newer) | [darwin-arm64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-darwin-arm64.tar.gz) |
| Mac with Intel | [darwin-amd64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-darwin-amd64.tar.gz) |
| Linux (most PCs) | [linux-amd64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-linux-amd64.tar.gz) |
| Linux on ARM | [linux-arm64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-linux-arm64.tar.gz) |

It's a terminal tool, so don't double-click it: unpack it, open a terminal in
that folder and run `.\unbotch -v` (Windows) or `./unbotch -v`. The file isn't
signed, so Windows may warn you and macOS may block it. The
[website](https://pritam-ago.github.io/unbotch/#install) has the steps for each
system, and how to put it on your PATH.

To check a binary download by hand, compare its hash with the line in the
release's `SHA256SUMS`: run `sha256sum <file>` on Linux, `shasum -a 256 <file>`
on macOS, or `Get-FileHash <file> -Algorithm SHA256` in PowerShell on Windows.

Or with Go 1.22+:

    go install github.com/pritam-ago/unbotch@latest

Status: early. The latest release is 0.6.0: [release notes and checksums](https://github.com/pritam-ago/unbotch/releases/latest).

## Main commands

    unbotch [file or command]   run it; if it fails, diagnose, fix, run again
    unbotch up [part]           start every Node and Go part of a project, in order
    unbotch plan                how to run this project, worked out from its files
    unbotch init                write that plan as RUN.md
    unbotch report app.py       write unbotch-report.md to share, secrets removed

`-y` applies safe fixes without asking; `-n` only diagnoses.

## What it fixes

Packages declared but not installed, a `.env` nothing loaded, a busy port, the
wrong Python, missing linker flags, steps like `npm rebuild`. For Python,
JavaScript, TypeScript, Go, Java, C, C++ and basic Rust.

## What it explains

Crashes in your code, with the exact line, and setup problems it can't safely
fix, like a wrong database password or Docker not running. When no rule knows
an error, it shows the first error line, and what changed since the program last
worked (packages, tool versions, .env names, commits), as facts, not a guess.

How often is it right? On [100 common setup problems](docs/problems.md), broken
on purpose: of 62 it worked on, it fixed or explained 51, and was wrong once. Of
28 it never saw, it fixed or explained only 10, and was wrong 3 times.

## What it can't do

- Start a service without asking. `unbotch up`
  offers to start what a project needs: with the project's compose file, or a
  new container for MongoDB, PostgreSQL, MySQL or Redis. The question names
  everything that will start, including what those depend on. Ctrl+C at any
  moment, even while they start, stops what it started.
- Replace or remove a container or volume. A container that exists but can't
  work as it is, like one on another port, is left alone, and unbotch says what
  you can do. A command it suggests that could replace one carries a warning
  saying what would be lost. When it ends, it stops what it started and nothing
  else.
- Run parts that aren't Node or Go with `unbotch up`.
- Always read a project right: on 30 public projects it had never seen, its plan
  was fully right for 13.
- Notice a wrong answer, or recognise every error. It never edits your code.

## How it works

No LLM inside: plain rules, each with a test, then a check on your machine.
Nothing is sent anywhere. It installs packages your project already lists, and
asks before installing anything else.

## Did it help?

If unbotch got a project of yours running, a star on this repo helps other developers find
it. If it missed your error, [open an issue](https://github.com/pritam-ago/unbotch/issues/new/choose)
with the error text, and it can become a rule.

## Links

- [Reference](docs/reference.md): everything in detail
- [How it works](docs/how-it-works.md): a tour of the code
- [Scores](docs/scores/README.md): 30 plans and three runs on real projects, judged
- [Problems](docs/problems.md): 100 common setup problems, and what unbotch does
- [Contributing](CONTRIBUTING.md): adding a rule
- License: MIT
