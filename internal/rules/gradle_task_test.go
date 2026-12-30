package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// Real output of ./gradlew run in a Spring Boot project (Gradle 8.14): its plugin has bootRun.
const gradleNoRun = "FAILURE: Build failed with an exception.\n\n* What went wrong:\nTask 'run' not found in root project 'demo'.\n\n" +
	"* Try:\n> Run gradlew tasks to get a list of available tasks.\n> Run with --stacktrace option to get the stack trace.\n\nBUILD FAILED in 3s\n"

func TestGradleTaskNotFound(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"build.gradle": "plugins {\n\tid 'java'\n\tid 'org.springframework.boot' version '3.5.7'\n}\n"}))
	tg := &Target{Lang: "java", Cmd: []string{"./gradlew", "run"}}
	d := Diagnose(tg, &Result{Exit: 1, Out: gradleNoRun})
	if d == nil || !strings.Contains(d.Cause, `no task called "run"`) || len(d.Fixes) != 1 || !d.Fixes[0].Safe {
		t.Fatalf("want the cause and one safe fix:\n%s", upkit.DiagText(d))
	}
	d.Fixes[0].Apply()
	if strings.Join(tg.Cmd, " ") != "./gradlew bootRun" {
		t.Errorf("fix made %v", tg.Cmd)
	}

	// Not Spring Boot: name the command that lists the tasks.
	testkit.InDir(t, testkit.Setup(t, map[string]string{"build.gradle": "plugins { id 'java' }\n"}))
	d = Diagnose(&Target{Lang: "java", Cmd: []string{"./gradlew", "run"}}, &Result{Exit: 1, Out: gradleNoRun})
	if len(d.Fixes) != 0 || !strings.Contains(upkit.DiagText(d), "./gradlew tasks") {
		t.Errorf("want advice only:\n%s", upkit.DiagText(d))
	}
}

// python -m flask, before flask is installed (real, Python 3.13): no exception name in front.
func TestPythonDashMNoModule(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"requirements.txt": "flask\n",
		"app.py": "from flask import Flask\n\napp = Flask(__name__)\n"}))
	d := Diagnose(&Target{Lang: "python", Cmd: []string{"python3", "-m", "flask", "--app", "app", "run"}},
		&Result{Exit: 1, Out: "/usr/bin/python3: No module named flask\n"})
	if d == nil || !strings.Contains(d.Cause, `"flask"`) || len(d.Fixes) != 1 || d.Fixes[0].Does != checks.Installs {
		t.Errorf("want the requirements install:\n%s", upkit.DiagText(d))
	}
}

// Real: ./gradlew bootRun in a Spring Initializr project (Java 17 toolchain) on a machine with
// only Java 21.
func TestGradleToolchainMissing(t *testing.T) {
	out := "FAILURE: Build failed with an exception.\n\n* What went wrong:\nCould not determine the dependencies of task ':bootRun'.\n" +
		"> Could not resolve all dependencies for configuration ':runtimeClasspath'.\n" +
		"   > Failed to calculate the value of task ':compileJava' property 'javaCompiler'.\n" +
		"      > Cannot find a Java installation on your machine (Linux 6.18.44-fc-v5796 amd64) matching: {languageVersion=17, vendor=any vendor, implementation=vendor-specific, nativeImageCapable=false}. Toolchain download repositories have not been configured.\n"
	testkit.InDir(t, testkit.Setup(t, map[string]string{"build.gradle": "java {\n\ttoolchain {\n\t\tlanguageVersion = JavaLanguageVersion.of(17)\n\t}\n}\n"}))
	d := Diagnose(&Target{Lang: "java", Cmd: []string{"./gradlew", "bootRun"}}, &Result{Exit: 1, Out: out})
	text := upkit.DiagText(d)
	for _, w := range []string{"asks for Java 17", "install Java 17", "foojay-resolver-convention"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q:\n%s", w, text)
		}
	}
}
