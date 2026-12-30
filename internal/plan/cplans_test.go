package plan

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestScanCProjects(t *testing.T) {
	top := "cmake_minimum_required(VERSION 3.10)\nproject(srv C)\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  *Part // nil: no part
	}{
		{"named after the project", map[string]string{"CMakeLists.txt": top + "add_executable(${PROJECT_NAME} main.c)\n", "main.c": "int main(void) { return 0; }\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/srv"}},
		{"named by a variable", map[string]string{"CMakeLists.txt": top + "set(APP \"webd\")\nadd_executable(${APP}\n  main.c)\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/webd"}},
		{"in a folder it adds, with tests", map[string]string{"CMakeLists.txt": top + "enable_testing()\nadd_subdirectory(src)\nadd_subdirectory(tests)\n",
			"src/CMakeLists.txt": "add_executable(webd main.c)\n", "src/main.c": "int main(void) { addr.sin_port = htons(8088); }\n", "tests/CMakeLists.txt": "add_executable(webd_test t.c)\nadd_test(NAME t COMMAND webd_test)\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Test: "ctest --test-dir build", Run: "./build/src/webd", Port: 8088}},
		{"the program, not its test", map[string]string{"CMakeLists.txt": top + "# add_executable(old old.c)\nadd_executable(srv_tests t.c)\nadd_executable(srv::srv ALIAS srv)\nadd_executable(srv main.c)\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/srv"}},
		{"where the project puts programs", map[string]string{"CMakeLists.txt": top + "set(CMAKE_RUNTIME_OUTPUT_DIRECTORY ${CMAKE_BINARY_DIR}/bin)\nadd_executable(srv main.c)\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/bin/srv"}},
		{"a part of a project that isn't here", map[string]string{"wasm/CMakeLists.txt": "add_executable(t t.c)\n"}, nil},
		{"Flutter's own runner", map[string]string{"linux/CMakeLists.txt": top + "set(FLUTTER_MANAGED_DIR \"${CMAKE_CURRENT_SOURCE_DIR}/flutter\")\nadd_executable(srv main.cc)\n"}, nil},
		{"a C++ web server and its database", map[string]string{"CMakeLists.txt": "cmake_minimum_required(VERSION 3.10)\nproject(api CXX)\nfind_package(Crow)\nfind_package(PostgreSQL REQUIRED)\nadd_executable(api main.cpp)\ntarget_link_libraries(api hiredis)\n",
			"main.cpp": "int main() { app.port(18080).multithreaded().run(); }\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/api", Port: 18080, Needs: []string{"postgres", "redis"}}},
		{"meson", map[string]string{"meson.build": "project('game', 'c')\nexecutable('game', 'main.c')\n"},
			&Part{Folder: ".", Build: "meson setup build && meson compile -C build", Run: "./build/game"}},
		{"make, by the target's name", map[string]string{"Makefile": "CC = gcc\nTARGET = webd\nall: $(TARGET)\n$(TARGET): main.c\n\t$(CC) -o $(TARGET) main.c\n", "main.c": "int main(void) { return 0; }\n"},
			&Part{Folder: ".", Build: "make", Run: "./webd"}},
		{"make, by a rule for the program", map[string]string{"Makefile": "all: kilo\n\nkilo: kilo.c\n\t$(CC) -o kilo kilo.c\n", "kilo.c": "int main(void) { return 0; }\n"},
			&Part{Folder: ".", Build: "make", Run: "./kilo"}},
		{"autotools", map[string]string{"configure.ac": "AC_INIT([memcached],[1.6])\n", "Makefile.am": "bin_PROGRAMS = memcached\nmemcached_SOURCES = memcached.c\n", "memcached.c": "int main(void) { return 0; }\n"},
			&Part{Folder: ".", Build: "autoreconf -i && ./configure && make", Test: "make check", Run: "./memcached"}},
		{"a target's other name", map[string]string{"CMakeLists.txt": top + "add_subdirectory(mk_bin)\n", "mk_bin/CMakeLists.txt": "add_executable(monkey-bin m.c)\nset_target_properties(monkey-bin PROPERTIES OUTPUT_NAME monkey)\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/mk_bin/monkey"}},
		{"a prefix in a variable", map[string]string{"CMakeLists.txt": top + "set(SPREFIX \"chocolate\")\nset(PREFIX \"${SPREFIX}-\")\nadd_subdirectory(src)\n", "src/CMakeLists.txt": "add_executable(\"${PREFIX}server\" WIN32 s.c)\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/src/chocolate-server"}},
		{"meson in a folder", map[string]string{"meson.build": "project('sway', 'c')\nsubdir('client')\nsubdir('sway')\n", "client/meson.build": "executable('swaybar', 'b.c')\n", "sway/meson.build": "executable(\n\t'sway',\n\t'main.c')\n"},
			&Part{Folder: ".", Build: "meson setup build && meson compile -C build", Run: "./build/sway/sway"}},
		{"the server among several", map[string]string{"CMakeLists.txt": top + "add_executable(quantize q.c)\nadd_executable(llama-server s.c)\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/llama-server"}},
		{"a library with examples", map[string]string{"CMakeLists.txt": "cmake_minimum_required(VERSION 3.10)\nproject(Crow CXX)\nadd_library(Crow INTERFACE)\nadd_subdirectory(examples)\n", "examples/CMakeLists.txt": "add_executable(helloworld h.cc)\n"}, nil},
		{"a library kept in the project", map[string]string{"third_party/zlib/CMakeLists.txt": top + "add_executable(minigzip m.c)\n"}, nil},
		{"a client's port isn't its own", map[string]string{"CMakeLists.txt": top + "add_executable(srv main.c)\n", "main.c": "#define HOST_PORT 9001\nint main(void) { return connect_to(HOST_PORT); }\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/srv"}},
		{"a server's port in a define", map[string]string{"CMakeLists.txt": top + "add_executable(srv main.c)\n", "main.c": "#define PORT 9001\nint main(void) { a.sin_port = htons(PORT); bind(s, &a, n); listen(s, 5); }\n"},
			&Part{Folder: ".", Build: "cmake -B build && cmake --build build", Run: "./build/srv", Port: 9001}},
		{"submodules not fetched", map[string]string{"CMakeLists.txt": top + "add_subdirectory(third/glfw)\nadd_executable(srv main.c)\n", ".gitmodules": "[submodule \"third/glfw\"]\n\tpath = third/glfw\n\turl = https://github.com/glfw/glfw\n"},
			&Part{Folder: ".", Install: "git submodule update --init --recursive", Build: "cmake -B build && cmake --build build", Run: "./build/srv"}},
	} {
		pl := ScanProject(testkit.Setup(t, c.files))
		if c.want == nil {
			if len(pl.Parts) != 0 {
				t.Errorf("%s: want no part:\n%s", c.name, pl.RunMD())
			}
			continue
		}
		if len(pl.Parts) != 1 {
			t.Errorf("%s: want one part:\n%s%v", c.name, pl.RunMD(), pl.Libraries)
			continue
		}
		p := pl.Parts[0]
		if p.Install != c.want.Install || p.Build != c.want.Build || p.Test != c.want.Test || p.Run != c.want.Run || p.Port != c.want.Port || strings.Join(p.Needs, ",") != strings.Join(c.want.Needs, ",") {
			t.Errorf("%s:\n%s", c.name, pl.RunMD())
		}
	}
}

// A crate with several programs: cargo run doesn't know which one, so the plan names it.
func TestScanRustPrograms(t *testing.T) {
	for toml, want := range map[string]string{
		"[package]\nname = \"api\"\n\n[[bin]]\nname = \"seed\"\npath = \"src/seed.rs\"\n\n[[bin]]\nname = \"api\"\npath = \"src/main.rs\"\n":                                               "cargo run --bin api",
		"[package]\nname = \"api\"\ndefault-run = \"seed\"\n\n[[bin]]\nname = \"seed\"\npath = \"src/seed.rs\"\n\n[[bin]]\nname = \"api\"\npath = \"src/main.rs\"\n":                       "cargo run",
		"[package]\nname = \"api\"\n\n[[bin]]\nname = \"api\"\npath = \"src/main.rs\"\n":                                                                                                   "cargo run",
		"[package]\nname = \"core\"\n\n[[bin]]\nname = \"uniffi-bindgen\"\npath = \"src/bindgen.rs\"\nrequired-features = [\"cli\"]\n\n[[bin]]\nname = \"core\"\npath = \"src/main.rs\"\n": "cargo run --bin core",
	} {
		pl := ScanProject(testkit.Setup(t, map[string]string{"Cargo.toml": toml, "src/main.rs": "fn main() {}\n", "src/seed.rs": "fn main() {}\n"}))
		if len(pl.Parts) != 1 || pl.Parts[0].Run != want {
			t.Errorf("want %q:\n%s\n%s", want, toml, pl.RunMD())
		}
	}
	// src/bin files are programs too
	pl := ScanProject(testkit.Setup(t, map[string]string{"Cargo.toml": "[package]\nname = \"api\"\n", "src/main.rs": "fn main() {}\n", "src/bin/seed.rs": "fn main() {}\n"}))
	if len(pl.Parts) != 1 || pl.Parts[0].Run != "cargo run --bin api" {
		t.Errorf("src/bin:\n%s", pl.RunMD())
	}
}
