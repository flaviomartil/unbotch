package plan

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

const webProject = `<Project Sdk="Microsoft.NET.Sdk.Web"><PropertyGroup><TargetFramework>net10.0</TargetFramework></PropertyGroup>%</Project>`

// launchSettings.json as `dotnet new webapi` writes it (SDK 10.0.405), byte order mark and all.
const launch = "\ufeff" + `{"profiles":{"http":{"commandName":"Project","applicationUrl":"http://localhost:5241"},"https":{"commandName":"Project","applicationUrl":"https://localhost:7051;http://localhost:5241"}}}`

func TestDotnetPlans(t *testing.T) {
	pkg := func(p string) string {
		return strings.Replace(webProject, "%", `<ItemGroup><PackageReference Include="`+p+`" Version="9.0.0" /></ItemGroup>`, 1)
	}
	for _, c := range []struct {
		name      string
		files     map[string]string
		want, not []string
	}{
		{"web api", map[string]string{"Shop.csproj": pkg("X"), "Properties/launchSettings.json": launch, "Program.cs": ""},
			[]string{"install dotnet restore", "run dotnet run", "port 5241 from Properties/launchSettings.json"}, []string{"needs", "support"}},
		{"solution with a library and tests", map[string]string{"Shop.sln": "", "src/Shop/Shop.csproj": pkg("X"), "src/Core/Core.csproj": `<Project Sdk="Microsoft.NET.Sdk"></Project>`,
			"tests/Shop.Tests/Shop.Tests.csproj": `<Project Sdk="Microsoft.NET.Sdk"><ItemGroup><PackageReference Include="Microsoft.NET.Test.Sdk" Version="17" /></ItemGroup></Project>`},
			[]string{"folder src/Shop", "run dotnet run", "Libraries, nothing to run: src/Core"}, []string{"folder tests", "support", "says how"}},
		{"console app", map[string]string{"a.csproj": `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType></PropertyGroup></Project>`}, []string{"run dotnet run"}, []string{"port"}},
		{"two in one folder", map[string]string{"a.csproj": pkg("X"), "b.csproj": `<Project Sdk="Microsoft.NET.Sdk"></Project>`}, []string{"run dotnet run --project a.csproj"}, nil},
		{"postgres by its connection string", map[string]string{"a.csproj": pkg("Npgsql.EntityFrameworkCore.PostgreSQL"), "appsettings.json": `{"ConnectionStrings":{"Db":"Host=localhost;Port=5433;Database=shop;Username=u;Password=secret1"}}`},
			[]string{"needs postgres:5433", "appsettings.json"}, []string{"secret1"}},
		{"sql server", map[string]string{"a.csproj": pkg("Microsoft.EntityFrameworkCore.SqlServer"), "appsettings.json": `{"ConnectionStrings":{"Db":"Server=localhost,1433;Database=shop;User Id=sa;Password=x"}}`}, []string{"needs sqlserver"}, nil},
		{"sqlite", map[string]string{"a.csproj": pkg("Microsoft.EntityFrameworkCore.Sqlite"), "appsettings.json": `{"ConnectionStrings":{"Db":"Data Source=app.db"}}`}, []string{"run dotnet run"}, []string{"needs"}},
		{"migrations", map[string]string{"a.csproj": pkg("Microsoft.EntityFrameworkCore.Sqlite"), "Migrations/1_Init.cs": "", "Program.cs": ""}, []string{"setup dotnet ef database update"}, nil},
		{"migrations it runs itself", map[string]string{"a.csproj": pkg("Microsoft.EntityFrameworkCore.Sqlite"), "Migrations/1_Init.cs": "", "Program.cs": "db.Database.Migrate();\n"}, nil, []string{"setup"}},
		{"aspire starts the rest", map[string]string{"src/AppHost/AppHost.csproj": `<Project Sdk="Aspire.AppHost.Sdk/13.6.5"><ItemGroup><ProjectReference Include="..\Web\Web.csproj" /><ProjectReference Include="..\Shared\Shared.csproj" IsAspireProjectResource="false" /></ItemGroup></Project>`,
			"src/Web/Web.csproj": pkg("X"), "src/Shared/Shared.csproj": `<Project Sdk="Microsoft.NET.Sdk"></Project>`, "src/Other/Other.csproj": pkg("X")},
			[]string{"folder src/AppHost", "it starts src/Web too", "folder src/Other"}, []string{"folder src/Web"}},
		{"aspire names them by path", map[string]string{"src/AppHost/AppHost.csproj": `<Project Sdk="Microsoft.NET.Sdk"><OutputType>Exe</OutputType><PackageReference Include="Aspire.Hosting.AppHost" /></Project>`,
			"src/AppHost/AppHost.cs": "var a = builder.AddDotnetProject(\"api\", \"../Api\");\nbuilder.AddDotnetProject(\"web\", \"../Web/Web.csproj\");\nbuilder.AddJavaScriptApp(\"ui\", \"./../ui\");\n",
			"src/Web/Web.csproj":     pkg("X"), "src/Api/Api.csproj": pkg("X"), "src/ui/package.json": `{"scripts":{"start":"vite"}}`},
			[]string{"folder src/AppHost", "it starts src/Api, src/Web, src/ui too"}, []string{"folder src/Web", "folder src/Api", "folder src/ui"}},
		{"tests by their SDK or folder", map[string]string{"src/Web/Web.csproj": pkg("X"), "tests/A/A.csproj": `<Project Sdk="MSTest.Sdk"></Project>`, "tests/Host/Host.csproj": pkg("X"), "src/B/B.csproj": `<Project Sdk="MSTest.Sdk"><OutputType>Exe</OutputType></Project>`},
			[]string{"folder src/Web"}, []string{"folder tests", "folder src/B"}},
		{"a cache in a shared library", map[string]string{"Tool/Tool.csproj": strings.Replace(webProject, "%", `<ItemGroup><ProjectReference Include="../Core/Core.csproj" /></ItemGroup>`, 1),
			"Core/Core.csproj": `<Project Sdk="Microsoft.NET.Sdk"><PackageReference Include="RabbitMQ.Client" /><PackageReference Include="Npgsql" /></Project>`}, []string{"needs postgres from"}, []string{"rabbitmq"}},
		{"blazor served by its web project", map[string]string{"Web/Web.csproj": strings.Replace(webProject, "%", `<ItemGroup><ProjectReference Include="../Admin/Admin.csproj" /></ItemGroup>`, 1), "Admin/Admin.csproj": `<Project Sdk="Microsoft.NET.Sdk.BlazorWebAssembly"></Project>`},
			[]string{"folder Web", "it serves Admin too"}, []string{"folder Admin"}},
		{"the database package is in a library", map[string]string{"Web/Web.csproj": strings.Replace(webProject, "%", `<ItemGroup><ProjectReference Include="..\Infra\Infra.csproj" /></ItemGroup>`, 1),
			"Infra/Infra.csproj":   `<Project Sdk="Microsoft.NET.Sdk"><ItemGroup><PackageReference Include="Npgsql.EntityFrameworkCore.PostgreSQL" /><ProjectReference Include="..\Web\Web.csproj" /></ItemGroup></Project>`,
			"Web/appsettings.json": `{"ConnectionStrings":{"Db":"Host=localhost;Port=5433;Database=shop"}}`}, []string{"needs postgres:5433"}, nil},
		{"benchmarks, fuzzing and phone apps", map[string]string{"Web/Web.csproj": pkg("X"), "perf/Bench/Bench.csproj": strings.Replace(pkg("BenchmarkDotNet"), ".Web", "", 1) + "<OutputType>Exe</OutputType>",
			"fuzz/F/F.csproj": pkg("SharpFuzz"), "Phone/Phone.csproj": `<Project Sdk="Microsoft.NET.Sdk"><OutputType>Exe</OutputType><UseMaui>true</UseMaui></Project>`}, []string{"folder Web"}, []string{"folder perf", "folder fuzz", "folder Phone"}},
		{"a README that shows how to add a migration", map[string]string{"a.csproj": pkg("X"), "README.md": "## Setup\n\n```\ndotnet ef migrations add MigrationName\ndotnet run\n```\n"}, []string{"run dotnet run"}, []string{"migrations add"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := ScanProject(testkit.Setup(t, c.files)).Explain()
			got := strings.Join(strings.Fields(raw), " ")
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q:\n%s", w, raw)
				}
			}
			for _, n := range c.not {
				if strings.Contains(got, n) {
					t.Errorf("shouldn't have %q:\n%s", n, raw)
				}
			}
		})
	}
}
