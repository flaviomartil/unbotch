# Starters: projects just made, run the way a beginner would

Projects made with each framework's own starter command (or, for Express, Flask, FastAPI and a
Python script, the code on their first tutorial page), then run with a plain `unbotch -y` in a
real terminal, answering yes, with nothing installed first. **Runs** means the port the starter
uses answers within 4 minutes; for a script, that it ends with 0.

This set is *seen*: the fixes in #134 and #135 were made for it, so its "after" flatters
unbotch. Its use from now on is as a check that starters keep working as they change: run the
`starters` workflow (Actions, manual), which makes them fresh with `ci/starters.sh`, and add its
table below with the date.

## 2026-12-29, Linux, Node 22.24, Python 3.13, Go 1.27, Java 21

Before is v0.7.0 plus main at #132; after is #134 and #135.

| Starter | Made with | Plan right? before / after | Runs? before / after |
|---|---|---|---|
| Vite react, react-ts, vue, svelte, vanilla (5) | `npm create vite@latest -- --template X` | yes / yes | no: "vite isn't installed", explained only / yes |
| Create React App | `npx create-react-app` (node_modules taken out) | yes / yes | no, same / yes |
| Angular 22 | `ng new --defaults --skip-install` | yes / yes | no, same / yes |
| Next.js 16 | `create-next-app --yes --skip-install` | yes / yes | no, same / yes |
| Nuxt 4 | `nuxi init --template minimal --no-install` | yes / yes | no, same / yes |
| SvelteKit | `sv create --template minimal --no-install` | yes / yes | no, same / yes |
| Astro 7 (minimal, hand-copied: its template download is blocked here) | | no port / yes (4321) | no, same / yes |
| React Router 8 | `create-react-router --no-install` | extra build step / yes | no, same / yes |
| Plain HTML + JS | by hand | nothing / "open index.html" | "I can't tell how to run this folder" / says how to open or serve it |
| Express hello world (no start script) | its docs | nothing found / yes (`node index.js`, 3000) | yes / yes |
| Flask quickstart (no `app.run`) | its docs | yes / yes | no: `python app.py` ended at once, and unbotch said "Working" / yes |
| Flask with `app.run()` | its docs | yes / yes | yes / yes |
| FastAPI first steps | its docs | yes / yes | no, as Flask / yes |
| Django | `django-admin startproject` | no install step (nothing lists Django) / same | yes, after asking to pip install django / same |
| Python script + requirements.txt, no `__main__` | by hand | nothing found / yes | yes / yes |
| Go hello world, Go web server | `go mod init` | yes / yes | yes / yes |
| Spring Boot, Maven | Initializr's files, by hand (start.spring.io is blocked here) | yes / yes | yes / yes |
| Spring Boot, Gradle | as Maven | yes / yes | no: `gradle run`, "I don't recognise this error" / no: it starts with bootRun, and explains that build.gradle's toolchain asks for Java 17, which isn't installed |

**Score:** before, 7 of 23 ran and 2 more were said to work but didn't. After, 21 of 23 run, the
web page gets how to open it, and Spring Boot with Gradle is explained (it needs Java 17).
Plans: 18 of 23 right before, 22 of 23 after (Django has no file that lists Django).

`unbotch up` was also tried on Angular, Next.js and Express after: all three run (Angular's test
step passed first).

## Beginners' mistakes, on these starters

| Mistake | Before | After |
|---|---|---|
| Packages not installed yet (every Node starter) | explained only, on Linux and macOS | installs them (it already did on Windows) |
| Node too old (Node 18, Vite 8) | repeated the crash: `... does not provide an export named 'styleText'` | "this Node is too old for vite: it needs Node ^20.19.0 \|\| >=22.12.0", and the version to install |
| No .env (.env.example has the key) | offers to create .env, then says which value to fill in | same (with --learn, a line on what an environment variable is) |
| Port taken, Express 5 hello world | nothing: Express 5 prints "listening" and quits | names the program holding the port its code uses |
| Package name typo in package.json (`expresss`) | offered `npm add express`, which failed on the typo | names the typo and the line to fix |
| Package name typo in requirements.txt (`flsk`) | offers to pip install flask (asks), which works | same: the typo in requirements.txt isn't named |
| Import typo (`import reqeusts`) | offers to pip install reqeusts (asks), which fails | same |
| Packages in .venv, run with the system Python | runs with .venv, fixed | same (with --learn, a line on what a virtual environment is) |
| Run from the folder above the project | "I can't tell how to run this folder"; with `npm run dev`, "change the path in your code" | "frontend/ has a project: cd frontend" |
| Command typo (`nmp`, `pyhton`) | "isn't installed, or isn't on your PATH" | "npm is installed: a typo?", with a fix to run it |
| Windows PATH problems | not tried: these runs were on Linux | |
