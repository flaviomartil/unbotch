package rules

import (
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestPortFromEnv(t *testing.T) {
	for _, c := range []struct {
		name, src, env string
		want           bool
	}{
		{"os.Getenv", `port := os.Getenv("PORT")`, "", true},
		{"a helper", `Port: getEnv("PORT", "8080"),`, "PORT=8080\n", true},
		{"another helper", `Port: envOr("PORT", "8080"),`, "", true},
		{"a struct tag", "Port string `env:\"PORT\" envDefault:\"8080\"`", "", true},
		{"setting it", `os.Setenv("PORT", "8080")`, "", false},
		{"another name", `getEnv("DB_PORT", "5432")`, "", false},
		{"godotenv.Load keeps what's set", "godotenv.Load()\nport := os.Getenv(\"PORT\")", "PORT=8080\n", true},
		{"godotenv.Overload lets .env win", "godotenv.Overload()\nport := os.Getenv(\"PORT\")", "PORT=8080\n", false},
		{"Overload with no PORT in .env", "godotenv.Overload()\nport := os.Getenv(\"PORT\")", "A=1\n", true},
		{"viper with the environment", "viper.AutomaticEnv()\nport := viper.GetString(\"PORT\")", "PORT=8080\n", true},
		{"viper reading only its file", "viper.ReadInConfig()\nport := viper.GetString(\"PORT\")", "PORT=8080\n", false},
	} {
		dir := testkit.Setup(t, map[string]string{"cmd/app/main.go": "package main\n\n" + c.src + "\n", ".env": c.env})
		if f, _ := PortFromEnv(dir); (f != "") != c.want {
			t.Errorf("%s: found %q, want found %v", c.name, f, c.want)
		}
	}
}
