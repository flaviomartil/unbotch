package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// More errors from public projects on 2026-12-30: 113 finished of the 199 run in the real-projects
// workflow. Texts for Node's newer functions are Node 22's own.
var realBuildCases2 = []ruleCase{
	{name: "maven sibling, could not be resolved", lang: "java", out: "[ERROR] Failed to execute goal on project rider-junit5: Could not resolve dependencies for project com.github.database-rider:rider-junit5:jar:1.44.1-SNAPSHOT: The following artifacts could not be resolved: com.github.database-rider:rider-core:jar:1.44.1-SNAPSHOT (absent): com.github.database-rider:rider-core:jar:1.44.1-SNAPSHOT was not found in https://oss.sonatype.org/content/repositories/snapshots during a previous attempt.\n",
		want: "rider-core is another module of this project", fix: "install -DskipTests", files: map[string]string{"pom.xml": strings.ReplaceAll(parentPom, "framework", "rider-core"), "rider-core/pom.xml": "<project><artifactId>rider-core</artifactId></project>"}},
	{name: "maven sibling, failed to collect", lang: "java", out: "[ERROR] Failed to execute goal on project certmanager-annotations: Could not resolve dependencies for project io.dekorate:certmanager-annotations:jar:999-SNAPSHOT: Failed to collect dependencies at io.dekorate:dekorate-core:jar:999-SNAPSHOT: Failed to read artifact descriptor for io.dekorate:dekorate-core:jar:999-SNAPSHOT: Could not transfer artifact io.dekorate:dekorate-core:pom:999-SNAPSHOT from/to gradle (https://repo.gradle.org/gradle/libs-releases-local/): transfer failed for https://repo.gradle.org/gradle/libs-releases-local/io/dekorate/dekorate-core/999-SNAPSHOT/dekorate-core-999-SNAPSHOT.pom, status: 409 Conflict -> [Help 1]\n",
		want: "dekorate-core is another module of this project", fix: "install -DskipTests", files: map[string]string{"pom.xml": strings.ReplaceAll(parentPom, "framework", "core"), "core/pom.xml": "<project><artifactId>dekorate-core</artifactId></project>"}},
	{name: "headless", lang: "java", out: "Exception in thread \"main\" java.awt.HeadlessException: \nNo X11 DISPLAY variable was set,\nor no headful library support was found,\nbut this program performed an operation which requires it,\n\tat java.desktop/java.awt.GraphicsEnvironment.checkHeadless(GraphicsEnvironment.java:165)\n",
		want: "opens a window"},
	{name: "wpf off windows", lang: "dotnet", out: "You must install or update .NET to run this application.\n\nApp: /home/runner/work/_temp/project/artifacts/bin/OpenIddict.Sandbox.Wpf.Client/debug_net11.0-windows10.0.17763/OpenIddict.Sandbox.Wpf.Client\nArchitecture: x64\nFramework: 'Microsoft.WindowsDesktop.App', version '11.0.0' (x64)\n.NET location: /usr/share/dotnet\n",
		want: "WPF or Windows Forms"},
	{name: "project frameworks don't fit", lang: "dotnet", out: "/src/MatBlazor.Demo.App/MatBlazor.Demo.App.csproj : error NU1201: Project MatBlazor.Demo is not compatible with netstandard2.0 (.NETStandard,Version=v2.0). Project MatBlazor.Demo supports: net6.0 (.NETCoreApp,Version=v6.0) [/src/MatBlazor.sln]\n",
		want: "MatBlazor.Demo is built for net6.0"},
	{name: "analyzer not built", lang: "dotnet", out: "CSC : error CS0006: Metadata file '/home/runner/work/_temp/project/artifacts/bin/OpenIddict.Client.WebIntegration.Generators/debug/OpenIddict.Client.WebIntegration.Generators.dll' could not be found [/src/OpenIddict.Client.WebIntegration.csproj]\n",
		want: "OpenIddict.Client.WebIntegration.Generators.dll"},
	{name: "program python starts isn't here", lang: "python", out: "    self.process = subprocess.Popen(['uvicorn', 'app:app'])\n  File \"/usr/lib/python3.14/subprocess.py\", line 1039, in __init__\n    self._execute_child(args, executable, preexec_fn, close_fds,\n  File \"/usr/lib/python3.14/subprocess.py\", line 1991, in _execute_child\n    raise child_exception_type(errno_num, err_msg, err_filename)\nFileNotFoundError: [Errno 2] No such file or directory: 'uvicorn'\n",
		want: "tried to start uvicorn, which isn't installed"},
	{name: "a cli that wants a command", lang: "rust", out: "    Finished `dev` profile [unoptimized + debuginfo] target(s) in 0.04s\n     Running `target/debug/rinf`\nCLI tool for building apps using Rust in Flutter\n\nUsage: rinf <COMMAND>\n\nCommands:\n  gen       Generate Dart code from Rust structs with attributes\n  wasm      Build the WebAssembly module for the web\n  help      Print this message or the help of the given subcommand(s)\n\nOptions:\n  -h, --help  Print help\n",
		want: "rinf is a command line tool, and it wants a command: gen, wasm"},
	{name: "arguments clap wants", lang: "rust", out: "error: the following required arguments were not provided:\n  <INPUT>\n\nUsage: conv <INPUT>\n\nFor more information, try '--help'.\n", want: "it wants arguments that weren't given: <INPUT>"},
	{name: "arguments argparse wants", lang: "python", out: "usage: train.py [-h] --data DATA [--epochs EPOCHS]\ntrain.py: error: the following arguments are required: --data\n", want: "it wants arguments that weren't given: --data"},
	{name: "cargo run, which program", lang: "rust", out: "error: `cargo run` could not determine which binary to run. Use the `--bin` option to specify a binary, or the `default-run` manifest key.\navailable binaries: api, seed\n",
		want: "cargo run --bin api"},
	{name: "a program behind a feature", lang: "rust", out: "error: target `uniffi-bindgen` in package `aliasvault-core` requires the features: `uniffi-cli`\nConsider enabling them by passing, e.g., `--features=\"uniffi-cli\"`\n",
		want: "--features uniffi-cli"},
	{name: "protoc for a crate", lang: "rust", out: "error: failed to run custom build command for `synctv-media-providers v1.0.19 (/p/synctv-media-providers)`\n\nCaused by:\n  process didn't exit successfully: `/p/target/debug/build/x/build_script_build` (exit status: 1)\n  --- stderr\n  Error: Custom { kind: NotFound, error: \"Could not find `protoc`. If `protoc` is installed, try setting the `PROTOC` environment variable to the path of the `protoc` binary. To install it on Debian, run `apt-get install protobuf-compiler`.\" }\n",
		want: "protoc, the Protocol Buffers compiler, isn't installed"},
	{name: "node lacks a new function", lang: "node", out: "[astro] Unable to load your Astro config\n\nlocale.getTextInfo is not a function\n  Stack trace:\n    at createI18n (/p/node_modules/x/index.js:3:1)\n", want: "getTextInfo came with Node 24"},
	{name: "node lacks Promise.try", lang: "node", out: "/app/a.js:1\nPromise.try(()=>1)\n        ^\n\nTypeError: Promise.try is not a function\n    at Object.<anonymous> (/app/a.js:1:9)\n", want: "Promise.try came with Node 24"},
	{name: "node lacks URLPattern", lang: "node", out: "ReferenceError: URLPattern is not defined\n    at Object.<anonymous> (/app/a.js:1:9)\n", want: "URLPattern came with Node 24"},
	{name: "types newer than typescript", lang: "node", out: "ERROR in /p/node_modules/@types/node/zlib.d.ts\n[tsl] ERROR in /p/node_modules/@types/node/zlib.d.ts(1361,1)\n      TS1128: Declaration or statement expected.\n", want: "the project's TypeScript is too old for the @types/node it has"},
	{name: "ocaml library", out: "File \"src/dune\", line 26, characters 3-10:\n26 |    cmarkit))\n        ^^^^^^^\nError: Library \"cmarkit\" not found.\n-> required by library \"soupault\" in _build/default/src\n", want: "opam install"},
	{name: "erlang syntax tools", lang: "elixir", out: "===> Compiling src/exprecs.erl failed\nsrc/exprecs.erl:none: error in parse transform 'parse_trans_codegen':\nexception error: undefined function erl_syntax:string/1\n  in function  parse_trans:get_file/1 (/p/deps/parse_trans/src/parse_trans.erl, line 226)\n", want: "erlang-syntax-tools"},
	{name: "two cmake targets", lang: "c", out: "CMake Error at CMakeLists.txt:167 (add_executable):\n  add_executable cannot create target \"doom\" because another target with the\n  same name already exists.  The existing target is a static library created\n  in source directory \"/p/src/doom\".  See\n  documentation for policy CMP0002 for more details.\n", want: "two CMake targets are called doom"},
	{name: "a missing font, not a refusal", lang: "dotnet", out: "Unhandled exception. System.IO.DirectoryNotFoundException: Could not find a part of the path '/usr/share/fonts/TTF/FiraSans-Regular.ttf'.\nDirectory path: '/usr/share/fonts/TTF/FiraSans-Regular.ttf'\n   at Interop.ThrowExceptionForIoErrno(ErrorInfo errorInfo, String path, Boolean isDirError)\n   at Microsoft.Win32.SafeHandles.SafeFileHandle.Open(String fullPath, FileMode mode, FileAccess access, FileShare share, FileOptions options, Int64 preallocationSize, UnixFileMode openPermissions, Int64& fileLength)\n",
		want: "a file that doesn't exist: /usr/share/fonts/TTF/FiraSans-Regular.ttf"},
	{name: "dotnet, a file in use", lang: "dotnet", out: "/usr/share/dotnet/sdk/10.0.116/Sdks/Microsoft.NET.Sdk/targets/Microsoft.NET.Sdk.targets(308,5): error MSB4018: The \"GenerateDepsFile\" task failed unexpectedly. [/p/a.csproj]\n/usr/share/dotnet/sdk/10.0.116/Sdks/Microsoft.NET.Sdk/targets/Microsoft.NET.Sdk.targets(308,5): error MSB4018: System.IO.IOException: The process cannot access the file '/p/bin/Debug/net10.0/W.deps.json' because it is being used by another process. [/p/a.csproj]\n",
		want: "another program is using /p/bin/Debug/net10.0/W.deps.json"},
	{name: "a folder it may not make", lang: "go", out: "2026/12/30 07:50:49 seed prestd/shop.db: mkdir /data: permission denied\nexit status 1\n", want: "refused access to a file: /data"},
	{name: "werkzeug in production", lang: "python", out: "Traceback (most recent call last):\n  File \"/p/app.py\", line 9, in <module>\n    socketio.run(app)\nRuntimeError: The Werkzeug web server is not designed to run in production. Pass allow_unsafe_werkzeug=True to the run() method to disable this error.\n",
		want: "Flask-SocketIO won't use Flask's development server here"},
	{name: "a mocha hook that waits", lang: "node", out: "  0 passing (2s)\n  2 failing\n\n  1) @socket.io/redis-adapter\n       redis@5 standalone\n         common\n           \"before each\" hook for \"broadcasts to all clients\":\n     Error: Timeout of 2000ms exceeded. For async tests and hooks, ensure \"done()\" is called; if returning a Promise, ensure it resolves. (/p/test/index.ts)\n      at listOnTimeout (node:internal/timers:585:17)\n\n  2) @socket.io/redis-adapter\n       redis@5 standalone\n         common\n           \"after each\" hook for \"broadcasts to all clients\":\n     TypeError: cleanup is not a function\n      at Context.<anonymous> (test/index.ts:28:21)\n",
		want: "didn't finish in 2000 ms"},
	{name: "wrapped mysql login", lang: "php", out: "array:5 [\n  0 => \"\"\n  1 => \" [ERROR] Failed to create database: An exception occurred in the driver:\"\n  2 => \"         SQLSTATE[HY000] [1045] Access denied for user\"\n  3 => \"         'kimai2_test'@'172.17.0.1' (using password: YES)\"\n]\nPHPUnit 11.5.58 by Sebastian Bergmann and contributors.\nError in bootstrap script: Exception:\nFailed to setup test database.\n",
		want: "MySQL didn't accept"},
	{name: "pytest, a program that isn't here", lang: "python", out: "    def _execute_child(self, args, executable, preexec_fn, close_fds,\n>               raise child_exception_type(errno_num, err_msg, err_filename)\nE               FileNotFoundError: [Errno 2] No such file or directory: 'uvicorn'\n", want: "tried to start uvicorn"},
}

func TestRealBuilds2(t *testing.T) {
	for _, c := range realBuildCases2 {
		for _, lang := range []string{c.lang, ""} {
			files := c.files
			if files == nil {
				files = map[string]string{"README.md": ""}
			}
			testkit.InDir(t, testkit.Setup(t, files))
			tgt := &Target{Lang: lang}
			if lang != "" {
				tgt.Cmd = []string{"sometool"}
			}
			d := Diagnose(tgt, &Result{Exit: 1, Out: c.out})
			text, fixes := d.Cause+"\n"+strings.Join(append(d.Checks, d.Advice...), "\n"), ""
			for _, f := range d.Fixes {
				fixes += f.Desc + "\n"
			}
			if !strings.Contains(text, c.want) {
				t.Errorf("%s (lang %q): want %q in:\n%s", c.name, lang, c.want, text)
			}
			if !strings.Contains(fixes, c.fix) {
				t.Errorf("%s (lang %q): fixes %q, want %q", c.name, lang, fixes, c.fix)
			}
			if c.lang == "" {
				break
			}
		}
	}
}
