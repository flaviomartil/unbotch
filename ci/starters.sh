#!/usr/bin/env bash
# The starters score, in CI only (the starters workflow): makes fresh projects with each
# framework's own starter command, as someone learning to code would, and runs plain unbotch -y
# in each, in a real terminal, answering y. "Runs" means the port the starter uses answers
# within 4 minutes; for a script, that it ends with 0. Nothing is installed first.
# Usage: ci/starters.sh UNBOTCH_BINARY OUT.md
set -u
U=$1
out=$2
work=${RUNNER_TEMP:-/tmp}/starters
logs=$work/logs
rm -rf "$work" && mkdir -p "$logs" && cd "$work" || exit 1
export UNBOTCH_CONFIG_DIR=$work/config npm_config_yes=true

starter() { # starter NAME COMMAND...: a fresh starter, without its packages installed
	name=$1
	shift
	(cd "$work" && "$@" > "$logs/$name.make.log" 2>&1 < /dev/null) || echo "$name: the starter command failed" >> "$logs/make-failed.txt"
	rm -rf "$work/$name/node_modules" "$work/$name/.git"
}
for t in react react-ts vue svelte vanilla; do starter "vite-$t" npm create vite@latest "vite-$t" -- --template "$t" --no-interactive; done
starter cra-app npx create-react-app cra-app
starter ng-app npx @angular/cli@latest new ng-app --defaults --skip-git --skip-install --ssr=false
starter next-app npx create-next-app@latest next-app --yes --skip-install --disable-git
starter nuxt-app npx nuxi@latest init nuxt-app --template minimal --packageManager npm --gitInit false --no-install
starter sveltekit-app npx sv@latest create sveltekit-app --template minimal --types ts --no-add-ons --no-install
starter astro-app npx create-astro@latest astro-app --template minimal --no-install --no-git --yes
starter rr-app npx create-react-router@latest rr-app --yes --no-install --no-git-init
starter spring-maven sh -c 'curl -fsS "https://start.spring.io/starter.zip?type=maven-project&dependencies=web&javaVersion=17" -o m.zip && mkdir spring-maven && cd spring-maven && unzip -q ../m.zip'
starter spring-gradle sh -c 'curl -fsS "https://start.spring.io/starter.zip?type=gradle-project&dependencies=web&javaVersion=17" -o g.zip && mkdir spring-gradle && cd spring-gradle && unzip -q ../g.zip'
starter django-app sh -c 'python3 -m venv /tmp/dj && /tmp/dj/bin/pip -q install django && /tmp/dj/bin/django-admin startproject mysite && mv mysite django-app'
starter go-web sh -c 'mkdir go-web && cd go-web && go mod init example.com/web && printf "%s\n" "package main" "" "import (" "	\"fmt\"" "	\"net/http\"" ")" "" "func main() {" "	http.HandleFunc(\"/\", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, \"hi\") })" "	http.ListenAndServe(\":8080\", nil)" "}" > main.go'
# Hand-made, as a tutorial's first page has them.
mkdir -p express-hello flask-hello fastapi-hello py-script plain-html
printf '%s\n' '{"name":"express-hello","version":"1.0.0","main":"index.js","dependencies":{"express":"^5.1.0"}}' > express-hello/package.json
printf '%s\n' "const express = require('express')" "const app = express()" "const port = 3000" "" "app.get('/', (req, res) => res.send('Hello World!'))" "" 'app.listen(port, () => console.log(`Example app listening on port ${port}`))' > express-hello/index.js
printf '%s\n' "from flask import Flask" "" "app = Flask(__name__)" "" '@app.route("/")' "def hello_world():" '    return "<p>Hello, World!</p>"' > flask-hello/app.py
echo flask > flask-hello/requirements.txt
printf '%s\n' "from fastapi import FastAPI" "" "app = FastAPI()" "" '@app.get("/")' "def read_root():" '    return {"Hello": "World"}' > fastapi-hello/main.py
echo 'fastapi[standard]' > fastapi-hello/requirements.txt
printf '%s\n' "from rich import print" 'print("[bold green]Hello![/bold green]")' > py-script/main.py
echo rich > py-script/requirements.txt
printf '%s\n' '<!DOCTYPE html><html><head><title>Hi</title></head><body><h1>Hi</h1><script src="script.js"></script></body></html>' > plain-html/index.html
echo 'console.log("hi")' > plain-html/script.js

try() { # try NAME PORT: unbotch -y in the starter; PORT "-" for a script that should end with 0
	name=$1 port=$2 res=""
	[ -d "$work/$name" ] || { echo "| $name | not made | the starter command failed |" >> "$out"; return; }
	cd "$work/$name" || return
	( while true; do echo y; sleep 1; done | timeout 300 script -qefc "$U -y" "$logs/$name.log" > /dev/null 2>&1 ) &
	pid=$!
	for _ in $(seq 1 240); do
		if [ "$port" != "-" ] && curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$port/"; then res="runs"; break; fi
		kill -0 $pid 2>/dev/null || break
		sleep 1
	done
	if [ -z "$res" ]; then
		code=$(grep -ao 'COMMAND_EXIT_CODE="[0-9]*' "$logs/$name.log" | grep -o '[0-9]*$')
		res="doesn't run (exit ${code:-?})"
		[ "$port" = "-" ] && [ "$code" = 0 ] && res="runs"
		[ "$name" = plain-html ] && grep -aq "web page" "$logs/$name.log" && res="right: a page to open, nothing to start"
	fi
	said=$(tr -d '\r' < "$logs/$name.log" | sed 's/\x1b\[[0-9;]*[mGK]//g' | grep -ao 'Why it failed: .*\|^Fixing: .*\|^unbotch: .*' | head -2 | tr '\n' ' ' | sed 's/|/\\|/g')
	echo "| $name | $res | $said |" | tee -a "$out"
	cd "$work" || return
	pkill -INT -f "^$U -y"; sleep 3; pkill -KILL -f "^$U" 2>/dev/null
	fuser -k "$port/tcp" > /dev/null 2>&1 || true
	sleep 1
}
printf '| starter | plain unbotch -y | what it said |\n|---|---|---|\n' > "$out"
while read -r name port; do try "$name" "$port"; done <<'L'
vite-react 5173
vite-react-ts 5173
vite-vue 5173
vite-svelte 5173
vite-vanilla 5173
cra-app 3000
ng-app 4200
next-app 3000
nuxt-app 3000
sveltekit-app 5173
astro-app 4321
rr-app 5173
plain-html -
express-hello 3000
flask-hello 5000
fastapi-hello 8000
django-app 8000
py-script -
go-web 8080
spring-maven 8080
spring-gradle 8080
L
echo "runs, or right that there's nothing to start: $(grep -c '| runs |\|| right' "$out") of $(($(wc -l < "$out") - 2))" | tee -a "$out"
