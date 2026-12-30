package rules

import (
	"testing"
)

// Real output of the .NET SDK 10.0.405 on small projects made for it (2026-12-29), paths shortened.
var dotnetCases = []ruleCase{
	{name: "name not in scope", lang: "dotnet", out: "Program.cs(1,19): error CS0103: The name 'nme' does not exist in the current context [/app/a.csproj]\n\nThe build failed. Fix the build errors and run again.\n", want: "nothing here is called nme", files: map[string]string{"Program.cs": "Console.WriteLine(nme);\n"}},
	{name: "missing using or package", lang: "dotnet", out: "/app/Program.cs(1,7): error CS0246: The type or namespace name 'Newtonsoft' could not be found (are you missing a using directive or an assembly reference?) [/app/a.csproj]\n", want: "dotnet add package"},
	{name: "syntax", lang: "dotnet", out: "/app/Program.cs(1,10): error CS1003: Syntax error, ',' expected [/app/a.csproj]\n", want: "syntax error"},
	{name: "any other compile error", lang: "dotnet", out: "/app/Program.cs(4,5): error CS0029: Cannot implicitly convert type 'string' to 'int' [/app/a.csproj]\n", want: "Cannot implicitly convert type 'string' to 'int'"},
	{name: "no project here", lang: "dotnet", out: "Couldn't find a project to run. Ensure a project exists in /app, or pass the path to the project using --project.\n", want: "dotnet run --project src/Shop", files: map[string]string{"src/Shop/Shop.csproj": `<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`}},
	{name: "two projects here", lang: "dotnet", out: "Specify which project file to use because /app contains more than one project file.\n", want: "dotnet run --project a.csproj", files: map[string]string{"a.csproj": "", "b.csproj": ""}},
	{name: "SDK too old for the target", lang: "dotnet", out: "/usr/share/dotnet/sdk/10.0.405/Sdks/Microsoft.NET.Sdk/targets/Microsoft.NET.TargetFrameworkInference.targets(184,5): error NETSDK1045: The current .NET SDK does not support targeting .NET 12.0.  Either target .NET 10.0 or lower, or use a version of the .NET SDK that supports .NET 12.0. Download the .NET SDK from https://aka.ms/dotnet/download [/app/a.csproj]\n", want: "the project targets .NET 12.0"},
	{name: "global.json", lang: "dotnet", out: "The command could not be loaded, possibly because:\n  * You intended to execute a .NET application:\n      The application 'run' does not exist or is not a managed .dll or .exe.\n  * You intended to execute a .NET SDK command:\n      A compatible .NET SDK was not found.\n\nRequested SDK version: 8.0.100\nglobal.json file: /app/global.json\n\nInstalled SDKs:\n\n10.0.405 [/usr/share/dotnet/sdk]\n", want: "global.json asks for the .NET SDK 8.0.100"},
	{name: "runtime missing", lang: "dotnet", out: "You must install or update .NET to run this application.\n\nApp: /app/bin/Debug/net8.0/old\nArchitecture: x64\nFramework: 'Microsoft.NETCore.App', version '8.0.0' (x64)\n.NET location: /usr/share/dotnet\n\nThe following frameworks were found:\n  10.0.16 at [/usr/share/dotnet/shared/Microsoft.NETCore.App]\n", want: "DOTNET_ROLL_FORWARD=Major"},
	{name: "no such package", lang: "dotnet", out: "/app/a.csproj : error NU1101: Unable to find package Newtonsoft.Jsonn. No packages exist with this id in source(s): nuget.org\n", want: "NuGet has no package called Newtonsoft.Jsonn"},
	{name: "no such version", lang: "dotnet", out: "/app/a.csproj : error NU1102: Unable to find package Newtonsoft.Json with version (>= 99.0.0)\n/app/a.csproj : error NU1102:   - Found 86 version(s) in nuget.org [ Nearest version: 14.0.1-beta2 ]\n", want: "the nearest is 14.0.1-beta2"},
	{name: "null reference", lang: "dotnet", out: "Unhandled exception. System.NullReferenceException: Object reference not set to an instance of an object.\n   at Program.<<Main>$>g__Go|0_0(String x) in /app/Program.cs:line 2\n   at Program.<Main>$(String[] args) in /app/Program.cs:line 3\n", want: "something is null"},
	{name: "no connection string", lang: "dotnet", out: "Unhandled exception. System.InvalidOperationException: The ConnectionString property has not been initialized.\n   at Npgsql.ThrowHelper.ThrowInvalidOperationException(String message)\n   at Program.<Main>$(String[] args) in /app/Program.cs:line 3\n", want: "connection string is empty"},
	{name: "sql server not there", lang: "dotnet", out: "Unhandled exception. Microsoft.Data.SqlClient.SqlException (0x80131904): A network-related or instance-specific error occurred while establishing a connection to SQL Server. The server was not found or was not accessible. Verify that the instance name is correct and that SQL Server is configured to allow remote connections. (provider: TCP Provider, error: 40 - Could not open a connection to SQL Server: Could not open a connection to SQL Server)\n   at Program.<Main>$(String[] args) in /app/Program.cs:line 3\n", want: "SQL Server didn't answer"},
	{name: "postgres not there", lang: "dotnet", out: "Unhandled exception. Npgsql.NpgsqlException (0x80004005): Failed to connect to 127.0.0.1:5999\n ---> System.Net.Sockets.SocketException (111): Connection refused\n   at Npgsql.NpgsqlConnection.Open()\n", want: "127.0.0.1:5999", fix: "?"},
	{name: "developer certificate", lang: "dotnet", out: "Unhandled exception. System.InvalidOperationException: Unable to configure HTTPS endpoint. No server certificate was specified, and the default developer certificate could not be found or is out of date.\nTo generate a developer certificate run 'dotnet dev-certs https'. To trust the certificate (Windows and macOS only) run 'dotnet dev-certs https --trust'.\n", want: "dotnet dev-certs https"},
	{name: "dotnet ef", lang: "dotnet", out: "Possible reasons for this include:\n  * You misspelled a built-in dotnet command.\n  * You intended to execute a .NET program, but dotnet-ef does not exist.\n  * You intended to run a global tool, but a dotnet-prefixed executable with this name could not be found on the PATH.\nCould not execute because the specified command or file was not found.\n", want: "dotnet tool install --global dotnet-ef"},
	{name: "dotnet ef in the project's tools", lang: "dotnet", out: "  * You intended to execute a .NET program, but dotnet-ef does not exist.\nCould not execute because the specified command or file was not found.\n", want: "dotnet tool restore", files: map[string]string{".config/dotnet-tools.json": `{"tools":{"dotnet-ef":{"version":"10.0.0"}}}`}},
	{name: "port taken", lang: "dotnet", out: "Unhandled exception. System.IO.IOException: Failed to bind to address http://127.0.0.1:59241: address already in use.\n ---> Microsoft.AspNetCore.Connections.AddressInUseException: Address already in use\n", want: "port 59241", fix: "?"},
}

func TestDotnetRules(t *testing.T) {
	for _, c := range dotnetCases {
		t.Run(c.name, func(t *testing.T) { checkRule(t, c) })
		t.Run(c.name+", language unknown", func(t *testing.T) { c.lang = ""; checkRule(t, c) })
	}
}

func TestDotnetQuiet(t *testing.T) {
	for _, out := range []string{
		"/app/a.csproj : warning NU1903: Package 'X' 9.0.0 has a known high severity vulnerability, https://github.com/advisories/GHSA-846f\n",
		"Program.cs(3,8): warning CS8602: Dereference of a possibly null reference. [/app/a.csproj]\n",
		"info: Microsoft.Hosting.Lifetime[14]\n      Now listening on: http://localhost:5241\n",
	} {
		if d := firstMatch(&Target{Lang: "dotnet"}, &Result{Exit: 1, Out: out}); known(d) {
			t.Errorf("%q: %s", out, d.Cause)
		}
	}
}
