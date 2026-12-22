//go:build darwin

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestXcodeStorageAndSafeTrash(t *testing.T) {
	d := testDisk(t)
	ctx := t.Context()

	old := time.Now().Add(-45 * 24 * time.Hour)
	makeOld := func(rel string) string {
		p := filepath.Join(d.home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Repeat("x", 8192)), 0600); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, old, old)
		_ = os.Chtimes(filepath.Dir(p), old, old)
		return filepath.Dir(p)
	}

	derived := makeOld("Library/Developer/Xcode/DerivedData/DemoApp-abcdef1234567890/Build/output.o")
	derivedRoot := filepath.Join(d.home, "Library/Developer/Xcode/DerivedData/DemoApp-abcdef1234567890")
	plist := `<plist><dict><key>WorkspacePath</key><string>/Users/dev/DemoApp.xcodeproj</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(derivedRoot, "info.plist"), []byte(plist), 0600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(filepath.Join(derivedRoot, "info.plist"), old, old)
	_ = os.Chtimes(derivedRoot, old, old)
	_ = derived

	// ModuleCache.noindex must be skipped (handled by Safe Cleanup).
	makeOld("Library/Developer/Xcode/DerivedData/ModuleCache.noindex/foo.pcm")

	// Recent DerivedData (1 day old) should be ineligible at 30 days.
	recentDir := filepath.Join(d.home, "Library/Developer/Xcode/DerivedData/FreshApp-1234567890abcd")
	projectFiles(t, recentDir, "Build/app.o")

	// Archive, DeviceSupport, CoreSimulator cache.
	archDir := makeOld("Library/Developer/Xcode/Archives/2025-10-01/DemoApp.xcarchive/Products/app")
	_ = os.Chtimes(filepath.Dir(archDir), old, old)
	devSup := makeOld("Library/Developer/Xcode/iOS DeviceSupport/18.0 (22A3354)/Symbols/lib.dylib")
	_ = os.Chtimes(filepath.Dir(devSup), old, old)
	simCache := makeOld("Library/Developer/CoreSimulator/Caches/dyld/cache.bin")
	_ = simCache

	ro, _, err := scanXcode(ctx, d.home, 30)
	if err != nil || !ro.ReadOnly || len(ro.Items) != 5 {
		t.Fatal(ro, err)
	}

	r, err := d.XcodeStorage(ctx, 30)
	if err != nil || r.ReadOnly || len(r.Items) != 5 {
		t.Fatal(r, err)
	}
	var ids []string
	foundRecentIneligible := false
	foundWorkspace := false
	for _, item := range r.Items {
		if item.Name == "FreshApp" && !item.Eligible && item.ID == "" {
			foundRecentIneligible = true
		}
		if item.Name == "DemoApp" && item.Category == "DerivedData" && item.Detail == "/Users/dev/DemoApp.xcodeproj" {
			foundWorkspace = true
		}
		if item.ID != "" {
			ids = append(ids, item.ID)
		}
	}
	if !foundRecentIneligible || !foundWorkspace || len(ids) != 4 {
		t.Fatal(foundRecentIneligible, foundWorkspace, ids, r.Items)
	}

	d.xcode.confirm = func(context.Context, []XcodeItem) (bool, error) { return true, nil }
	d.xcode.trash = func(p string) error { return os.RemoveAll(p) }
	res, err := d.TrashXcode(ctx, ids)
	if err != nil || res.Cancelled || len(res.Moved) != 4 || len(res.Skipped) != 0 {
		t.Fatal(res, err)
	}
	if _, err := os.Stat(recentDir); err != nil {
		t.Fatal("fresh DerivedData should remain", err)
	}
	if _, err := os.Stat(derivedRoot); !os.IsNotExist(err) {
		t.Fatal("old DerivedData should be trashed", err)
	}
}
