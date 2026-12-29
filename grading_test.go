package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeGradeFixture(t *testing.T, p, value string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(value), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestGradeArchiveProofAndRecheck(t *testing.T) {
	home := testDisk(t).home
	dir := filepath.Join(home, "Downloads", "bundle")
	writeGradeFixture(t, filepath.Join(dir, "first"), "alpha")
	writeGradeFixture(t, filepath.Join(dir, "second"), "alpha")
	f, err := os.Create(dir + ".zip")
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, name := range []string{"bundle/file1", "bundle/file2"} {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte("alpha")); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	f.Close()
	tk := archiveTicket{folder: dir, item: ArchiveItem{Path: dir + ".zip", Eligible: true, Kind: "archive"}}
	if grade := archiveGrade(t.Context(), &tk); grade != recommended {
		t.Fatal(grade, tk)
	}
	writeGradeFixture(t, filepath.Join(dir, "second"), "other")
	if grade := archiveGrade(t.Context(), &tk); grade != keep || tk.item.Eligible {
		t.Fatal(grade, tk)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, e := verifyArchive(ctx, dir+".zip", dir); e == nil {
		t.Fatal("accepted cancelled verification")
	}
}
func TestGradeBusyAndProtected(t *testing.T) {
	s := &inspection{opened: func() (func(string) bool, error) { return func(p string) bool { return p == "busy" }, nil }, protected: func(p string) bool { return p == "private" }}
	for _, p := range []string{"busy", "private"} {
		ok, r := true, ""
		if level := s.assess(p, &ok, &r, recommended); level != keep || ok || r == "" {
			t.Fatal(p, level, ok, r)
		}
	}
	s.opened = func() (func(string) bool, error) { return nil, unverified }
	ok, r := true, ""
	if level := s.assess("idle", &ok, &r, recommended); level != review {
		t.Fatal(level)
	}
}
func TestGradeProjectPins(t *testing.T) {
	home := testDisk(t).home
	for f, c := range map[string]string{"work/example/.nvmrc": "v20.2", "Projects/example/.venv/pyvenv.cfg": "version_info = 3.11.15", "work/example/rust-toolchain.toml": "[toolchain]\nchannel = \"1.95.0\"", "work/example/go.mod": "module test\ngo 1.25.0", "work/example/.tool-versions": "ruby 3.3.1", "work/example/node_modules/.node-version": "22"} {
		writeGradeFixture(t, filepath.Join(home, f), c)
	}
	pins, w := projectPins(t.Context(), home, "")
	if w != 0 {
		t.Fatal(w)
	}
	for tool, v := range map[string]string{"Node.js": "v20.2.1", "Python": "cpython-3.11.15-macos-aarch64-none", "Rust": "1.95.0-aarch64-apple-darwin", "Ruby": "3.3.1", "Go": "go1.25.0"} {
		i := ToolchainItem{Eligible: true, Runtime: tool, Version: v, Command: "uninstall"}
		protectPins(pins, &i)
		if i.Eligible || i.Command != "" {
			t.Fatal(i, pins)
		}
	}
	for _, v := range []string{"v20.20.0", "v22.0.0"} {
		i := ToolchainItem{Eligible: true, Runtime: "Node.js", Version: v}
		protectPins(pins, &i)
		if !i.Eligible {
			t.Fatal(i)
		}
	}
}
func TestGradeSummary(t *testing.T) {
	d := testDisk(t)
	writeGradeFixture(t, filepath.Join(d.home, "Downloads", "Example.dmg"), strings.Repeat("a", 6<<20))
	writeGradeFixture(t, filepath.Join(d.home, ".codex", "visualizations", "original.png"), strings.Repeat("b", 32768))
	r, err := d.SpaceCheckup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if r.RecommendedBytes+r.ReviewBytes != r.ActionableBytes || r.KeepBytes <= 0 || r.ReviewBytes <= 0 {
		t.Fatal(r)
	}
	for _, c := range r.Categories {
		if !c.InfoOnly && (c.RecommendedBytes+c.ReviewBytes != c.ActionableBytes || c.ActionableBytes+c.KeepBytes != c.TotalBytes) {
			t.Fatal(c)
		}
	}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), d.home) {
		t.Fatal("checkup should not include paths")
	}
}
func TestGradeMacInstallerAndUpdater(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Mac bundles")
	}
	home := testDisk(t).home
	writeGradeFixture(t, filepath.Join(home, "Applications", "Demo App.app", "Contents", "Info.plist"), `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>2.10.0</string></dict></plist>`)
	for name, want := range map[string]string{"Demo-App-2.9.0-arm64.dmg": recommended, "DemoAppMac_V2.10.0_mac.dmg": recommended, "DemoApp-3.0.dmg": review, "DemoBackup.dmg": review} {
		item := InstallerItem{Eligible: true, Ext: "dmg", Name: name}
		if got := installerGrade(t.Context(), home, &item); got != want {
			t.Fatal(got, want, item)
		}
	}
	root := filepath.Join(home, "Library/Caches/demo-updater")
	file := filepath.Join(root, "pending", "Demo-App-2.10.0-arm64.zip")
	writeGradeFixture(t, file, "test")
	writeGradeFixture(t, filepath.Join(root, "update.zip"), "test")
	item := AIModelItem{Path: root, Provider: "Demo App", Eligible: true}
	if g := updaterGrade(t.Context(), &item); g != recommended {
		t.Fatal(g, item)
	}
	if e := os.Rename(file, filepath.Join(root, "pending", "Demo-App-2.11.0-arm64.zip")); e != nil {
		t.Fatal(e)
	}
	if g := updaterGrade(t.Context(), &item); g != keep || item.Eligible {
		t.Fatal(g, item)
	}
}

func TestGradeDeveloperBusy(t *testing.T) {
	d := testDisk(t)
	path := sampleCache(t, d)
	ctx := context.WithValue(t.Context(), inspectKey{}, &inspection{opened: func() (func(string) bool, error) { return func(p string) bool { return p == path }, nil }})
	r, err := d.DeveloperCaches(ctx)
	if err != nil || len(r.Groups) == 0 || r.Groups[0].BusyCount != 1 || r.Groups[0].Eligible[7].Count != 0 {
		t.Fatal(r, err)
	}
}
