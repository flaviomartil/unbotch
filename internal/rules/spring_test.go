package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Spring Boot 3.4.1 (mvn spring-boot:run), with spring-boot-starter-data-jpa and the
// PostgreSQL driver but no database settings (real output).
const springNoDatasource = "***************************\nAPPLICATION FAILED TO START\n***************************\n\nDescription:\n\nFailed to configure a DataSource: 'url' attribute is not specified and no embedded datasource could be configured.\n\nReason: Failed to determine a suitable driver class\n\n\nAction:\n\nConsider the following:\n\tIf you want an embedded database (H2, HSQL or Derby), please put it on the classpath.\n\tIf you have database settings to be loaded from a particular profile you may need to activate it (no profiles are currently active).\n\n"

var springPom = "<project><dependencies><dependency><groupId>org.postgresql</groupId><artifactId>postgresql</artifactId></dependency></dependencies></project>\n"

var springCases = []ruleCase{
	{name: "spring datasource, no settings", lang: "java", out: springNoDatasource, want: "spring.datasource.url=jdbc:postgresql://localhost:5432/app",
		files: map[string]string{"pom.xml": springPom, "src/main/resources/application.properties": "spring.application.name=demo\n"}},
	{name: "spring datasource names the driver", lang: "java", out: springNoDatasource, want: "the build includes the PostgreSQL driver",
		files: map[string]string{"pom.xml": springPom}},
	{name: "spring datasource in an inactive profile", lang: "java", out: springNoDatasource, want: `only for the "dev" profile`, fix: "SPRING_PROFILES_ACTIVE=dev",
		files: map[string]string{"pom.xml": springPom, "src/main/resources/application-dev.properties": "spring.datasource.url=jdbc:postgresql://localhost:5432/shop\n"}},
	{name: "spring datasource in yaml profiles", lang: "java", out: springNoDatasource, want: "these profiles set spring.datasource.url: local, test",
		files: map[string]string{"build.gradle": "runtimeOnly 'com.mysql:mysql-connector-j'\n",
			"src/main/resources/application-local.yml": "spring:\n  datasource:\n    url: jdbc:mysql://localhost:3306/shop\n",
			"src/main/resources/application-test.yaml": "spring:\n  datasource:\n    url: jdbc:mysql://localhost:3306/test\n"}},
}

func TestSpringRules(t *testing.T) {
	for _, c := range springCases {
		t.Run(c.name, func(t *testing.T) { checkRule(t, c) })
	}
	if d := springRules(&Target{Lang: "java"}, &Result{Out: "Web server failed to start. Port 8080 was already in use.\n"}); d != nil {
		t.Errorf("another start-up failure isn't this rule's: %s", d.Cause)
	}
}

// The profile fix changes only this run's environment, so it's safe.
func TestSpringProfileFixIsThisRunOnly(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, springCases[2].files))
	tg := &Target{Lang: "java", Cmd: []string{"mvn", "spring-boot:run"}}
	d := Diagnose(tg, &Result{Exit: 1, Out: springNoDatasource})
	if len(d.Fixes) != 1 || !d.Fixes[0].Safe {
		t.Fatalf("one safe fix: %+v", d.Fixes)
	}
	d.Fixes[0].Apply()
	if !tg.HasEnv("SPRING_PROFILES_ACTIVE") || !strings.Contains(strings.Join(tg.Env, " "), "SPRING_PROFILES_ACTIVE=dev") {
		t.Errorf("env: %v", tg.Env)
	}
}
