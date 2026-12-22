package apps

import (
	"os"
	"path/filepath"
	"testing"
)

func layout(t *testing.T, system string) Layout {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return Layout{OS: system, Home: home, Config: filepath.Join(home, "config"), Cache: filepath.Join(home, "cache"), Data: filepath.Join(home, "data")}
}

func createDirs(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.MkdirAll(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLinuxGroups(t *testing.T) {
	l := layout(t, "linux")
	createDirs(t, l.Home, "config/Code", "cache/Code", "data/Code", "data/Trash", "data/fonts", "cache/.private", "snap/Code", ".var/app/org.example.App")
	if err := os.WriteFile(filepath.Join(l.Config, "settings.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	g := Catalog(l)
	if len(g) != 3 || g[0].Name != "Code" || len(g[0].Parts) != 3 || g[0].Parts[2].Category != "cache" ||
		g[1].Name != "Flatpak · org.example.App" || g[2].Name != "Snap · Code" {
		t.Fatalf("%+v", g)
	}
	l.Data = l.Config
	if got := Catalog(l); len(got[0].Parts) != 2 {
		t.Fatal("duplicate root counted", got)
	}
}

func TestWindowsGroups(t *testing.T) {
	l := layout(t, "windows")
	createDirs(t, l.Home, "config/Code", "cache/Programs/Microsoft VS Code", "cache/Packages/Code", "cache/Temp", "cache/Google/Chrome/User Data", "cache/Google/Other", "config/Tencent/WXWork", "cache/Tencent/WXWork", "config/Tencent/WeChat", "cache/Tencent/Unrelated")
	g := Catalog(l)
	byName := map[string][]Part{}
	for _, group := range g {
		byName[group.Name] = group.Parts
	}
	if len(g) != 5 || len(byName["Code"]) != 2 || byName["Code"][1].Category != "binary" ||
		len(byName["Windows 包 · Code"]) != 1 || len(byName["企业微信"]) != 2 ||
		len(byName["微信"]) != 1 || len(byName["Google Chrome"]) != 1 ||
		byName["Google Chrome"][0].Path != filepath.Join(l.Cache, "Google/Chrome/User Data") {
		t.Fatal(g)
	}
}

func TestLinkedProfilesSkipped(t *testing.T) {
	l := layout(t, "linux")
	createDirs(t, l.Home, "config", "outside")
	if err := os.Symlink(filepath.Join(l.Home, "outside"), filepath.Join(l.Config, "profile")); err != nil {
		t.Skip(err)
	}
	if g := Catalog(l); len(g) != 0 {
		t.Fatal(g)
	}
}
