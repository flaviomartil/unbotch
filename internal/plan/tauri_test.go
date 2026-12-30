package plan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

const tauriConf = `{"productName":"pc-client","build":{"beforeDevCommand":"npm run dev","devUrl":"http://localhost:1420","beforeBuildCommand":"npm run build","frontendDist":"../dist"}}`
const tauriCargo = "[package]\nname = \"pc-client\"\nversion = \"0.1.0\"\n\n[dependencies]\ntauri = { version = \"2\", features = [] }\n"
const tauriVite = "import { defineConfig } from 'vite'\nexport default defineConfig({\n  server: {\n    port: 1420,\n    strictPort: true,\n  },\n})\n"

// A Tauri app is one program: its own dev command starts the page's dev server and the window.
func TestScanTauri(t *testing.T) {
	for _, c := range []struct {
		name, pkg, lock, run string
	}{
		{"create-tauri-app", `{"name":"pc-client","scripts":{"dev":"vite","build":"tsc && vite build","tauri":"tauri"},"devDependencies":{"@tauri-apps/cli":"^2","vite":"^7"}}`, "package-lock.json", "npm run tauri dev"},
		{"a script of its own", `{"scripts":{"dev":"vite","tauri":"tauri","tauri:dev":"tauri dev"},"devDependencies":{"@tauri-apps/cli":"^2","vite":"^7"}}`, "pnpm-lock.yaml", "pnpm run tauri:dev"},
		{"dev starts it already", `{"scripts":{"dev":"tauri dev","web":"vite"},"devDependencies":{"@tauri-apps/cli":"^2","vite":"^7"}}`, "package-lock.json", "npm run dev"},
		{"only the package", `{"scripts":{"dev":"vite"},"devDependencies":{"@tauri-apps/cli":"^2","vite":"^7"}}`, "package-lock.json", "npx tauri dev"},
		{"only the package, pnpm", `{"scripts":{"dev":"vite"},"devDependencies":{"@tauri-apps/cli":"^2","vite":"^7"}}`, "pnpm-lock.yaml", "pnpm exec tauri dev"},
	} {
		t.Run(c.name, func(t *testing.T) {
			pl := ScanProject(testkit.Setup(t, map[string]string{
				"pc-client/package.json": c.pkg, "pc-client/" + c.lock: "", "pc-client/vite.config.ts": tauriVite,
				"pc-client/src-tauri/tauri.conf.json": tauriConf, "pc-client/src-tauri/Cargo.toml": tauriCargo,
				"pc-client/src-tauri/src/main.rs": "fn main() { app_lib::run() }\n",
			}))
			if len(pl.Parts) != 1 {
				t.Fatalf("a Tauri app is one part:\n%s", pl.RunMD())
			}
			if p := pl.Parts[0]; p.Folder != "pc-client" || p.Run != c.run || p.Port != 1420 || p.Build != "" {
				t.Errorf("want %s on 1420 in pc-client, no build:\n%s", c.run, pl.RunMD())
			}
		})
	}
}

// With no package.json beside it, Tauri's command comes from Cargo.
func TestScanTauriWithoutNode(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{"ui/index.html": "<h1>hi</h1>",
		"src-tauri/tauri.conf.json": `{"build":{"frontendDist":"../ui"}}`, "src-tauri/Cargo.toml": tauriCargo, "src-tauri/src/main.rs": "fn main() {}\n"}))
	if len(pl.Parts) != 1 || pl.Parts[0].Run != "cargo tauri dev" || pl.Parts[0].Build != "" {
		t.Errorf("want cargo tauri dev:\n%s", pl.RunMD())
	}
}

// Tauri's dev command runs beforeDevCommand, so a yes covers that too, and a change asks again.
func TestTrustCoversTauriDevCommand(t *testing.T) {
	text := "# x\n\n## pc\n- folder: pc\n- run: npm run tauri dev\n"
	dir := testkit.Setup(t, map[string]string{"pc/package.json": `{"scripts":{"dev":"vite","tauri":"tauri"}}`, "pc/src-tauri/tauri.conf.json": tauriConf})
	pl, _ := ParseRunMD(text)
	m := pl.leadsTo(dir)
	if m["pc/src-tauri/tauri.conf.json beforeDevCommand"] != "npm run dev" || m["pc/package.json dev"] != "vite" {
		t.Errorf("leads to %q", m)
	}
	before := TrustHash(dir, text)
	conf := `{"build":{"beforeDevCommand":{"script":"node other.js","cwd":".."}}}`
	if err := os.WriteFile(filepath.Join(dir, "pc", "src-tauri", "tauri.conf.json"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	if TrustHash(dir, text) == before {
		t.Error("a changed beforeDevCommand must ask again")
	}
}
