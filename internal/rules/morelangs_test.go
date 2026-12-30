package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Each error text was printed on 2026-12-30 by the tool named, on a small file made for it. Paths
// are shortened. Elixir 1.18, Dart 3.9, Swift 6.1, Clojure on Java 21, GHC 9.4, Perl 5.38,
// Lua 5.4, R 4.5, Zig 0.15, Kotlin 2.2, Scala 3.7 and sbt 1.11.
var moreLangCases = []ruleCase{
	{name: "elixir no hex", lang: "elixir", out: "Mix requires the Hex package manager to fetch dependencies\nShall I install Hex? (if running non-interactively, use \"mix local.hex --force\") [Yn] ** (Mix) Could not find an SCM for dependency :jason from P.MixProject\n", want: "Hex, Elixir's package manager, isn't installed", fix: "mix local.hex"},
	{name: "elixir version", lang: "elixir", out: "** (Mix) You're trying to run :p on Elixir v1.18.6 but it has declared in its mix.exs file it supports only Elixir ~> 1.99\n", want: "the project wants Elixir ~> 1.99, and this is Elixir 1.18.6"},
	{name: "elixir no mix.exs", lang: "elixir", out: "** (Mix) The task \"phx.server\" could not be found\nNote no mix.exs was found in the current directory\n", want: "there's no mix.exs here"},
	{name: "elixir no task", lang: "elixir", out: "** (Mix) The task \"phx.server\" could not be found\n", want: "mix deps.get", files: map[string]string{"mix.exs": ""}},
	{name: "elixir module", lang: "elixir", out: "** (UndefinedFunctionError) function Foo.bar/1 is undefined (module Foo is not available). Make sure the module name is correct and has been specified in full (or that an alias has been defined)\n    Foo.bar(1)\n    nomod.exs:1: (file)\n", want: "there's no module Foo", files: map[string]string{"nomod.exs": "Foo.bar(1)\n"}},
	{name: "elixir match", lang: "elixir", out: "** (MatchError) no match of right hand side value: {:error, :enoent}\n    match.exs:1: (file)\n    (elixir 1.18.6) lib/code.ex:1525: Code.require_file/2\n", want: "{:error, :enoent}: a file that isn't there"},
	{name: "elixir port", lang: "elixir", out: "** (MatchError) no match of right hand side value: {:error, :eaddrinuse}\n    port.exs:1: (file)\n", want: "port", fix: "?"},
	{name: "elixir key", lang: "elixir", out: "** (KeyError) key :b not found in: %{a: 1}\n    key.exs:1: (file)\n", want: "asked a map for the key :b"},
	{name: "elixir env", lang: "elixir", out: "** (System.EnvError) could not fetch environment variable \"SECRET\" because it is not set\n    (elixir 1.18.6) lib/system.ex:705: System.fetch_env!/1\n    env.exs:1: (file)\n", want: "the environment variable SECRET isn't set", fix: "?"},
	{name: "elixir file", lang: "elixir", out: "** (File.Error) could not read file \"nope.txt\": no such file or directory\n    (elixir 1.18.6) lib/file.ex:385: File.read!/1\n    file.exs:1: (file)\n", want: "nope.txt"},
	{name: "elixir clause", lang: "elixir", out: "** (FunctionClauseError) no function clause matching in A.f/1    \n    \n    The following arguments were given to A.f/1:\n    \n        # 1\n        \"s\"\n    \n    crash.exs:2: A.f/1\n    crash.exs:5: (file)\n", want: "A.f/1 was called with something none of its clauses accept", files: map[string]string{"crash.exs": "a\nb\nc\nd\ne\n"}},
	{name: "elixir argument", lang: "elixir", out: "** (ArgumentError) errors were found at the given arguments:\n\n  * 1st argument: not a textual representation of an integer\n\n    :erlang.binary_to_integer(\"abc\")\n    arg.exs:1: (file)\n", want: "not a textual representation of an integer"},
	{name: "elixir compile", lang: "elixir", out: "    error: undefined variable \"undefined_var\"\n    │\n  1 │ IO.puts(undefined_var)\n    │         ^^^^^^^^^^^^^\n    │\n    └─ undef.exs:1:9\n\n** (CompileError) undef.exs: cannot compile file (errors have been logged)\n", want: "undefined variable \"undefined_var\""},
	{name: "elixir end", lang: "elixir", out: "** (TokenMissingError) token missing on syn.exs:3:6:\n    error: missing terminator: end\n", want: "missing terminator: end"},

	{name: "dart type", lang: "dart", out: "Unhandled exception:\ntype 'String' is not a subtype of type 'int'\n#0      main (file:///w/cast.dart:1:34)\n", want: "a String where the code expects int"},
	{name: "dart null", lang: "dart", out: "Unhandled exception:\nNull check operator used on a null value\n#0      main (file:///w/nul.dart:1:72)\n", want: "null, and the code said with ! that it couldn't be"},
	{name: "dart range", lang: "dart", out: "Unhandled exception:\nRangeError (length): Invalid value: Only valid value is 0: 5\n#0      List.[] (dart:core-patch/growable_array.dart)\n", want: "past the end of a list"},
	{name: "dart no method", lang: "dart", out: "Unhandled exception:\nNoSuchMethodError: Class 'int' has no instance method 'foo'.\nReceiver: 1\n", want: "int has nothing called foo"},
	{name: "dart json", lang: "dart", out: "Unhandled exception:\nFormatException: Unexpected character (at character 2)\n{a\n ^\n", want: "Unexpected character"},
	{name: "dart file", lang: "dart", out: "Unhandled exception:\nPathNotFoundException: Cannot open file, path = 'nope' (OS Error: No such file or directory, errno = 2)\n#0      _File.throwIfError (dart:io/file_impl.dart:783:7)\n", want: "nope"},
	{name: "dart port", lang: "dart", out: "Unhandled exception:\nSocketException: Failed to create server socket (OS Error: The shared flag to bind() needs to be `true` if binding multiple times on the same (address, port) combination.), address = 0.0.0.0, port = 59998\n", want: "port 59998", fix: "?"},
	{name: "dart refused", lang: "dart", out: "Unhandled exception:\nSocketException: Connection refused (OS Error: Connection refused, errno = 111), address = 127.0.0.1, port = 58338\n", want: "127.0.0.1:58338", fix: "?"},
	{name: "dart package", lang: "dart", out: "Error: Couldn't resolve the package 'http' in 'package:http/http.dart'.\npkg.dart:1:8: Error: Not found: 'package:http/http.dart'\n", want: "the package http hasn't been downloaded", fix: "dart pub get", files: map[string]string{"pubspec.yaml": "dependencies:\n  http: any\n"}},
	{name: "dart package, not listed", lang: "dart", out: "Error: Couldn't resolve the package 'http' in 'package:http/http.dart'.\n", want: "pubspec.yaml doesn't list it", files: map[string]string{"pubspec.yaml": "name: a\n"}},
	{name: "dart compile", lang: "dart", out: "typ.dart:1:28: Error: Method not found: 'y'.\nvoid main() { int x = 'a'; y(); }\n", want: "Method not found: 'y'"},
	{name: "dart sdk", lang: "dart", out: "Resolving dependencies...\nThe current Dart SDK version is 3.9.4.\n\nBecause p requires SDK version ^4.0.0, version solving failed.\n", want: "p wants Dart ^4.0.0, and this is Dart 3.9.4"},
	{name: "dart flutter", lang: "dart", out: "Resolving dependencies...\nBecause f depends on flutter from sdk which doesn't exist (the Flutter SDK is not available), version solving failed.\n", want: "this is a Flutter project"},

	{name: "swift module", lang: "swift", out: "mod.swift:1:8: error: no such module 'Vapor'\n1 | import Vapor\n", want: "swift run"},
	{name: "swift type", lang: "swift", out: "typ.swift:1:14: error: cannot convert value of type 'String' to specified type 'Int'\n1 | let x: Int = \"a\"; foo()\n", want: "cannot convert value of type 'String' to specified type 'Int'"},
	{name: "swift nil", lang: "swift", out: "x/nil.swift:1: Fatal error: Unexpectedly found nil while unwrapping an Optional value\n\n*** Signal 4: Backtracing from 0x7f634ce0c905... done ***\n", want: "a value was nil"},
	{name: "swift index", lang: "swift", out: "Swift/ContiguousArrayBuffer.swift:690: Fatal error: Index out of range\n", want: "past the end of an array"},
	{name: "swift try", lang: "swift", out: "x/file.swift:2: Fatal error: 'try!' expression unexpectedly raised an error: Error Domain=NSCocoaErrorDomain Code=260 \"The file doesn’t exist.\"\n", want: "try! met an error"},
	{name: "swift tools", lang: "swift", out: "error: 'v': package 'v' is using Swift tools version 6.9.0 but the installed version is 6.1.3\n", want: "v needs Swift 6.9.0, and this is Swift 6.1.3"},
	{name: "swift package", lang: "swift", out: "error: Could not find Package.swift in this directory or any of its parent directories.\n", want: "there's no Package.swift here"},

	{name: "zig undeclared", lang: "zig", out: "a.zig:2:41: error: use of undeclared identifier 'foo'\npub fn main() void { const x: u8 = 300; foo(); }\n", want: "use of undeclared identifier 'foo'"},
	{name: "zig panic", lang: "zig", out: "thread 27239 panic: index out of bounds: index 5, len 2\n/app/b.zig:1:78: 0x11e3175 in main (b.zig)\n", want: "index out of bounds: index 5, len 2"},
	{name: "zig error", lang: "zig", out: "error: Nope\n/app/c.zig:1:23: 0x11e313c in main (c.zig)\n", want: "main returned the error Nope"},
	{name: "zig unused", lang: "zig", out: "d.zig:1:28: error: unused local constant\n", want: "_ = name;"},
	{name: "zig build", lang: "zig", out: "error: no build.zig file found, in the current directory or any parent directories\n", want: "there's no build.zig here"},

	{name: "haskell module", lang: "haskell", out: "mod.hs:1:1: error:\n    Could not find module `Data.Text.Nope'\n    Perhaps you meant\n      Data.Text.IO (from text-2.0.2)\n", want: "there's no module Data.Text.Nope"},
	{name: "haskell scope", lang: "haskell", out: "scope.hs:1:14: error: Variable not in scope: foo\n", want: "Variable not in scope: foo"},
	{name: "haskell type", lang: "haskell", out: "typ.hs:1:18: error:\n    * No instance for (Num String) arising from the literal `1'\n    * In the first argument of `(+)', namely `1'\n", want: "No instance for (Num String)"},
	{name: "haskell head", lang: "haskell", out: "head.hs: Prelude.head: empty list\nCallStack (from HasCallStack):\n  error, called at libraries/base/GHC/List.hs:1646:3 in base:GHC.List\n  head, called at head.hs:1:15 in main:Main\n", want: "head was asked for the first item of an empty list"},
	{name: "haskell map", lang: "haskell", out: "map.hs: Map.!: given key is not an element in the map\nCallStack (from HasCallStack):\n", want: "a key it doesn't have"},
	{name: "haskell file", lang: "haskell", out: "file.hs: nope: openFile: does not exist (No such file or directory)\n", want: "nope"},

	{name: "clojure class", lang: "clojure", out: "Execution error (ClassCastException) at user/eval1 (cast.clj:1).\nclass java.lang.String cannot be cast to class java.lang.Number (java.lang.String and java.lang.Number are in module java.base of loader 'bootstrap')\n", want: "a String where a Number was needed"},
	{name: "clojure zero", lang: "clojure", out: "Execution error (ArithmeticException) at user/eval1 (div.clj:1).\nDivide by zero\n", want: "Divide by zero"},
	{name: "clojure eof", lang: "clojure", out: "Syntax error reading source at (eof.clj:2:1).\nEOF while reading, starting at line 1\n", want: "a bracket opened on line 1 is never closed"},
	{name: "clojure lib", lang: "clojure", out: "Execution error (FileNotFoundException) at a/eval136$loading (ns.clj:1).\nCould not locate ring/core__init.class, ring/core.clj or ring/core.cljc on classpath.\n", want: "can't find the namespace ring.core"},
	{name: "clojure symbol", lang: "clojure", out: "Syntax error compiling at (sym.clj:1:1).\nUnable to resolve symbol: foo in this context\n", want: "nothing called foo"},
	{name: "clojure main", lang: "clojure", out: "No :main namespace specified in project.clj.\n", want: ":main"},

	{name: "perl module", lang: "perl", out: "Can't locate Mojolicious/Lite.pm in @INC (you may need to install the Mojolicious::Lite module) (@INC entries checked: /etc/perl) at mod.pl line 1.\nBEGIN failed--compilation aborted at mod.pl line 1.\n", want: "the Perl module Mojolicious::Lite isn't installed"},
	{name: "perl strict", lang: "perl", out: "Global symbol \"$x\" requires explicit package name (did you forget to declare \"my $x\"?) at strict.pl line 1.\n", want: "$x is used without my"},
	{name: "perl undef", lang: "perl", out: "Can't call method \"foo\" on an undefined value at undef.pl line 1.\n", want: "foo was called on nothing"},
	{name: "perl sub", lang: "perl", out: "Undefined subroutine &main::nosuch called at sub.pl line 1.\n", want: "there's no sub called main::nosuch"},
	{name: "perl method", lang: "perl", out: "Can't locate object method \"bar\" via package \"Foo\" at meth.pl line 1.\n", want: "Foo has no method called bar"},
	{name: "perl ref", lang: "perl", out: "Can't use string (\"abc\") as an ARRAY ref while \"strict refs\" in use at ref.pl line 1.\n", want: "the text \"abc\" is used as an array reference"},
	{name: "perl syntax", lang: "perl", out: "syntax error at syn.pl line 2, near \"my \"\nExecution of syn.pl aborted due to compilation errors.\n", want: "semicolon", files: map[string]string{"syn.pl": "my $x = 1\nmy $y;\n"}},
	{name: "perl zero", lang: "perl", out: "Illegal division by zero at div.pl line 1.\n", want: "divided by zero"},
	{name: "perl no script", lang: "perl", out: "Can't open perl script \"nope.pl\": No such file or directory\n", want: "nope.pl"},

	{name: "lua index", lang: "lua", out: "lua5.4: idx.lua:1: attempt to index a nil value (local 't')\nstack traceback:\n\tidx.lua:1: in main chunk\n", want: "local 't' is nil"},
	{name: "lua call", lang: "lua", out: "lua5.4: call.lua:1: attempt to call a nil value (global 'foo')\n", want: "global 'foo' is nil, and the code calls it"},
	{name: "lua module", lang: "lua", out: "lua5.4: mod.lua:1: module 'socket.http' not found:\n\tno field package.preload['socket.http']\n", want: "Lua can't find the module socket.http"},
	{name: "lua syntax", lang: "lua", out: "lua5.4: syn.lua:2: ')' expected (to close '(' at line 1) near <eof>\n", want: "')' expected"},
	{name: "lua math", lang: "lua", out: "lua5.4: arith.lua:1: attempt to perform arithmetic on a table value\n", want: "arithmetic on a table"},
	{name: "lua join", lang: "lua", out: "lua5.4: cat.lua:1: attempt to concatenate a nil value\n", want: "a nil value is joined to text"},

	{name: "r package", lang: "r", out: "Error in library(notapkg) : there is no package called ‘notapkg’\nExecution halted\n", want: "the R package notapkg isn't installed"},
	{name: "r object", lang: "r", out: "Error: object 'foo' not found\nExecution halted\n", want: "nothing called foo"},
	{name: "r function", lang: "r", out: "Error in foo(1) : could not find function \"foo\"\nExecution halted\n", want: "library()"},
	{name: "r end", lang: "r", out: "Error: unexpected end of input\nExecution halted\n", want: "never closed"},
	{name: "r file", lang: "r", out: "Error in file(file, \"rt\") : cannot open the connection\nCalls: read.csv -> read.table -> file\nIn addition: Warning message:\nIn file(file, \"rt\") :\n  cannot open file 'nope.csv': No such file or directory\nExecution halted\n", want: "nope.csv"},
	{name: "r na", lang: "r", out: "Error in if (NA) 1 : missing value where TRUE/FALSE needed\nExecution halted\n", want: "NA"},
	{name: "r number", lang: "r", out: "Error in 1 + \"a\" : non-numeric argument to binary operator\nExecution halted\n", want: "something that isn't a number"},
	{name: "r bounds", lang: "r", out: "Error in x[[5]] : subscript out of bounds\nExecution halted\n", want: "past the end"},

	{name: "kotlin type", lang: "kotlin", out: "a.kt:2:27: error: initializer type mismatch: expected 'Int', actual 'String'.\n", want: "initializer type mismatch: expected 'Int', actual 'String'"},
	{name: "kotlin reference", lang: "kotlin", out: "a.kt:3:5: error: unresolved reference 'foo'.\n", want: "nothing called foo"},
	{name: "kotlin null", lang: "kotlin", out: "a.kt:4:9: error: only safe (?.) or non-null asserted (!!.) calls are allowed on a nullable receiver of type 'String?'.\n", want: "can be null"},
	{name: "kotlin in gradle", lang: "java", out: "e: file:///app/src/main/kotlin/A.kt:3:5 Unresolved reference 'foo'.\n\nFAILURE: Build failed with an exception.\n", want: "nothing called foo"},
	{name: "kotlin lateinit", lang: "java", out: "Exception in thread \"main\" kotlin.UninitializedPropertyAccessException: lateinit property q has not been initialized\n\tat CKt.main(c.kt:2)\n", want: "q was read before anything was put in it"},

	{name: "scala type", lang: "scala", out: "-- [E007] Type Mismatch Error: a.scala:1:31 ------------------------------------\n1 |@main def m = { val x: Int = \"a\" }\n  |                             ^^^\n  |                             Found:    (\"a\" : String)\n  |                             Required: Int\n", want: "Found: (\"a\" : String), Required: Int"},
	{name: "scala missing", lang: "scala", out: "-- [E006] Not Found Error: a.scala:1:36 ----------------------------------------\n1 |@main def m = { foo }\n  |                ^^^\n  |                Not found: foo\n", want: "Not found: foo"},
	{name: "scala none", lang: "scala", out: "Exception in thread \"main\" java.util.NoSuchElementException: None.get\n\tat scala.None$.get(Option.scala:642)\n\tat d$package$.m(d.scala:1)\n", want: "an Option was empty"},
	{name: "scala match", lang: "scala", out: "Exception in thread \"main\" scala.MatchError: 1 (of class java.lang.Integer)\n\tat e$package$.m(e.scala:1)\n", want: "no case fits the value 1"},
	{name: "sbt no project", lang: "scala", out: "[error] Neither build.sbt nor a 'project' directory in the current directory: /app\n", want: "there's no build.sbt here"},
	{name: "sbt download", lang: "scala", out: "[error] (update) sbt.librarymanagement.ResolveException: Error downloading org.nosuch:lib_3:1.0.0\n[error]   Not found\n", want: "org.nosuch:lib_3:1.0.0"},
}

func TestMoreLanguages(t *testing.T) {
	for _, c := range moreLangCases {
		for _, lang := range []string{c.lang, ""} { // "": pasted into unbotch explain
			files := map[string]string{"README.md": ""}
			if c.files != nil {
				files = c.files
			}
			testkit.InDir(t, testkit.Setup(t, files))
			tgt := &Target{Lang: lang}
			if lang != "" {
				tgt.Cmd = []string{"sometool"}
			}
			d := Diagnose(tgt, &Result{Exit: 1, Out: c.out})
			text := d.Cause + "\n" + strings.Join(append(d.Checks, d.Advice...), "\n")
			var fixes []string
			for _, f := range d.Fixes {
				fixes = append(fixes, f.Desc)
			}
			text += "\n" + strings.Join(fixes, "\n")
			if !strings.Contains(text, c.want) {
				t.Errorf("%s (lang %q): want %q in:\n%s\n", c.name, lang, c.want, text)
			}
			if c.fix != "" && c.fix != "?" && !strings.Contains(strings.Join(fixes, "\n"), c.fix) || c.fix == "" && len(fixes) > 0 {
				t.Errorf("%s (lang %q): fixes %q, want %q", c.name, lang, fixes, c.fix)
			}
		}
	}
}

func TestMoreLanguagesDetected(t *testing.T) {
	for cmd, want := range map[string]string{"mix phx.server": "elixir", "elixir a.exs": "elixir", "dart run": "dart", "flutter test": "dart", "sbt run": "scala", "scala a.scala": "scala",
		"swift run": "swift", "zig build": "zig", "stack test": "haskell", "cabal run": "haskell", "runghc a.hs": "haskell", "lein run": "clojure", "clojure -M:run": "clojure", "clj": "clojure",
		"perl a.pl": "perl", "lua5.4 a.lua": "lua", "luajit a.lua": "lua", "Rscript a.R": "r", "kotlin a.jar": "kotlin"} {
		if got := checks.LangOfCmd(strings.Fields(cmd)); got != want {
			t.Errorf("%s: %q, want %q", cmd, got, want)
		}
	}
}
