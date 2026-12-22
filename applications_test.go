package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSignedGroupsAndAppTotals(t *testing.T) {
	d := sandbox(t)
	app := filepath.Join(d.home, "Applications", "Example.app")
	lib := filepath.Join(d.home, "Library")
	id := "org.example.chat"
	group := "0123456789.ExampleShare"
	groups, err := applicationGroups([]byte(`<plist><dict>
        <key>unrelated</key><array><string>0123456789.Other</string></array>
        <key>com.apple.security.application-groups</key>
        <array><string>0123456789.ExampleShare</string><string>0123456789.ExampleShare</string><string>../outside</string></array>
        </dict></plist>`))
	if err != nil || len(groups) != 3 {
		t.Fatal(groups, err)
	}
	wanted := []string{
		app, filepath.Join(lib, "Containers", id),
		filepath.Join(lib, "Containers", id+".Extension"),
		filepath.Join(lib, "Containers", "0123456789."+id+".IPCHelper"),
		filepath.Join(lib, "Group Containers", group),
		filepath.Join(lib, "Application Support", "Example"), filepath.Join(lib, "Caches", id),
	}
	for _, path := range wanted {
		put(t, filepath.Join(path, "example"), "data")
	}
	for _, path := range []string{"Group Containers/0123456789.Other", "Containers/org.example.chatExtra", "outside"} {
		put(t, filepath.Join(lib, path, "other"), "unrelated")
	}
	if err := os.Link(filepath.Join(app, "example"), filepath.Join(wanted[1], "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(wanted[1], filepath.Join(lib, "Caches", "Example")); err != nil {
		t.Fatal(err)
	}
	parts, warnings := appParts(d.home, app, id, groups)
	result := Breakdown{App: &AppUsage{}, Warnings: warnings}
	if err := measureApp(t.Context(), &result, parts, d.device); err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != len(wanted) || result.App.Shared == 0 || result.App.Binary == 0 ||
		result.Bytes != result.App.Binary+result.App.Shared+result.App.Data || result.Warnings == 0 {
		t.Fatal(result, result.App)
	}
	for _, path := range wanted {
		found := false
		for _, item := range result.Items {
			if item.Path == path && item.Folder && item.ModifiedAt > 0 {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing %s", path)
		}
	}
	if result.Bytes != int64(len(wanted))*result.App.Binary {
		t.Fatal("overlapping roots or hard link counted twice", result)
	}
	if _, err := d.Clean(t.Context(), []string{wanted[1]}); err == nil {
		t.Fatal("analysis row accepted for cleanup")
	}
}

func TestOnlyInstalledAppLocations(t *testing.T) {
	d := sandbox(t)
	app := filepath.Join(d.home, "Applications", "Demo.app")
	put(t, filepath.Join(app, "Contents", "Info.plist"), `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>org.example.Demo</string></dict></plist>`)
	put(t, filepath.Join(d.home, "Library", "Containers", "org.example.Demo", "example"), "data")
	link := filepath.Join(d.home, "Applications", "Link.app")
	if err := os.Symlink(app, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{d.temp, link, app + "/..", app + "/Contents"} {
		if _, err := d.AnalyzeApp(t.Context(), path); err == nil {
			t.Fatal("accepted arbitrary path", path)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.AnalyzeApp(ctx, app); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	got, err := d.AnalyzeApp(t.Context(), app)
	if err != nil || got.App.BundleID != "org.example.Demo" || got.App.Data == 0 || got.App.Binary == 0 {
		t.Fatal(got, err)
	}
}
