package rules

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Actual output from Maven 3.10.3, maven-compiler-plugin 3.13.0,
// Temurin 21.0.13.1, with maven.compiler.release=25.
const mavenReleaseError = "[ERROR] Failed to execute goal org.apache.maven.plugins:maven-compiler-plugin:3.13.0:compile (default-cli) on project release-mismatch: Fatal error compiling: error: release version 25 not supported -> [Help 1]\n"

func TestJavaReleaseDiagnosis(t *testing.T) {
	// Build a small stand-in Java executable so the versions and PATH/JAVA_HOME
	// mismatch are deterministic on Windows, Linux and macOS.
	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	stub := filepath.Join(dir, "stub")
	if runtime.GOOS == "windows" {
		stub += ".exe"
	}
	if err := os.WriteFile(source, []byte(`package main
import ("fmt"; "os"; "path/filepath")
func main() {
	if len(os.Args) != 2 || os.Args[1] != "-version" { os.Exit(2) }
	exe, err := os.Executable()
	if err != nil { os.Exit(1) }
	b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "version.txt"))
	if err != nil { os.Exit(1) }
	fmt.Fprint(os.Stderr, string(b))
}`), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", stub, source).CombinedOutput(); err != nil {
		t.Fatalf("build java stand-in: %v\n%s", err, out)
	}
	binary, err := os.ReadFile(stub)
	if err != nil {
		t.Fatal(err)
	}
	install := func(path, version string) string {
		t.Helper()
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
		java := filepath.Join(path, "java")
		if runtime.GOOS == "windows" {
			java += ".exe"
		}
		if err := os.WriteFile(java, binary, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "version.txt"), []byte(version), 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	oldHome := filepath.Join(dir, "old JDK")
	install(filepath.Join(oldHome, "bin"), "java version \"1.8.0_391\"\n")
	newHome := filepath.Join(dir, "new JDK")
	install(filepath.Join(newHome, "bin"), "openjdk version \"25.0.1\" 2025-10-21\n")
	path27 := install(filepath.Join(dir, "PATH Java"), "openjdk version \"27-ea\" 2026-09-15\n")
	empty := filepath.Join(dir, "missing")
	t.Setenv("JAVA_HOME", newHome)

	t.Run("build environment overrides inherited JAVA_HOME and PATH", func(t *testing.T) {
		target := &Target{Lang: "java", Cmd: []string{"mvn", "compile"}, Env: []string{
			"JAVA_HOME=" + oldHome, "PATH=" + path27,
		}}
		d := Diagnose(target, &Result{Exit: 1, Out: mavenReleaseError})
		all := d.Cause + "\n" + strings.Join(d.Checks, "\n") + "\n" + strings.Join(d.Advice, "\n")
		for _, want := range []string{"the build asks for Java 25", "JAVA_HOME: Java 8 (older than Java 25)", "java on PATH: Java 27 (newer than Java 25)", "compiler"} {
			if !strings.Contains(all, want) {
				t.Errorf("want %q in:\n%s", want, all)
			}
		}
		if len(d.Fixes) != 0 {
			t.Fatalf("release rule must explain only, got %+v", d.Fixes)
		}
	})

	t.Run("newer candidate does not prove the compiler is old", func(t *testing.T) {
		d := Diagnose(&Target{Lang: "java", Cmd: []string{"mvn", "compile"}, Env: []string{"PATH=" + path27}}, &Result{Exit: 1, Out: mavenReleaseError})
		all := d.Cause + "\n" + strings.Join(d.Checks, "\n") + "\n" + strings.Join(d.Advice, "\n")
		for _, want := range []string{"JAVA_HOME: Java 25 (requested release)", "java on PATH: Java 27 (newer than Java 25)", "toolchain"} {
			if !strings.Contains(all, want) {
				t.Errorf("want %q in:\n%s", want, all)
			}
		}
		if !strings.Contains(all, "if it's older") || !strings.Contains(all, "use JDK 25 or newer") {
			t.Errorf("missing conditional toolchain advice:\n%s", all)
		}
		if strings.Contains(all, "JDK doing the build is older") {
			t.Errorf("diagnosis claims the selected compiler was known:\n%s", all)
		}
	})

	t.Run("all visible JDKs are newer than the requested release", func(t *testing.T) {
		// Actual output from Temurin javac 25.0.5.1: javac --release 7 Main.java.
		out := "error: release version 7 not supported\nUsage: javac <options> <source files>\nuse --help for a list of possible options\n"
		d := Diagnose(&Target{Lang: "java", Cmd: []string{"javac", "--release", "7", "Main.java"}, Env: []string{
			"JAVA_HOME=" + newHome, "PATH=" + path27,
		}}, &Result{Exit: 2, Out: out})
		all := d.Cause + "\n" + strings.Join(d.Checks, "\n") + "\n" + strings.Join(d.Advice, "\n")
		for _, want := range []string{"the build asks for Java 7", "JAVA_HOME: Java 25 (newer than Java 7)", "java on PATH: Java 27 (newer than Java 7)", "may have dropped", "raise --release", "older JDK", "javac -version", "PATH"} {
			if !strings.Contains(all, want) {
				t.Errorf("want %q in:\n%s", want, all)
			}
		}
		for _, unwanted := range []string{"meets Java", "Java 7 or newer", "lower the release", "use JDK 7 or newer", "pom.xml", "toolchain"} {
			if strings.Contains(all, unwanted) {
				t.Errorf("unwanted %q in:\n%s", unwanted, all)
			}
		}
		if len(d.Fixes) != 0 {
			t.Fatalf("release rule must explain only, got %+v", d.Fixes)
		}
	})

	t.Run("unavailable probes and an empty override", func(t *testing.T) {
		d := Diagnose(&Target{Lang: "java", Cmd: []string{"mvn", "compile"}, Env: []string{
			"JAVA_HOME=", "PATH=" + empty,
		}}, &Result{Exit: 1, Out: mavenReleaseError})
		all := d.Cause + "\n" + strings.Join(d.Checks, "\n") + "\n" + strings.Join(d.Advice, "\n")
		if strings.Contains(all, "JAVA_HOME: Java") || strings.Contains(all, "java on PATH: Java") || len(d.Fixes) > 0 {
			t.Errorf("unavailable probes claimed a Java version or fix:\n%s", all)
		}
	})

	t.Run("real javac invalid target release", func(t *testing.T) {
		// JDK 21.0.13.1: javac -target 25 Main.java.
		out := "error: invalid target release: 25\nUsage: javac <options> <source files>\nuse --help for a list of possible options\n"
		d := Diagnose(&Target{Lang: "java", Cmd: []string{"javac", "-target", "25", "Main.java"}, Env: []string{"JAVA_HOME=" + oldHome, "PATH=" + path27}}, &Result{Exit: 1, Out: out})
		if !strings.Contains(d.Cause, "the build asks for Java 25") || !strings.Contains(strings.Join(d.Checks, "\n"), "JAVA_HOME: Java 8") || len(d.Fixes) != 0 {
			t.Errorf("invalid target release diagnosis: %+v", d)
		}
	})

	t.Run("relative PATH must not execute a project binary", func(t *testing.T) {
		testkit.InDir(t, dir)
		t.Setenv("PATH", filepath.Base(path27))
		t.Setenv("JAVA_HOME", "")
		d := Diagnose(&Target{Lang: "java", Cmd: []string{"mvn", "compile"}}, &Result{Exit: 1, Out: mavenReleaseError})
		if strings.Contains(strings.Join(d.Checks, "\n"), "java on PATH: Java") {
			t.Errorf("relative PATH Java was probed: %+v", d)
		}
	})

	t.Run("removed source and target options", func(t *testing.T) {
		// Actual output from Temurin javac 21.0.13.1 with -source 7 -target 7.
		out := "warning: [options] bootstrap class path not set in conjunction with -source 7\n" +
			"error: Source option 7 is no longer supported. Use 8 or later.\n" +
			"error: Target option 7 is no longer supported. Use 8 or later.\n"
		for _, output := range []string{out, "error: Target option 7 is no longer supported. Use 8 or later.\n"} {
			d := Diagnose(&Target{Lang: "java", Cmd: []string{"javac", "-source", "7", "-target", "7", "Main.java"}, Env: []string{
				"JAVA_HOME=", "PATH=" + empty,
			}}, &Result{Exit: 2, Out: output})
			all := d.Cause + "\n" + strings.Join(d.Advice, "\n")
			for _, want := range []string{"the build asks for Java 7", "Java 8 or later", "older JDK"} {
				if !strings.Contains(all, want) {
					t.Errorf("want %q in:\n%s", want, all)
				}
			}
			if strings.Contains(all, "lower the release") || len(d.Fixes) != 0 {
				t.Errorf("removed option must not suggest lowering the release or offer a fix: %+v", d)
			}
		}
	})

	t.Run("removed option labels newer visible Java without suggesting compatibility", func(t *testing.T) {
		// Actual output from Temurin javac 21.0.13.1 with -source 7 -target 7.
		out := "error: Source option 7 is no longer supported. Use 8 or later.\n" +
			"error: Target option 7 is no longer supported. Use 8 or later.\n"
		home21 := filepath.Join(dir, "JDK 21")
		bin21 := install(filepath.Join(home21, "bin"), "openjdk version \"21.0.13.1\"\n")
		d := Diagnose(&Target{Lang: "java", Cmd: []string{"javac", "-source", "7", "-target", "7", "Main.java"}, Env: []string{
			"JAVA_HOME=" + home21, "PATH=" + bin21,
		}}, &Result{Exit: 2, Out: out})
		checks := strings.Join(d.Checks, "\n")
		for _, want := range []string{"JAVA_HOME: Java 21 (newer than Java 7)", "java on PATH: Java 21 (newer than Java 7)"} {
			if !strings.Contains(checks, want) {
				t.Errorf("want %q in:\n%s", want, checks)
			}
		}
		if strings.Contains(checks, "Java 7 or newer") {
			t.Errorf("version checks must not imply release support:\n%s", checks)
		}
		if advice := strings.Join(d.Advice, "\n"); !strings.Contains(advice, "Java 8 or later") || !strings.Contains(advice, "older JDK") {
			t.Errorf("missing removed-release advice:\n%s", advice)
		}
	})

	t.Run("near miss", func(t *testing.T) {
		for _, out := range []string{"error: invalid target release candidate: 25\n", "error: invalid target release: 25.0\n", "error: Source option 7.1 is no longer supported. Use 8 or later.\n", "error: Source option 7 is no longer supported. Use 8 or later?", "error: Source option 7 is no longer supported. Use 7 or later.\n"} {
			if d := javaMore(&Target{Lang: "java"}, &Result{Exit: 1, Out: out}); d != nil {
				t.Errorf("near miss %q triggered Java release rule: %+v", out, d)
			}
		}
	})
}
