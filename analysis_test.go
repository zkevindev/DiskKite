package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestReadOnlyScope(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("LocalAppData", filepath.Join(home, "AppData", "Local"))
	cache, err := os.UserCacheDir()
	if err != nil || !contains(home, cache) {
		t.Fatal(cache, err)
	}
	root := filepath.Join(cache, "go-build")
	shard := filepath.Join(root, "aa")
	if err := os.MkdirAll(shard, 0700); err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("a", 64)
	old := time.Now().Add(-8 * 24 * time.Hour)
	for _, name := range []string{key + "-d", key + "-a", "notes.txt"} {
		path := filepath.Join(shard, name)
		if err := os.WriteFile(path, []byte(strings.Repeat("data", 4096)), 0600); err != nil {
			t.Fatal(err)
		}
		if name != key+"-a" {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	disk := &Disk{home: home}
	if _, err := disk.AnalyzeChosen(t.Context(), ""); err == nil {
		t.Fatal("unselected root accepted")
	}
	disk.choice.path = root
	if _, err := disk.AnalyzeChosen(t.Context(), filepath.Join("..", "other")); err == nil {
		t.Fatal("root escape")
	}
	result, err := disk.AnalyzeChosen(t.Context(), "")
	if err != nil || !result.ReadOnly || len(result.Items) != 1 {
		t.Fatal(result, err)
	}
	advice := result.Items[0].Advice
	if advice.ID != "" || advice.State != "candidate" || advice.Count != 1 || advice.Bytes <= 0 {
		t.Fatal(advice)
	}
	if runtime.GOOS == "darwin" {
		return
	}
	disk, err = newDisk()
	if err != nil {
		t.Fatal(err)
	}
	report, err := disk.Scan(t.Context())
	if err != nil || !report.ReadOnly || len(report.Items) != 1 || report.Items[0].Count != 2 || report.Items[0].ID != "" || report.Items[0].Blocked == "" {
		t.Fatal(report, err)
	}
	if _, err := disk.Analyze(t.Context(), 0, filepath.Join("..", "escape")); err == nil {
		t.Fatal("relative path escaped")
	}
}
