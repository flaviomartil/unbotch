package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

const parentPom = "<project><groupId>cn.lili</groupId><artifactId>lilishop</artifactId><modules><module>framework</module><module>buyer-api</module></modules></project>"

// Errors met on public projects on 2026-12-30, in the real-projects workflow's logs.
var realBuildCases = []ruleCase{
	{name: "maven sibling, cached", lang: "java", out: "[ERROR] Failed to execute goal on project buyer-api: Could not resolve dependencies for project cn.lili:buyer-api:jar:5.1.1\n[ERROR] \tcn.lili:framework:jar:5.1.1 was not found in https://repo.maven.apache.org/maven2 during a previous attempt. This failure was cached in the local repository and resolution is not reattempted until the update interval of central has elapsed or updates are forced\n",
		want: "framework is another module of this project", fix: "install -DskipTests", files: map[string]string{"pom.xml": parentPom, "framework/pom.xml": "<project><artifactId>framework</artifactId></project>"}},
	{name: "maven sibling, snapshot", lang: "java", out: "[ERROR] \tCould not find artifact org.mybatis.spring.boot:mybatis-spring-boot-autoconfigure:jar:4.2.0-SNAPSHOT in spring-snapshot (https://repo.spring.io/snapshot)\n",
		want: "mybatis-spring-boot-autoconfigure is another module of this project", fix: "install -DskipTests", files: map[string]string{"pom.xml": strings.ReplaceAll(parentPom, "framework", "auto"), "auto/pom.xml": "<project><artifactId>mybatis-spring-boot-autoconfigure</artifactId></project>"}},
	{name: "maven artifact nobody has", lang: "java", out: "[ERROR] \tcom.acme:thing:jar:9.9.9 was not found in https://repo.maven.apache.org/maven2 during a previous attempt. This failure was cached in the local repository and resolution is not reattempted until\n",
		want: "-U", files: map[string]string{"pom.xml": parentPom}},
	{name: "no spring-boot plugin", lang: "java", out: "[ERROR] No plugin found for prefix 'spring-boot' in the current project and in the plugin groups [org.apache.maven.plugins, org.codehaus.mojo] available from the repositories [local (/home/runner/.m2/repository)]\n",
		want: "spring-boot-maven-plugin"},
	{name: "no main class", lang: "java", out: "[ERROR] Failed to execute goal org.springframework.boot:spring-boot-maven-plugin:4.2.2-SNAPSHOT:run (default-cli) on project spring-cloud-netflix-eureka-client: Unable to find a suitable main class, please add a 'mainClass' property -> [Help 1]\n",
		want: "spring-cloud-netflix-eureka-client has no main class"},
	{name: "maven too old", lang: "java", out: "[ERROR] Failed to execute goal net.revelc.code.formatter:formatter-maven-plugin:2.29.0:format (default) on project feat-243: The plugin net.revelc.code.formatter:formatter-maven-plugin:2.29.0 requires Maven version 3.6.3 -> [Help 1]\n",
		want: "formatter-maven-plugin needs Maven 3.6.3 or newer"},
	{name: "lombok on a new java", lang: "java", out: "[ERROR] Failed to execute goal org.apache.maven.plugins:maven-compiler-plugin:3.16.0:compile (default-compile) on project framework: Fatal error compiling: java.lang.ExceptionInInitializerError: com.sun.tools.javac.code.TypeTag :: UNKNOWN -> [Help 1]\n",
		want: "Lombok"},
	{name: "gradle on a new java", lang: "java", out: "FAILURE: Build failed with an exception.\n\n* What went wrong:\n25.0.5.1\n\n* Try:\n> Run with --stacktrace option to get the stack trace.\n",
		want: "this project's Gradle can't run on Java 25"},
	{name: "groovy on a new java", lang: "java", out: "Caused by: java.lang.ExceptionInInitializerError: Exception java.lang.NoClassDefFoundError: Could not initialize class org.codehaus.groovy.vmplugin.v7.Java7 [in thread \"restartedMain\"]\n",
		want: "Groovy"},
	{name: "a maven server that's gone", lang: "java", out: "         > Could not GET 'https://maven.pkg.jetbrains.space/kotlin/p/dokka/dev/a-9.2.0.pom'.\n            > maven.pkg.jetbrains.space: Name or service not known\n",
		want: "maven.pkg.jetbrains.space"},

	{name: ".NET Framework off Windows", lang: "dotnet", out: "/usr/share/dotnet/sdk/11.0.101/Sdks/Microsoft.NET.Sdk/targets/Microsoft.NET.Sdk.targets(1474,5): error NETSDK1243: Project 'Asp.Versioning.WebApi.Tests' targets .NET Framework, which can only be run on Windows. Either run the project on Windows\n",
		want: "Asp.Versioning.WebApi.Tests is for .NET Framework"},
	{name: "nuget no version", lang: "dotnet", out: "/app/A.csproj : error NU1015: The following PackageReference item(s) do not have a version specified: PeopleInSpace.Kotlin\n",
		want: "PeopleInSpace.Kotlin has no version"},

	{name: "composer locked to an old php", lang: "php", out: "  Problem 6\n    - webmozart/assert is locked to version 1.3.0 and an update of this package was not requested.\n    - webmozart/assert 1.3.0 requires php ^5.3.3 || ^7.0 -> your php version (8.5.4) does not satisfy that requirement.\n",
		want: "need PHP ^5.3.3 || ^7.0, and this is PHP 8.5.4"},
	{name: "artisan has no test", lang: "php", out: "\n  Command \"test\" is not defined.\n\n  Did you mean one of these?\n      make:test\n", want: "vendor/bin/phpunit"},
	{name: "pest", lang: "php", out: "An error occurred inside PHPUnit.\n\nMessage:  Pest must be run through its own binary. Please run [./vendor/bin/pest] instead.\n", want: "Pest"},
	{name: "no phpunit", lang: "php", out: "Could not open input file: vendor/bin/phpunit\n", want: "there's no vendor/bin/phpunit"},

	{name: "erlang in parts", lang: "elixir", out: "** (Mix) Could not start application ssh: could not find application file: ssh.app\n", want: "erlang-ssh"},
	{name: "ruby file", lang: "ruby", out: "/app/bin/spring:10:in `read': No such file or directory @ rb_sysopen - /app/Gemfile.lock (Errno::ENOENT)\n", want: "/app/Gemfile.lock"},
	{name: "no display", lang: "node", out: "[4601:1230/080023.545671:ERROR:ui/ozone/platform/x11/ozone_platform_x11.cc:257] Missing X server or $DISPLAY\n[4601:1230/080023.545707:ERROR:ui/aura/env.cc:262] The platform failed to initialize.  Exiting.\n", want: "xvfb-run"},
	{name: "yarn file dependency", lang: "node", out: "error Package \"phoenix\" refers to a non-existing file '\"/home/me/project/deps/phoenix\"'.\n", want: "mix deps.get"},
	{name: "dns on systemd-resolved", lang: "go", out: "2026/12/30 07:50:54 error connecting to DB: dial tcp: lookup db on 127.0.0.53:53: server misbehaving\n", want: "db"},
}

func TestRealBuilds(t *testing.T) {
	for _, c := range realBuildCases {
		for _, lang := range []string{c.lang, ""} {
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
			fixes := ""
			for _, f := range d.Fixes {
				fixes += f.Desc + "\n"
			}
			if !strings.Contains(text, c.want) || strings.Contains(text, "I don't recognise") {
				t.Errorf("%s (lang %q): want %q in:\n%s\n%s", c.name, lang, c.want, text, fixes)
			}
			if !strings.Contains(fixes, c.fix) || c.fix == "" && fixes != "" {
				t.Errorf("%s (lang %q): fixes %q, want %q", c.name, lang, fixes, c.fix)
			}
		}
	}
}
