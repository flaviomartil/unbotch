package rules

import (
	"runtime"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Printed on 2026-12-30 by CMake 3.28 and 4.5, pkg-config 1.8, Meson 1.9, GNU ld and make, on
// public projects or on small files made for it.
var cLibCases = []ruleCase{
	{name: "find_package, no config", out: "CMake Error at CMakeLists.txt:27 (find_package):\n  By not providing \"Findraylib.cmake\" in CMAKE_MODULE_PATH this project has\n  asked CMake to find a package configuration file provided by \"raylib\", but\n  CMake did not find one.\n\n  Could not find a package configuration file provided by \"raylib\" with any\n  of the following names:\n\n    raylibConfig.cmake\n    raylib-config.cmake\n", want: "the library raylib isn't installed"},
	{name: "find_package, not found", out: "CMake Error at /usr/local/share/cmake-4.5/Modules/FindPackageHandleStandardArgs.cmake:290 (message):\n  Could NOT find Fontconfig (missing: Fontconfig_LIBRARY\n  Fontconfig_INCLUDE_DIR)\nCall Stack (most recent call first):\n  CMakeLists.txt:139 (find_package)\n", want: "libfontconfig-dev"},
	{name: "openssl", out: "  Could NOT find OpenSSL, try to set the path to OpenSSL root folder in the\n  system variable OPENSSL_ROOT_DIR (missing: OPENSSL_CRYPTO_LIBRARY\n  OPENSSL_INCLUDE_DIR)\n", want: "libssl-dev"},
	{name: "a library nobody packages", out: "  Could NOT find Corrade (missing: CORRADE_INCLUDE_DIR\n  _CORRADE_CONFIGURE_FILE)\n", want: "the library Corrade isn't installed"},
	{name: "pkg-config", out: "Package gtk+-3.0 was not found in the pkg-config search path.\nPerhaps you should add the directory containing `gtk+-3.0.pc'\nto the PKG_CONFIG_PATH environment variable\nPackage 'gtk+-3.0', required by 'virtual:world', not found\n", want: "libgtk-3-dev"},
	{name: "pkg_check_modules", out: "CMake Error at /usr/share/cmake-3.28/Modules/FindPkgConfig.cmake:619 (message):\n  The following required packages were not found:\n\n   - gtk+-3.0\n\n", want: "libgtk-3-dev"},
	{name: "meson", out: "Run-time dependency gtk+-3.0 found: NO  (tried pkg-config and cmake)\n\nmeson.build:2:0: ERROR: Dependency \"gtk+-3.0\" not found (tried pkg-config and cmake)\n", want: "libgtk-3-dev"},
	{name: "ld", out: "/usr/bin/ld: cannot find -lcurl: No such file or directory\ncollect2: error: ld returned 1 exit status\n", want: "libcurl4-openssl-dev"},
	{name: "header", out: "h.c:1:10: fatal error: curl/curl.h: No such file or directory\n    1 | #include <curl/curl.h>\n", want: "libcurl4-openssl-dev"},
	{name: "a header no library here", out: "segment.h:4:10: fatal error: nosuch.h: No such file or directory\n", want: "nosuch.h"},
	{name: "a part of a cmake project", out: "CMake Error in CMakeLists.txt:\n  No cmake_minimum_required command is present.  A line of code such as\n\n    cmake_minimum_required(VERSION 4.5)\n", want: "part of a bigger CMake project"},
	{name: "cmake too old", out: "CMake Error at CMakeLists.txt:1 (cmake_minimum_required):\n  CMake 9.10 or higher is required.  You are running version 3.28.3\n", want: "needs CMake 9.10, and this is CMake 3.28.3"},
	{name: "cmake too new", out: "CMake Error at CMakeLists.txt:1 (cmake_minimum_required):\n  Compatibility with CMake < 3.5 has been removed from CMake.\n\n  Update the VERSION argument <min> value.\n", want: "written for a CMake older than 3.5", fix: "CMAKE_POLICY_VERSION_MINIMUM=3.5"},
	{name: "no such cmake command", out: "CMake Error at presentation/CMakeLists.txt:30 (qt_add_translations):\n  Unknown CMake command \"qt_add_translations\".\n", want: "qt_add_translations"},
	{name: "cmake cache moved", out: "CMake Error: The current CMakeCache.txt directory /tmp/cx/other/CMakeCache.txt is different than the directory /tmp/cx/cc where CMakeCache.txt was created. This may result in binaries being created in the wrong place. If you are not sure, reedit the CMakeCache.txt\n", want: "made in another folder"},
	{name: "the project's own message", out: "CMake Error at CMakeLists.txt:5 (message):\n  Use emcmake to configure the browser event-loop tests\n\n\n-- Configuring incomplete, errors occurred!\n", want: "Use emcmake to configure the browser event-loop tests"},
	{name: "empty submodule", out: "CMake Error at CMakeLists.txt:3 (add_subdirectory):\n  add_subdirectory given source \"third/glfw\" which is not an existing\n  directory.\n", want: "git submodule update --init --recursive"},
	{name: "makefile spaces", out: "Makefile:2: *** missing separator.  Stop.\n", want: "Tab"},
	{name: "a class name isn't a busy port", out: "java.lang.NoClassDefFoundError: Could not initialize class x.Y\n\tat java.base/jdk.internal.reflect.MethodHandleAccessorFactory.ensureClassInitialized(MethodHandleAccessorFactory.java:341) ~[na:na]\n", want: "x.Y"},
}

func TestCLibs(t *testing.T) {
	libOS = "linux"
	defer func() { libOS = runtime.GOOS }()
	testkit.InDir(t, testkit.Setup(t, map[string]string{"README.md": ""}))
	for _, c := range cLibCases {
		for _, lang := range []string{"c", ""} {
			if lang == "c" && strings.Contains(c.out, "java") {
				lang = "java"
			}
			tgt := &Target{Lang: lang}
			if lang != "" {
				tgt.Cmd = []string{"sometool"}
			}
			d := Diagnose(tgt, &Result{Exit: 1, Out: c.out})
			text := d.Cause + "\n" + strings.Join(append(d.Checks, d.Advice...), "\n")
			fixes := ""
			for _, f := range d.Fixes {
				fixes += f.Desc + "\n"
			}
			if !strings.Contains(text, c.want) || strings.Contains(text, "already in use") {
				t.Errorf("%s (lang %q): want %q in:\n%s\n%s", c.name, lang, c.want, text, fixes)
			}
			if !strings.Contains(fixes, c.fix) || c.fix == "" && fixes != "" {
				t.Errorf("%s (lang %q): fixes %q, want %q", c.name, lang, fixes, c.fix)
			}
		}
	}
}

func TestInstallLib(t *testing.T) {
	for _, c := range [][3]string{{"sdl2", "linux", "sudo apt install libsdl2-dev"}, {"SDL2", "darwin", "brew install sdl2"}, {"openssl", "windows", "vcpkg install openssl"}, {"nosuch", "linux", ""}} {
		if got := installLib(c[0], c[1]); !strings.Contains(got, c[2]) || c[2] == "" && got != "" {
			t.Errorf("%s on %s: %q", c[0], c[1], got)
		}
	}
}
