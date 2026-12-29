package main

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIDECachesScanAndSafeTrash(t *testing.T) {
	d := testDisk(t)
	ctx := idleContext(t)
	cacheBase, appSupportBase := ideBaseDirs(d.home, runtime.GOOS)

	// 1. JetBrains old vs new versions
	projectFiles(t, filepath.Join(cacheBase, "JetBrains", "GoLand2024.3"), "caches/index.dat")
	projectFiles(t, filepath.Join(cacheBase, "JetBrains", "GoLand2025.2"), "caches/index.dat")

	// 2. Playwright browser cache
	pw := filepath.Join(cacheBase, "ms-playwright", "chromium-1140")
	projectFiles(t, pw, "chrome/binary.bin")

	// 3. VS Code CachedData + orphaned workspaceStorage + active workspaceStorage
	projectFiles(t, filepath.Join(appSupportBase, "Code", "CachedData", "abc"), "code.jsc")
	existingProj := filepath.Join(d.home, "alive-project")
	projectFiles(t, existingProj, "main.go")
	writeWS := func(id, folder string) {
		dir := filepath.Join(appSupportBase, "Code", "User", "workspaceStorage", id)
		projectFiles(t, dir, "state.vscdb")
		u := (&url.URL{Scheme: "file", Path: filepath.ToSlash(folder)}).String()
		if runtime.GOOS == "windows" {
			u = "file:///" + filepath.ToSlash(folder)
		}
		raw, _ := json.Marshal(map[string]string{"folder": u})
		if err := os.WriteFile(filepath.Join(dir, "workspace.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeWS("ws-alive", existingProj)
	writeWS("ws-orphan", filepath.Join(d.home, "deleted-project"))

	// 4. Gradle wrapper dist + Android AVD (read-only)
	projectFiles(t, filepath.Join(d.home, ".gradle", "wrapper", "dists", "gradle-8.10-bin"), "gradle.zip")
	projectFiles(t, filepath.Join(d.home, ".android", "avd", "Pixel_8.avd"), "userdata.img")

	r, err := d.IDECaches(ctx)
	if err != nil || r.ReadOnly {
		t.Fatal(r, err)
	}
	foundOldJB, foundOrphan, foundAVDReadOnly := false, false, false
	var pwID string
	for _, item := range r.Items {
		if item.Name == "GoLand2024.3" && strings.Contains(item.Reason, "旧版本") && item.ID != "" {
			foundOldJB = true
		}
		if strings.Contains(item.Name, "alive-project") {
			t.Fatal("active workspaceStorage should not be listed", item)
		}
		if strings.Contains(item.Name, "deleted-project") && item.ID == "" && !item.Eligible && item.Level == keep {
			foundOrphan = true
		}
		if item.Category == "Android AVD" && !item.Eligible && item.ID == "" {
			foundAVDReadOnly = true
		}
		if item.Path == pw {
			pwID = item.ID
		}
	}
	if !foundOldJB || !foundOrphan || !foundAVDReadOnly || pwID == "" {
		t.Fatal(foundOldJB, foundOrphan, foundAVDReadOnly, pwID, r.Items)
	}

	// Trash Playwright cache and verify removed.
	d.ideCaches.confirm = func(context.Context, []IDECacheItem) (bool, error) { return true, nil }
	d.ideCaches.trash = func(p string) error { return os.RemoveAll(p) }
	res, err := d.TrashIDECaches(ctx, []string{pwID})
	if err != nil || res.Cancelled || len(res.Moved) != 1 || res.Moved[0] != pw {
		t.Fatal(res, err)
	}
	if _, err := os.Stat(pw); !os.IsNotExist(err) {
		t.Fatal("playwright dir still exists", err)
	}
}
