package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const demoID = "org.example.diskkite-test"

func demoBundle(t *testing.T, app, id string) {
	t.Helper()
	put(t, filepath.Join(app, "Contents", "Info.plist"), "<plist version=\"1.0\"><dict><key>CFBundleExecutable</key><string>demo</string><key>CFBundleIdentifier</key><string>"+id+"</string></dict></plist>")
	exe := filepath.Join(app, "Contents", "MacOS", "demo")
	put(t, exe, "example")
	if err := os.Chmod(exe, 0700); err != nil {
		t.Fatal(err)
	}
}

func uninstallFixture(t *testing.T) (*Disk, []Item) {
	t.Helper()
	d := sandbox(t)
	app := filepath.Join(d.home, "Applications", "Example.app")
	demoBundle(t, app, demoID)
	items := uninstallTargets(d.home, app, demoID)
	for _, item := range items[1:3] {
		put(t, filepath.Join(item.Path, "nested", "data"), "hello")
	}
	put(t, items[3].Path, "example")
	for _, area := range []string{"Application Support", "Caches", "Logs", "Containers", "Group Containers"} {
		put(t, filepath.Join(d.home, "Library", area, "Example", "keep"), "private")
	}
	d.confirmUninstall = func(context.Context, []Item) (bool, error) { return true, nil }
	d.verifySigner = func(context.Context, string, string) bool { return true }
	d.trash = func(path string) error { t.Fatal("unexpected trash", path); return nil }
	return d, items
}

func TestUninstallManualSelection(t *testing.T) {
	d, items := uninstallFixture(t)
	ctx := t.Context()
	r, err := d.PreviewUninstall(ctx, items[0].Path)
	if err != nil || len(r.Items) != 4 || r.BundleID != demoID {
		t.Fatal(r, err)
	}
	for i, item := range r.Items {
		if item.ID == "" || item.Path != items[i].Path || item.Blocked != "" {
			t.Fatal(item)
		}
	}
	app, logs := r.Items[0].ID, r.Items[2].ID
	for _, ids := range [][]string{nil, {items[0].Path}, {logs}, {app, app}, {app, "made-up"}} {
		if _, err := d.Uninstall(ctx, ids); err == nil {
			t.Fatal(ids)
		}
	}
	ids := []string{logs, app}
	d.confirmUninstall = func(context.Context, []Item) (bool, error) { return false, nil }
	if out, err := d.Uninstall(ctx, ids); err != nil || !out.Cancelled {
		t.Fatal(out, err)
	}
	d.confirmUninstall = func(_ context.Context, chosen []Item) (bool, error) {
		if len(chosen) != 2 || chosen[0].ID != app || chosen[1].ID != logs {
			t.Fatal(chosen)
		}
		return true, nil
	}
	d.trash = func(path string) error { return os.Rename(path, filepath.Join(d.temp, filepath.Base(path))) }
	out, err := d.Uninstall(ctx, ids)
	if err != nil || !reflect.DeepEqual(out.Moved, []string{items[0].Path, items[2].Path}) || out.Bytes != r.Items[0].Bytes+r.Items[2].Bytes {
		t.Fatal(out, err)
	}
	for _, path := range []string{items[1].Path, items[3].Path, filepath.Join(d.home, "Library", "Logs", "Example", "keep")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Uninstall(ctx, ids); err == nil {
		t.Fatal("reused selection")
	}
}

func TestUninstallProtections(t *testing.T) {
	d, items := uninstallFixture(t)
	app := items[0].Path
	ctx := t.Context()
	for _, id := range []string{"com.apple.Test", "io.github.zkevindev.diskkite", "../fake"} {
		path := filepath.Join(d.home, "Applications", "Protected.app")
		demoBundle(t, path, id)
		if _, err := d.PreviewUninstall(ctx, path); err == nil {
			t.Fatal(id)
		}
	}
	for _, path := range []string{d.home, app + "/.", items[1].Path} {
		if _, err := d.PreviewUninstall(ctx, path); err == nil {
			t.Fatal(path)
		}
	}
	missing := filepath.Join(d.home, "Applications", "Missing.app")
	demoBundle(t, missing, "org.example.missing")
	if err := os.Remove(filepath.Join(missing, "Contents", "MacOS", "demo")); err != nil {
		t.Fatal(err)
	}
	if _, err := d.PreviewUninstall(ctx, missing); err == nil {
		t.Fatal("accepted missing executable")
	}
	d.verifySigner = verifySigner
	if r, err := d.PreviewUninstall(ctx, app); err != nil || len(r.Items) != 1 || !strings.Contains(r.Note, "签名") {
		t.Fatal(r, err)
	}
	d.verifySigner = func(context.Context, string, string) bool { return true }
	if err := os.Symlink(d.home, filepath.Join(items[1].Path, "redirect")); err != nil {
		t.Fatal(err)
	}
	r, err := d.PreviewUninstall(ctx, app)
	if err != nil || len(r.Items) != 4 || r.Items[1].ID != "" || r.Items[1].Blocked == "" {
		t.Fatal(r, err)
	}
	demoBundle(t, filepath.Join(d.home, "Applications", "Copy.app"), demoID)
	newer, err := d.PreviewUninstall(ctx, app)
	if err != nil || len(newer.Items) != 1 || !strings.Contains(newer.Note, "相同标识") {
		t.Fatal(newer, err)
	}
	if _, err := d.Uninstall(ctx, []string{r.Items[0].ID}); err == nil {
		t.Fatal("stale selection")
	}
	f, err := os.Open(filepath.Join(app, "Contents", "MacOS", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := d.PreviewUninstall(ctx, app); err == nil || !strings.Contains(err.Error(), "正在使用") {
		t.Fatal(err)
	}
}

func TestUninstallRechecksAfterConfirmation(t *testing.T) {
	d, items := uninstallFixture(t)
	ctx := t.Context()
	app := items[0].Path
	preview := func() []string {
		r, err := d.PreviewUninstall(ctx, app)
		if err != nil || len(r.Items) != 4 {
			t.Fatal(r, err)
		}
		return []string{r.Items[0].ID, r.Items[1].ID}
	}
	d.confirmUninstall = func(context.Context, []Item) (bool, error) {
		put(t, filepath.Join(items[1].Path, "nested", "data"), "changed")
		return true, nil
	}
	if _, err := d.Uninstall(ctx, preview()); !errors.Is(err, errSelection) {
		t.Fatal(err)
	}
	d.confirmUninstall = func(context.Context, []Item) (bool, error) { return true, nil }
	d.trash = func(path string) error {
		if path != app {
			t.Fatal(path)
		}
		return errors.New("denied")
	}
	if _, err := d.Uninstall(ctx, preview()); err == nil {
		t.Fatal("ignored trash refusal")
	}
	d.trash = func(path string) error {
		if path != app {
			t.Fatal("changed file moved")
		}
		put(t, filepath.Join(items[1].Path, "nested", "added"), "new")
		return os.Rename(app, filepath.Join(d.temp, "demo.app"))
	}
	out, err := d.Uninstall(ctx, preview())
	if err != nil || len(out.Moved) != 1 || !reflect.DeepEqual(out.Skipped, []string{items[1].Path}) {
		t.Fatal(out, err)
	}
}
