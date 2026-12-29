package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sandbox(t *testing.T) *Disk {
	t.Helper()
	d, err := newDisk()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d.home = filepath.Join(dir, "home")
	d.temp = filepath.Join(dir, "tmp")
	if err := os.MkdirAll(d.temp, 0700); err != nil {
		t.Fatal(err)
	}
	d.confirm = func(context.Context, []Item) (bool, error) { return true, nil }
	return d
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func scanItem(t *testing.T, d *Disk, kind string) Item {
	t.Helper()
	report, err := d.Scan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range report.Items {
		if item.Kind == kind {
			return item
		}
	}
	t.Fatalf("missing %s", kind)
	return Item{}
}

func TestOnlyConfirmedScannedFiles(t *testing.T) {
	d := sandbox(t)
	root := filepath.Join(d.temp, "experiment", "build")
	hash := strings.Repeat("a", 64)
	target := filepath.Join(root, "aa", hash+"-d")
	kept := filepath.Join(root, "aa", "source.go")
	replaced := filepath.Join(root, "aa", hash+"-a")
	linked := filepath.Join(root, "aa", strings.Repeat("aa", 31)+"ff-d")
	put(t, filepath.Join(root, "README"), goMarker)
	script := filepath.Join(root, "aa", strings.Repeat("aa", 31)+"cc-d", "my-script")
	put(t, script, "#!/bin/sh\ntrue\n")
	if err := os.Chmod(script, 0700); err != nil {
		t.Fatal(err)
	}
	repository := filepath.Join(d.temp, "source")
	put(t, filepath.Join(repository, ".git"), "gitdir: elsewhere")
	put(t, filepath.Join(repository, "cache", "README"), goMarker)
	put(t, filepath.Join(repository, "cache", "aa", hash+"-a"), "keep")
	locations, _ := cacheLocations(t.Context(), d.home, d.temp, d.device)
	for _, location := range locations {
		if location.Kind == "temp" && location.Path != root {
			t.Fatalf("included repository %s", location.Path)
		}
	}
	for _, path := range []string{target, kept, replaced} {
		put(t, path, "original")
	}
	if err := os.Symlink(kept, linked); err != nil {
		t.Fatal(err)
	}
	latest := time.Date(2026, 1, 15, 8, 30, 15, 0, time.UTC)
	for path, date := range map[string]time.Time{target: latest, replaced: latest.Add(-time.Hour), kept: latest.Add(time.Hour)} {
		if err := os.Chtimes(path, date, date); err != nil {
			t.Fatal(err)
		}
	}
	item := scanItem(t, d, "temp")
	if item.Count != 2 || item.Blocked != "" || item.ModifiedAt != latest.UnixMilli() {
		t.Fatalf("unexpected scan: %+v", item)
	}
	ctx := t.Context()
	for _, ids := range [][]string{{kept}, {item.ID, item.ID}, nil} {
		if _, err := d.Clean(ctx, ids); err == nil {
			t.Fatal("accepted invalid selection")
		}
	}
	confirmed := false
	d.confirm = func(context.Context, []Item) (bool, error) { return confirmed, nil }
	result, err := d.Clean(ctx, []string{item.ID})
	if err != nil || !result.Cancelled || lastCleanup(d.home) != 0 {
		t.Fatal(result, err)
	}
	confirmed = true
	if _, err := os.Stat(target); err != nil {
		t.Fatal(err)
	}
	put(t, replaced, "replacement")
	fresh := filepath.Join(root, "aa", strings.Repeat("aa", 31)+"00-a")
	put(t, fresh, "new entry")
	result, err = d.Clean(ctx, []string{item.ID})
	if err != nil || len(result.Results) != 1 || !result.Results[0].Incomplete {
		t.Fatal(result, err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("expected test cache to be removed", result)
	}
	for _, path := range []string{kept, replaced, linked, fresh, script} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Clean(ctx, []string{item.ID}); err == nil {
		t.Fatal("replayed stale scan")
	}
	reopened := &Disk{home: d.home, temp: d.temp, device: d.device}
	next, err := reopened.Scan(ctx)
	if err != nil || next.LastCleanedAt == 0 || result.CompletedAt == 0 || next.LastCleanedAt > result.CompletedAt+1000 {
		t.Fatal("missing cleanup timestamp", next.LastCleanedAt, result.CompletedAt, err)
	}
}

func TestCacheInUseAndReplacement(t *testing.T) {
	d := sandbox(t)
	root := filepath.Join(d.home, "Library/Caches/Homebrew/downloads")
	archive := filepath.Join(root, strings.Repeat("f", 64)+"--example.tar.gz")
	put(t, archive, "download")
	item := scanItem(t, d, "brew")
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	receipt, err := d.Clean(t.Context(), []string{item.ID})
	if err != nil || !receipt.Results[0].Incomplete {
		t.Fatal(receipt, err)
	}
	if _, err := os.Stat(archive); err != nil {
		t.Fatal(err)
	}
	if lastCleanup(d.home) != 0 {
		t.Fatal("skipped cache was marked as cleaned")
	}
	f.Close()
	item = scanItem(t, d, "brew")
	if err := os.Rename(root, root+"-original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root+"-original", root); err != nil {
		t.Fatal(err)
	}
	receipt, err = d.Clean(t.Context(), []string{item.ID})
	if err != nil || !receipt.Results[0].Incomplete {
		t.Fatal(receipt, err)
	}
	if _, err := os.Stat(archive); err != nil {
		t.Fatal(err)
	}
}

func TestDirectoryAnalysisAndCacheRules(t *testing.T) {
	d := sandbox(t)
	root := filepath.Join(d.home, ".npm/_cacache")
	target := filepath.Join(root, "content-v2/sha512/ab/cd", strings.Repeat("0", 124))
	other := filepath.Join(root, "content-v2/sha512/ab/cd", "readme.txt")
	put(t, target, "package")
	put(t, other, "preserve")
	put(t, filepath.Join(root, "tmp", "draft"), "partial")
	plan, err := inspectCache(t.Context(), Item{Kind: "npm", Path: root}, d.device)
	if err != nil || plan.Count != 1 {
		t.Fatal(plan, err)
	}
	count, err := removeCache(t.Context(), plan, d.device)
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(root, "README"), "info")
	report, err := analyze(t.Context(), Location{Path: root}, d.device)
	if err != nil || len(report.Items) != 3 || report.Bytes == 0 {
		t.Fatal(report, err)
	}
	for _, item := range report.Items {
		info, err := os.Lstat(item.Path)
		if err != nil || item.ModifiedAt == 0 || item.ModifiedAt != info.ModTime().UnixMilli() {
			t.Fatal("incorrect modification time", item, err)
		}
	}
	if _, err := d.Analyze(t.Context(), -1, ""); err == nil {
		t.Fatal("invalid location accepted")
	}
	if _, err := d.Analyze(t.Context(), 0, "../Users"); err == nil {
		t.Fatal("analysis escaped the selected directory")
	}
	for i, location := range d.Locations() {
		if location.Path != d.home {
			continue
		}
		sub, err := d.Analyze(t.Context(), i, ".npm/_cacache/tmp")
		if err != nil || len(sub.Items) != 1 || sub.Items[0].Name != "draft" {
			t.Fatal(sub, err)
		}
		if err := os.Symlink(d.temp, filepath.Join(d.home, "alias")); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Analyze(t.Context(), i, "alias"); err == nil {
			t.Fatal("followed link during analysis")
		}
	}
}

func TestLocalEngine(t *testing.T) {
	d := sandbox(t)
	socket := filepath.Join(d.temp, "s")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.RequestURI {
		case "GET /v1.51/system/df?type=build-cache":
			io.WriteString(w, `{"BuildCache":[{"Size":10,"CreatedAt":"2026-02-01T07:01:00Z","LastUsedAt":"2026-02-02T16:15:00Z"},{"Size":20,"InUse":true},{"Size":30,"Shared":true}]}`)
		case "POST /v1.51/build/prune?all=false":
			io.WriteString(w, `{"SpaceReclaimed":10}`)
		default:
			t.Errorf("unexpected endpoint %s", r.RequestURI)
			http.Error(w, "bad endpoint", 400)
		}
	})
	server := http.Server{Handler: handler}
	go server.Serve(listener)
	defer server.Close()
	got := buildCache(t.Context(), socket)
	if got.Count != 1 || got.Bytes != 10 || got.ModifiedAt != time.Date(2026, 2, 2, 16, 15, 0, 0, time.UTC).UnixMilli() {
		t.Fatal(got)
	}
	reclaimed, err := pruneBuildCache(t.Context(), socket)
	if reclaimed != 10 || err != nil {
		t.Fatal(reclaimed, err)
	}
}

func TestCLIScanNeverReturnsCleanupIDs(t *testing.T) {
	d := sandbox(t)
	r, err := cliCacheReport(t.Context(), d)
	if err != nil || !r.ReadOnly || len(r.Items) == 0 {
		t.Fatal(r, err)
	}
	raw, err := json.Marshal(r)
	if err != nil || strings.Contains(string(raw), `"id"`) {
		t.Fatal(string(raw), err)
	}
	gui, err := d.Scan(t.Context())
	if err != nil || gui.ReadOnly || len(gui.Items) == 0 || gui.Items[0].ID == "" {
		t.Fatal(gui, err)
	}
}
