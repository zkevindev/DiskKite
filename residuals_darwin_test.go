package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestMacResidueSources(t *testing.T) {
	home := insightDir(t)
	app := filepath.Join(home, "Fake.app")
	contents := filepath.Join(app, "Contents")
	if err := os.MkdirAll(contents, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>org.example.Fake</string></dict></plist>`), 0600); err != nil {
		t.Fatal(err)
	}
	sources, warnings, err := macResidueSources(t.Context(), home, []Location{{"Fake", app}})
	if err != nil || warnings != 0 || len(sources) != 2 {
		t.Fatal(warnings, err)
	}
	for _, name := range []string{"com.apple.Store", "org.example.fake", "org.example.Fake.helper", "app-data", "org.example.Old"} {
		got, err := sources[0].missing(name)
		if err != nil || got != (name == "org.example.Old") {
			t.Fatal(name, got, err)
		}
	}
	if _, _, err := macResidueSources(t.Context(), home, nil); err == nil {
		t.Fatal("empty inventory accepted")
	}
}

func TestResidualReviewAndSafeTrash(t *testing.T) {
	d := testDisk(t)
	var st unix.Stat_t
	if err := unix.Stat(d.home, &st); err != nil {
		t.Fatal(err)
	}
	d.device = st.Dev
	ctx := t.Context()

	// Seed an installed app in ~/Applications so app inventory is always non-empty.
	fakeApp := filepath.Join(d.home, "Applications", "Installed.app", "Contents")
	if err := os.MkdirAll(fakeApp, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeApp, "Info.plist"), []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>org.example.Installed</string></dict></plist>`), 0600); err != nil {
		t.Fatal(err)
	}

	// Seed an old residual cache directory for an uninstalled app.
	resDir := filepath.Join(d.home, "Library", "Caches", "org.example.DiskKiteRemovedApp")
	if err := os.MkdirAll(resDir, 0700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(resDir, "cache.bin")
	if err := os.WriteFile(f, make([]byte, 8192), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-45 * 24 * time.Hour)
	_ = os.Chtimes(f, old, old)
	_ = os.Chtimes(resDir, old, old)

	r, err := d.ReviewResiduals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, item := range r.Items {
		if item.Path == resDir {
			id = item.ID
			break
		}
	}
	if id == "" {
		t.Fatal("expected ticket for old residual dir", r)
	}
	d.residuals.confirm = func(context.Context, []FileRow) (bool, error) { return true, nil }
	d.residuals.trash = func(p string) error { return os.RemoveAll(p) }
	out, err := d.TrashResiduals(ctx, []string{id})
	if err != nil || out.Cancelled || len(out.Moved) != 1 || out.Moved[0] != resDir {
		t.Fatal(out, err)
	}
	if _, err := os.Stat(resDir); !os.IsNotExist(err) {
		t.Fatal("residual dir still exists", err)
	}
}
