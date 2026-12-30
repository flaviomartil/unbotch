package rules

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Each error text was printed on 2026-12-30 by the tool named, on a small project made for it or
// in a public project. Paths are shortened. vitest 5.1, jest, mocha, Node 22, pytest 9.2,
// TypeScript 7.1, Vite 8.4, webpack 5.114, esbuild, envalid, zod 4, joi, pydantic-settings, mypy.
var saysCases = []ruleCase{
	{name: "vitest", lang: "node", out: " ❯ t/a.test.js (2 tests | 1 failed) 10ms\n   × adds 8ms\n\n FAIL  t/a.test.js > adds\nAssertionError: expected 2 to be 3 // Object.is equality\n\n- 3\n+ 2\n\n ❯ t/a.test.js:1:94\n\n Test Files  1 failed (1)\n      Tests  1 failed | 1 passed (2)\n",
		want: "1 of 2 tests failed: t/a.test.js > adds"},
	{name: "vitest, nothing found", lang: "node", out: "\n RUN  v5.1.2 /app\n\nNo test files found, exiting with code 1\n\nfilter: nothere\ninclude: **/*.{test,spec}.?(c|m)[jt]s?(x)\n", want: "vitest found no test files"},
	{name: "jest", lang: "node", out: "FAIL t/j.spec.cjs\n  ● cart › adds\n\n    expect(received).toBe(expected) // Object.is equality\n\n    Expected: 3\n    Received: 2\n\n      at Object.<anonymous> (t/j.spec.cjs:1:51)\n\nTest Suites: 1 failed, 1 total\nTests:       1 failed, 1 total\nSnapshots:   0 total\n",
		want: "1 of 1 tests failed: cart › adds"},
	{name: "jest, nothing found", lang: "node", out: "No tests found, exiting with code 1\nRun with `--passWithNoTests` to exit with code 0\nIn /app/src\n  185 files checked.\n  testMatch:  - 0 matches\n  testRegex: .*\\.spec\\.ts$ - 0 matches\nPattern:  - 0 matches\n", want: "--passWithNoTests"},
	{name: "mocha", lang: "node", out: "  cart\n    1) adds\n\n\n  0 passing (3ms)\n  1 failing\n\n  1) cart\n       adds:\n\n      AssertionError [ERR_ASSERTION]: Expected values to be strictly equal:\n\n2 !== 3\n\n      at Context.<anonymous> (t/m.cjs:1:65)\n", want: "1 of 1 tests failed: cart adds"},
	{name: "node --test", lang: "node", out: "TAP version 13\n# Subtest: adds\nnot ok 1 - adds\n  ---\n  location: '/app/t/n.mjs:1:50'\n  failureType: 'testCodeFailure'\n  ...\n1..1\n# tests 1\n# suites 0\n# pass 0\n# fail 1\n", want: "1 of 1 tests failed: adds"},
	{name: "pytest", lang: "python", out: "    def test_add():\n>       assert 1+1==3\nE       assert (1 + 1) == 3\n\ntest_a.py:2: AssertionError\n=========================== short test summary info ============================\nFAILED test_a.py::test_add - assert (1 + 1) == 3\n============================== 1 failed in 0.03s ===============================\n",
		want: "1 of 1 tests failed: test_a.py::test_add - assert (1 + 1) == 3"},
	{name: "pytest, no fixture", lang: "python", out: "___________________________ ERROR at setup of test_c ___________________________\nfile /app/test_c.py, line 1\n  def test_c(db): pass\nE       fixture 'db' not found\n>       available fixtures: cache, capfd\n\n/app/test_c.py:1\n=========================== short test summary info ============================\nERROR test_c.py::test_c\n=============================== 1 error in 0.02s ===============================\n",
		want: "pytest-django brings"},
	{name: "pytest, no such file", lang: "python", out: "collected 0 items\n\n============================ no tests ran in 0.01s =============================\nERROR: file or directory not found: nothere.py\n\n", want: "there's no nothere.py here"},
	{name: "pytest, nothing found", lang: "python", out: "collected 0 items\n\n============================ no tests ran in 0.02s =============================\n", want: "pytest found no tests"},
	{name: "unittest", lang: "python", out: "F\n======================================================================\nFAIL: test_x (__main__.T.test_x)\n----------------------------------------------------------------------\nTraceback (most recent call last):\n  File \"/app/u.py\", line 3, in test_x\n    def test_x(self): self.assertEqual(1,2)\nAssertionError: 1 != 2\n\n----------------------------------------------------------------------\nRan 1 test in 0.001s\n\nFAILED (failures=1)\n", want: "1 of 1 tests failed: test_x (__main__.T.test_x)"},
	{name: "go test", lang: "go", out: "--- FAIL: TestAdd (0.00s)\n    a_test.go:3: got 2\nFAIL\nFAIL\tx\t0.003s\nFAIL\n", want: "1 test failed: TestAdd"},

	{name: "tsc", lang: "node", out: "src/a.ts(2,7): error TS2322: Type 'string' is not assignable to type 'number'.\nsrc/a.ts(2,58): error TS2304: Cannot find name 'foo'.\n", want: "TypeScript found 2 errors. The first: Type 'string' is not assignable to type 'number'"},
	{name: "tsc, pretty", lang: "node", out: "src/a.ts:2:58 - error TS2304: Cannot find name 'foo'.\n\n2 console.log(foo)\n              ~~~\n\nFound 1 error in src/a.ts:2\n", want: "TypeScript found an error: Cannot find name 'foo'"},
	{name: "tsc, no node types", lang: "node", out: "pages/index/+data.ts(17,31): error TS2591: Cannot find name 'process'. Do you need to install type definitions for node? Try `npm i --save-dev @types/node` and then add 'node' to the types field in your tsconfig.\n", want: "npm install --save-dev @types/node", files: map[string]string{"package.json": `{}`}},
	{name: "tsc, types too old", lang: "node", out: "node_modules/pg-protocol/dist/serializer.d.ts(34,18): error TS2315: Type 'Buffer' is not generic.\nnode_modules/pg-protocol/dist/serializer.d.ts(35,17): error TS2315: Type 'Buffer' is not generic.\n", want: "@types/node here is older than pg-protocol's types need", files: map[string]string{"package.json": `{}`}},
	{name: "tsc, error in a package", lang: "node", out: "node_modules/foo/index.d.ts(3,1): error TS2300: Duplicate identifier 'A'.\n", want: "skipLibCheck"},
	{name: "tsc, package not installed", lang: "node", out: "src/a.ts(1,39): error TS2307: Cannot find module 'nolib' or its corresponding type declarations.\n", want: "nolib isn't in package.json", files: map[string]string{"package.json": `{}`}},
	{name: "tsc, file not there", lang: "node", out: "src/a.ts(1,15): error TS2307: Cannot find module './nope' or its corresponding type declarations.\n", want: "the closest file there is note.ts", files: map[string]string{"src/note.ts": ""}},
	{name: "mypy", lang: "python", out: "m.py:1: error: Incompatible types in assignment (expression has type \"str\", variable has type \"int\")  [assignment]\nFound 1 error in 1 file (checked 1 source file)\n", want: "mypy found an error: Incompatible types in assignment"},

	{name: "webpack, no package", lang: "node", out: "ERROR[ERR_WEBPACK_MODULE_NOT_FOUND] in ./src/m.js 1:0-22\nModule not found: Error: Can't resolve 'nolib' in '/app/src'\n\nwebpack 5.114.5 compiled with 1 error in 43 ms\n", want: "nolib isn't in package.json", files: map[string]string{"package.json": `{}`}},
	{name: "webpack, optional package", lang: "node", out: "Module not found: Error: Can't resolve '@formio/nextgen/util' in '/app/src/vm/entries'\n", want: "@formio/nextgen is in package.json", files: map[string]string{"package.json": `{"optionalDependencies":{"@formio/nextgen":"^1.0.0"}}`, "node_modules/x/package.json": "{}"}},
	{name: "vite 8, no file", lang: "node", out: "✗ Build failed in 54ms\nerror during build:\n  Build failed with 1 error:\n  \n  [UNRESOLVED_IMPORT] Could not resolve './nofile' in src/m.js\n     ╭─[ src/m.js:1:38 ]\n", want: "src/m.js imports ./nofile, and there's no such file"},
	{name: "esbuild", lang: "node", out: "✘ [ERROR] Could not resolve \"nolib\"\n\n    src/m.js:1:14:\n      1 │ import x from 'nolib'\n        ╵               ~~~~~~~\n\n1 error\n", want: "nolib isn't in package.json", files: map[string]string{"package.json": `{}`}},

	{name: "envalid", lang: "node", out: "================================\n Missing environment variables:\n    API_KEY: undefined\n    PORT: undefined\n================================\n\n Exiting with error code 1\n", want: "2 settings the app needs aren't set: API_KEY, PORT"},
	{name: "t3 env", lang: "node", out: "❌ Invalid environment variables: [\n  {\n    expected: 'string',\n    code: 'invalid_type',\n    path: [ 'API_KEY' ],\n    message: 'Invalid input: expected string, received undefined'\n  },\n  {\n    expected: 'string',\n    code: 'invalid_type',\n    path: [ 'DATABASE_URL' ],\n    message: 'Invalid input: expected string, received undefined'\n  }\n]\n/app/node_modules/@t3-oss/env-core/dist/index.js:32\n\t\tthrow new Error(\"Invalid environment variables\");\n\nError: Invalid environment variables\n", want: "2 settings the app needs aren't set: API_KEY, DATABASE_URL"},
	{name: "zod", lang: "node", out: "ZodError: [\n  {\n    \"expected\": \"string\",\n    \"code\": \"invalid_type\",\n    \"path\": [\n      \"API_KEY\"\n    ],\n    \"message\": \"Invalid input: expected string, received undefined\"\n  }\n]\n", want: "the setting API_KEY, which the app needs, isn't set"},
	{name: "joi", lang: "node", out: "Error: Config validation error: \"DATABASE_URL\" is required\n    at file:///app/4.mjs:1:109\n", want: "DATABASE_URL"},
	{name: "class-validator", lang: "node", out: "Error: An instance of EnvironmentVariablesValidator has failed the validation:\n - property DATABASE_TYPE has failed the following constraints: isString \n,An instance of EnvironmentVariablesValidator has failed the validation:\n - property DATABASE_HOST has failed the following constraints: isString \n", want: "2 settings the app needs aren't set: DATABASE_TYPE, DATABASE_HOST"},
	{name: "pydantic settings", lang: "python", out: "pydantic_core._pydantic_core.ValidationError: 2 validation errors for Settings\napi_key\n  Field required [type=missing, input_value={}, input_type=dict]\n    For further information visit https://errors.pydantic.dev/2.14/v/missing\ndatabase_url\n  Field required [type=missing, input_value={}, input_type=dict]\n", want: "API_KEY, DATABASE_URL"},
	{name: "go config", lang: "go", out: "time=2026-12-30T07:36:46.609Z level=ERROR msg=\"failed to load config\" error=\"DEVPUSH_BASE_URL is required\"\nexit status 1\n", want: "DEVPUSH_BASE_URL"},

	{name: "yarn, dead registry", lang: "node", out: "[2/4] Fetching packages...\nerror Error: certificate has expired\n    at TLSSocket.onConnectSecure (node:internal/tls/wrap:1879:34)\n", want: "registry.npm.taobao.org closed", files: map[string]string{"yarn.lock": "a@1:\n  resolved \"https://registry.npm.taobao.org/a/download/a-1.0.0.tgz#1\"\n"}},
	{name: "a script that runs itself", lang: "node", out: "> server@0.0.1 test\n> npm test\n\n> server@0.0.1 test\n> npm test\n\n> server@0.0.1 test\n> npm test\n\nerror Command failed with exit code 249.\n", want: "the test script runs itself"},
	{name: "only pnpm, own words", lang: "node", out: "Error: This repo must be installed with pnpm.\nRun: corepack enable && pnpm install\nnpm error code 1\n", want: "made for pnpm", fix: "?"},
	{name: "old mongo driver", lang: "node", out: "MongoDB connection error: MongoError: failed to connect to server [127.0.0.1:9] on first connect [Error [MongoError]: connection 0 to 127.0.0.1:9 timed out\n", want: "can't reach its database"},
}

func TestSays(t *testing.T) {
	for _, c := range saysCases {
		dir := testkit.Setup(t, map[string]string{"README.md": ""})
		if c.files != nil {
			dir = testkit.Setup(t, c.files)
		}
		testkit.InDir(t, dir)
		cmd := map[string][]string{"node": {"npm", "test"}, "python": {"pytest"}, "go": {"go", "test"}}[c.lang]
		d := Diagnose(&Target{Lang: c.lang, Cmd: cmd}, &Result{Exit: 1, Out: c.out})
		text := d.Cause + "\n" + strings.Join(append(d.Checks, d.Advice...), "\n")
		for _, f := range d.Fixes {
			text += "\n" + f.Desc
		}
		if !strings.Contains(text, c.want) {
			t.Errorf("%s: want %q in:\n%s\n", c.name, c.want, text)
		}
	}
}

// A test that fails because a package is missing is about the package, not the test.
func TestCauseBeatsTestFailure(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"requirements.txt": "loguru\n"}))
	d := Diagnose(&Target{Lang: "python", Cmd: []string{"pytest"}}, &Result{Exit: 1, Out: "module/app.py:15: in <module>\n    from loguru import logger\nE   ModuleNotFoundError: No module named 'loguru'\n=========================== short test summary info ============================\nERROR tests/module/test_app.py\n!!!!!!!!!!!!!!!!!!!!!!!!!! stopping after 1 failures !!!!!!!!!!!!!!!!!!!!!!!!!!!\n=============================== 1 error in 0.09s ===============================\n"})
	if !strings.Contains(d.Cause, "loguru") || len(d.Fixes) == 0 {
		t.Errorf("%+v", d)
	}
}

// Vite prints JavaScript's SyntaxError without Node's version line: it was called Python's.
func TestJSSyntaxErrorIsNotPython(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{}`}))
	out := "failed to load config from /app/vite.config.ts\nerror during build:\n  SyntaxError: Unexpected identifier 'signal'\n      at compileSourceTextModule (node:internal/modules/esm/utils:346:16)\n      at ModuleLoader.moduleStrategy (node:internal/modules/esm/translators:110:18)\n"
	for _, lang := range []string{"", "node"} {
		d := Diagnose(&Target{Lang: lang, Cmd: []string{"npm", "run", "build"}}, &Result{Exit: 1, Out: out})
		if strings.Contains(d.Cause, "Python") || !strings.Contains(d.Cause, "Unexpected identifier 'signal'") {
			t.Errorf("lang %q: %+v", lang, d)
		}
	}
}

// uv and Poetry are offered too, when something here can install them.
func TestMissingUvOffered(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"uv.lock": ""}))
	onlyTools(t, "pipx")
	d := Diagnose(&Target{Lang: "python", Cmd: []string{"uv", "sync"}}, &Result{Exit: 127, StartErr: exec.ErrNotFound})
	if len(d.Fixes) != 1 || !strings.Contains(d.Fixes[0].Desc, "pipx install uv") || d.Fixes[0].Auto() {
		t.Errorf("%+v", d)
	}
}
