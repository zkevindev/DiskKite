package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestExternalDependencies(t *testing.T) {
	d := testDisk(t)
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	writeGradeFixture(t, filepath.Join(d.home, ".rustup/settings.toml"), "[overrides]\n\"/external/repo\" = \"1.95.0-aarch64-apple-darwin\"")
	writeGradeFixture(t, filepath.Join(root, "app/.github/workflows/ci.yml"), "  docker run --name db "+string(rune(92))+"\n --ulimit nofile=64000:64000 mongo:8.0")
	writeGradeFixture(t, filepath.Join(root, "app/Dockerfile"), "FROM --platform=$BUILDPLATFORM alpine:3.24 AS base")
	writeGradeFixture(t, filepath.Join(root, "app/compose.yaml"), "  image: 'mysql:8.0' # test")
	for range 2 {
		if list, err := d.changeReferenceRoot(root, true); err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
	}
	pins, w := projectPins(t.Context(), d.home, "")
	if w != 0 {
		t.Fatal(w)
	}
	for _, name := range []string{"mongo:8.0", "alpine:3.24", "docker.io/library/mysql:8.0"} {
		if imageProtection([]string{name}, nil, pins) == "" {
			t.Fatal(name, pins)
		}
	}
	if imageProtection([]string{"mysql:8.1"}, nil, pins) != "" || imageProtection([]string{"one:1", "two:2"}, nil, pins) == "" {
		t.Fatal(pins)
	}
	r := ToolchainItem{Eligible: true, Runtime: "Rust", Version: "1.95.0-aarch64-apple-darwin", Command: "uninstall"}
	protectPins(pins, &r)
	if r.Eligible || r.Command != "" || !strings.Contains(r.Reason, "rustup") {
		t.Fatal(r)
	}
	if _, err := d.RemoveReferenceRoot(root); err != nil {
		t.Fatal(err)
	}
	pins, _ = projectPins(t.Context(), d.home, "")
	if imageProtection([]string{"mongo:8.0"}, nil, pins) != "" {
		t.Fatal("root retained")
	}
}
func TestPythonEnvironmentAlias(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix symlinks")
	}
	d := testDisk(t)
	root := filepath.Join(d.home, "work/repo/runtime/probe-venv")
	writeGradeFixture(t, filepath.Join(root, "pyvenv.cfg"), "home = /other")
	target := filepath.Join(d.home, ".local/share/uv/python/cpython-3.12.13-macos-aarch64-none/bin/python3.12")
	writeGradeFixture(t, target, "binary")
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "bin/python")); err != nil {
		t.Fatal(err)
	}
	pins, _ := projectPins(t.Context(), d.home, "")
	i := ToolchainItem{Eligible: true, Runtime: "Python", Version: "cpython-3.12.13-macos-aarch64-none"}
	protectPins(pins, &i)
	if i.Eligible {
		t.Fatal(pins)
	}
}
func TestPlaywrightRecheck(t *testing.T) {
	d := testDisk(t)
	cache, _ := ideBaseDirs(d.home, runtime.GOOS)
	browser := filepath.Join(cache, "ms-playwright/webkit-2311")
	projectFiles(t, browser, "browser")
	report, err := d.IDECaches(t.Context())
	if err != nil || len(report.Items) != 1 || report.Items[0].ID == "" {
		t.Fatal(report, err)
	}
	client := filepath.Join(d.home, ".npm/_npx/client")
	d.ideCaches.confirm = func(context.Context, []IDECacheItem) (bool, error) {
		writeGradeFixture(t, filepath.Join(cache, "ms-playwright/.links/ref"), client)
		writeGradeFixture(t, filepath.Join(client, "browsers.json"), `{"browsers":[{"name":"webkit","revision":"2311"},{"name":"ffmpeg","revision":"1011"}]}`)
		return true, nil
	}
	d.ideCaches.trash = func(string) error { t.Fatal("removed referenced browser"); return nil }
	result, err := d.TrashIDECaches(t.Context(), []string{report.Items[0].ID})
	if err != nil || !slices.Contains(result.Skipped, browser) {
		t.Fatal(err, result)
	}
	r, err := d.IDECaches(t.Context())
	if err != nil || r.Items[0].Level != keep || r.Items[0].ID != "" {
		t.Fatal(err, r)
	}
	npx := AIModelItem{Eligible: true, Path: filepath.Dir(client)}
	if agentGrade(t.Context(), d.home, &npx) != keep || npx.Eligible {
		t.Fatal(npx)
	}
}
func TestVersionedCacheEvidence(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for _, s := range []struct{ running, folder, want string }{{a, a, keep}, {a, b, recommended}, {"", b, keep}, {b, "other", keep}} {
		item := IDECacheItem{Path: filepath.Join("CachedData", s.folder), Category: "Cursor", Eligible: true}
		e := ideEvidence{cursor: s.running}
		if e.grade(&item) != s.want || item.Eligible != (s.want == recommended) {
			t.Fatal(s, item)
		}
	}
	p := filepath.Join("1.2.3", "update.dmg")
	for _, s := range []struct {
		version string
		mounted map[string]bool
		want    string
	}{{"1.2.3", map[string]bool{}, recommended}, {"1.2.2", map[string]bool{}, keep}, {"1.2.4", map[string]bool{p: true}, keep}, {"1.2.4", nil, keep}, {"", map[string]bool{}, keep}} {
		item := AIModelItem{Eligible: true, Path: p}
		if gradeGemini(&item, s.version, s.mounted) != s.want || item.Eligible != (s.want == recommended) {
			t.Fatal(s, item)
		}
	}
	d := testDisk(t)
	p = filepath.Join(d.home, ".codex/.tmp")
	writeGradeFixture(t, filepath.Join(p, "plugins/.git/HEAD"), "test")
	item := AIModelItem{Provider: "Codex", Path: p, Eligible: true}
	if agentGrade(t.Context(), d.home, &item) != keep || item.Eligible {
		t.Fatal(item)
	}
}
