package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDeveloperRoots(t *testing.T) {
	home := t.TempDir()
	for platform, want := range map[string][]string{
		"darwin":  {"Library/Caches/go-build", ".npm/_cacache", "Library/pnpm/store", ".bun/install/cache", "Library/Caches/pip", ".cache/uv", ".cargo/registry/cache", ".gradle/caches/build-cache-1", "Library/Developer/Xcode/DerivedData/ModuleCache.noindex", "Library/Caches/CocoaPods/Pods", "Library/Caches/Homebrew/downloads"},
		"linux":   {".cache/go-build", ".npm/_cacache", ".local/share/pnpm/store", ".bun/install/cache", ".cache/pip", ".cache/uv", ".cargo/registry/cache", ".gradle/caches/build-cache-1"},
		"windows": {"AppData/Local/go-build", "AppData/Local/npm-cache/_cacache", "AppData/Local/pnpm/store", ".bun/install/cache", "AppData/Local/pip/Cache", "AppData/Local/uv/cache", ".cargo/registry/cache", ".gradle/caches/build-cache-1"},
	} {
		got := cacheRoots(home, platform)
		if len(got) != len(want) {
			t.Fatal(platform, got)
		}
		for i, path := range want {
			if got[i].Path != filepath.Join(home, path) {
				t.Fatal(platform, got[i])
			}
		}
	}
}

func devFile(t *testing.T, root, name string, age int) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("data", 4096)), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Duration(age) * time.Hour * 24)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDeveloperInventoryAndRecovery(t *testing.T) {
	d := testDisk(t)
	ctx := t.Context()
	paths := map[string]string{
		"pnpm":      "v3/files/ab/" + strings.Repeat("c", 126),
		"bun":       "@scope/pkg@1.2.3/index.js",
		"pip":       "http-v2/a/b/c/d/e/abcde" + strings.Repeat("0", 51) + ".body",
		"uv":        "wheels-v3/pypi/foo/foo-1.0-py3-none-any.whl",
		"cargo":     "index.crates.io-6f17d22bba15001f/serde-1.0.210.crate",
		"gradle":    strings.Repeat("d", 32),
		"xcode":     "ABCDE123/SwiftShims-A1234567.pcm",
		"cocoapods": "Release/Alamofire/0123456789abcdef0123456789abcdef-12345/Source.swift",
		"brew":      strings.Repeat("b", 64) + "--example.tar.gz",
	}
	var expected []string
	for _, item := range d.safeCaches() {
		if name, ok := paths[item.Kind]; ok {
			expected = append(expected, devFile(t, item.Path, name, 100))
			devFile(t, item.Path, "keep.txt", 100)
		}
		if item.Kind == "gradle" {
			for i, age := range []int{1, 9, 31} {
				devFile(t, item.Path, strings.Repeat(string("abc"[i]), 32), age)
			}
		}
	}
	if (runtime.GOOS == "darwin" && len(expected) != 9) || (runtime.GOOS != "darwin" && len(expected) != 6) {
		t.Fatal(expected)
	}
	r, err := d.DeveloperCaches(ctx)
	if err != nil || !r.ReadOnly || r.Warnings != 0 || len(r.Groups) != len(expected) {
		t.Fatal(r, err)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "keep.txt") || strings.Contains(string(raw), filepath.Base(expected[0])) || strings.Contains(string(raw), `"path"`) || len(d.files.tickets) != 0 {
		t.Fatal(string(raw))
	}
	for _, group := range r.Groups {
		if group.Kind == "gradle" && (group.Recognized.Count != 4 || group.Eligible[7].Count != 3 || group.Eligible[30].Count != 2 || group.Eligible[90].Count != 1) {
			t.Fatal(group)
		}
		if group.Eligible[90].Count != 1 || group.Eligible[90].Bytes <= 0 || group.ModifiedAt <= 0 {
			t.Fatal(group)
		}
	}
	partial, err := d.ReviewDeveloper(ctx, "gradle", 30)
	if err != nil || partial.Count != 2 {
		t.Fatal(partial, err)
	}
	for _, row := range partial.Items {
		if row.Kind != "Gradle 构建缓存" || d.files.tickets[row.ID].days != 30 {
			t.Fatal(row)
		}
	}
	all, err := d.ReviewDeveloper(ctx, "", 90)
	if err != nil || all.Count != len(expected) {
		t.Fatal(all, err)
	}
	if _, err := d.ApplyFiles(ctx, "store", []string{partial.Items[0].ID}); err == nil {
		t.Fatal("stale detail selection")
	}
	var ids []string
	for _, row := range all.Items {
		ids = append(ids, row.ID)
	}
	out, err := d.ApplyFiles(ctx, "store", ids)
	if err != nil || out.Completed != len(expected) {
		t.Fatal(out, err)
	}
	fresh := &Disk{home: d.home}
	fresh.files.confirm = d.files.confirm
	bin, err := fresh.ReviewFiles(ctx, true)
	if err != nil || bin.Count != len(expected) || bin.Warnings != 0 {
		t.Fatal(bin, err)
	}
	ids = nil
	for _, row := range bin.Items {
		ids = append(ids, row.ID)
	}
	out, err = fresh.ApplyFiles(ctx, "restore", ids)
	if err != nil || out.Completed != len(expected) {
		t.Fatal(out, err)
	}
	for _, path := range expected {
		if data, err := os.ReadFile(path); err != nil || len(data) != 16384 {
			t.Fatal(path, err)
		}
	}
}

func TestDeveloperScopeAndRecheck(t *testing.T) {
	d := testDisk(t)
	ctx := t.Context()
	for _, age := range []int{-1, 0, 1, 6, 8, 365} {
		if _, err := d.ReviewDeveloper(ctx, "gradle", age); err == nil {
			t.Fatal(age)
		}
	}
	if _, err := d.ReviewDeveloper(ctx, "../Downloads", 7); err == nil {
		t.Fatal("accepted arbitrary root")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := d.DeveloperCaches(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	root := filepath.Join(d.home, ".gradle", "caches", "build-cache-1")
	file := devFile(t, root, strings.Repeat("a", 32), 35)
	devFile(t, root, "build-cache-1.lock", 110)
	devFile(t, filepath.Join(d.home, ".gradle", "caches", "modules-2"), strings.Repeat("b", 32), 97)
	r, err := d.ReviewDeveloper(ctx, "gradle", 30)
	if err != nil || r.Count != 1 {
		t.Fatal(r, err)
	}
	d.files.confirm = func(context.Context, string, []FileRow) (bool, error) {
		devFile(t, root, filepath.Base(file), 10)
		return true, nil
	}
	out, err := d.ApplyFiles(ctx, "store", []string{r.Items[0].ID})
	if err != nil || out.Skipped != 1 || out.Completed != 0 {
		t.Fatal(out, err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}

func TestDeveloperGitProtectionIsNotWarning(t *testing.T) {
	d := testDisk(t)
	for _, item := range d.safeCaches() {
		if item.Kind != "uv" {
			continue
		}
		file := devFile(t, item.Path, "wheels-v3/pypi/foo/foo-1.0-py3-none-any.whl", 30)
		if err := os.Mkdir(filepath.Join(filepath.Dir(file), ".git"), 0700); err != nil {
			t.Fatal(err)
		}
		r, err := d.scanDeveloper(t.Context(), "uv", 7, nil)
		if err != nil || len(r.Groups) != 1 || r.Warnings != 0 || r.Groups[0].GitSkipped != 1 || r.Groups[0].Eligible[7].Count != 0 {
			t.Fatal(r, err)
		}
		return
	}
	t.Fatal("missing uv fixture")
}
