package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testDisk(t *testing.T) *Disk {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Disk{home: home}
	d.files.confirm = func(context.Context, string, []FileRow) (bool, error) { return true, nil }
	d.files.recycle = func(string) error { return errors.New("no system trash") }
	return d
}

func sampleCache(t *testing.T, d *Disk) string {
	t.Helper()
	dir := d.safeCaches()[0].Path
	file := filepath.Join(dir, "aa", strings.Repeat("a", 64)+"-d")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte(goMarker), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.Repeat("test", 4096)), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	return file
}

func ticket(t *testing.T, d *Disk, stored bool) string {
	t.Helper()
	r, err := d.ReviewFiles(t.Context(), stored)
	if err != nil || r.Count != 1 || len(r.Items) != 1 || r.Items[0].ID == "" {
		t.Fatal(r, err)
	}
	return r.Items[0].ID
}

func TestRecoveryAndConflicts(t *testing.T) {
	d := testDisk(t)
	path := sampleCache(t, d)
	id := ticket(t, d, false)
	for _, ids := range [][]string{{path}, {id, id}, {}} {
		if _, err := d.ApplyFiles(t.Context(), "store", ids); err == nil {
			t.Fatal("invalid selection accepted")
		}
	}
	if _, err := d.ApplyFiles(t.Context(), "trash", []string{id}); err == nil {
		t.Fatal("outside recovery area")
	}
	if r, err := d.ApplyFiles(t.Context(), "store", []string{id}); err != nil || r.Completed != 1 {
		t.Fatal(r, err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	// A fresh instance has no in-memory tickets and must reconstruct the batch.
	d = &Disk{home: d.home, files: fileState{confirm: d.files.confirm, recycle: d.files.recycle}}
	id = ticket(t, d, true)
	if err := os.WriteFile(path, []byte("new data"), 0600); err != nil {
		t.Fatal(err)
	}
	if r, err := d.ApplyFiles(t.Context(), "restore", []string{id}); err != nil || r.Skipped != 1 {
		t.Fatal(r, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "new data" {
		t.Fatal("overwritten")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if r, err := d.ApplyFiles(t.Context(), "trash", []string{ticket(t, d, true)}); err != nil || r.Skipped != 1 {
		t.Fatal(r, err)
	}
	if r, err := d.ApplyFiles(t.Context(), "restore", []string{ticket(t, d, true)}); err != nil || r.Completed != 1 {
		t.Fatal(r, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != strings.Repeat("test", 4096) {
		t.Fatal("original content lost", err)
	}
	if r, err := d.ReviewFiles(t.Context(), true); err != nil || r.Count != 0 {
		t.Fatal(r, err)
	}
}

func TestConfirmationAndRecheck(t *testing.T) {
	d := testDisk(t)
	path := sampleCache(t, d)
	id := ticket(t, d, false)
	next := ticket(t, d, false)
	if _, err := d.ApplyFiles(t.Context(), "store", []string{id}); err == nil {
		t.Fatal("stale selection")
	}
	d.files.confirm = func(context.Context, string, []FileRow) (bool, error) { return false, nil }
	if r, err := d.ApplyFiles(t.Context(), "store", []string{next}); err != nil || !r.Cancelled {
		t.Fatal(r, err)
	}
	if _, err := os.Stat(d.recoveryRoot()); !os.IsNotExist(err) {
		t.Fatal("cancel created state")
	}
	d.files.confirm = func(context.Context, string, []FileRow) (bool, error) {
		return true, os.WriteFile(path, []byte("updated"), 0600)
	}
	if r, err := d.ApplyFiles(t.Context(), "store", []string{next}); err != nil || r.Skipped != 1 {
		t.Fatal(r, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "updated" {
		t.Fatal(err)
	}
	if r, err := d.ReviewFiles(t.Context(), false); err != nil || r.Count != 0 {
		t.Fatal("recent cache selected", r, err)
	}
}

func TestHardLinksAndOpenFilesSkipped(t *testing.T) {
	d := testDisk(t)
	path := sampleCache(t, d)
	alias := filepath.Join(d.home, "alias")
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	if r, err := d.ReviewFiles(t.Context(), false); err != nil || r.Count != 0 {
		t.Fatal(r, err)
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	id := ticket(t, d, false)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if r, err := d.ApplyFiles(t.Context(), "store", []string{id}); err != nil || r.Skipped != 1 {
		t.Fatal(r, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestLargeFilesReadOnly(t *testing.T) {
	d := testDisk(t)
	d.largeChoice.path = d.home
	if err := os.Mkdir(filepath.Join(d.home, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"small", "nested/large", "largest"} {
		if err := os.WriteFile(filepath.Join(d.home, name), make([]byte, (i+1)*1024*1024), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(d.home, "largest"), filepath.Join(d.home, "z")); err != nil {
		t.Fatal(err)
	}
	r, err := d.LargeFiles(t.Context(), -1, 2)
	if err != nil || !r.ReadOnly || r.Count != 2 || len(r.Items) != 2 || r.Items[0].ID != "" || r.Items[0].Bytes < r.Items[1].Bytes || r.Bytes != r.Items[0].Bytes+r.Items[1].Bytes {
		t.Fatal(r, err)
	}
	if _, err := d.LargeFiles(t.Context(), -1, 0); err == nil {
		t.Fatal("invalid threshold")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.LargeFiles(ctx, -1, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestDamagedBatchAndRecycle(t *testing.T) {
	d := testDisk(t)
	sampleCache(t, d)
	if r, err := d.ApplyFiles(t.Context(), "store", []string{ticket(t, d, false)}); err != nil || r.Completed != 1 {
		t.Fatal(r, err)
	}
	id := ticket(t, d, true)
	stored := d.files.tickets[id].stored
	manifest := filepath.Join(filepath.Dir(stored), manifestName)
	orig, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{string(orig) + "truncated", "[{\"Relative\":\"../escape\"}]", "[]"} {
		if err := os.WriteFile(manifest, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if r, err := d.ReviewFiles(t.Context(), true); err != nil || r.Count != 0 || r.Warnings == 0 {
			t.Fatal(r, err)
		}
		if _, err := os.Stat(stored); err != nil {
			t.Fatal("payload lost", err)
		}
	}
	if err := os.WriteFile(manifest, orig, 0600); err != nil {
		t.Fatal(err)
	}
	d.files.recycle = func(path string) error {
		if path != stored {
			t.Fatal("unapproved file", path)
		}
		return os.Rename(path, filepath.Join(d.home, "mock-trash"))
	}
	if r, err := d.ApplyFiles(t.Context(), "trash", []string{ticket(t, d, true)}); err != nil || r.Completed != 1 {
		t.Fatal(r, err)
	}
	if r, err := d.ReviewFiles(t.Context(), true); err != nil || r.Count != 0 || r.Warnings != 0 {
		t.Fatal(r, err)
	}
}

func TestOnlyOldRecognizedPackageContent(t *testing.T) {
	d := testDisk(t)
	root := d.safeCaches()[1].Path
	content := "content-v2/sha512/aa/bb/" + strings.Repeat("a", 124)
	for _, rel := range []string{content, "index-v5/aa/bb/" + strings.Repeat("b", 60), "unknown", "content-v2/notes.txt"} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, 8192), 0600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-8 * 24 * time.Hour)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	id := ticket(t, d, false)
	if d.files.tickets[id].row.Path != filepath.Join(root, content) {
		t.Fatal("wrong package path")
	}
	if err := os.Mkdir(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if r, err := d.ApplyFiles(t.Context(), "store", []string{id}); err != nil || r.Skipped != 1 {
		t.Fatal(r, err)
	}
}

func TestRecoveryRejectsLinkedParent(t *testing.T) {
	d := testDisk(t)
	original := sampleCache(t, d)
	dir := filepath.Dir(original)
	originalDir := dir + "-original"
	id := ticket(t, d, false)
	if err := os.Rename(dir, originalDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(originalDir, dir); err != nil {
		t.Skip(err)
	}
	if r, err := d.ApplyFiles(t.Context(), "store", []string{id}); err != nil || r.Skipped != 1 {
		t.Fatal(r, err)
	}
	if _, err := os.Stat(original); err != nil {
		t.Fatal(err)
	}
}
