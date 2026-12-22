package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLargeFilesReviewAndRecovery(t *testing.T) {
	d, _ := copiesFixture(t)
	scanLarge := func() FileReport {
		t.Helper()
		r, err := d.LargeFiles(t.Context(), -1, 1)
		if err != nil || r.ReadOnly || len(r.Items) != 8 {
			t.Fatal(r, err)
		}
		return r
	}
	r := scanLarge()
	var chosen FileRow
	for _, row := range r.Items {
		name := filepath.Base(row.Path)
		protected := name == "x" || name == "data"
		if protected != (row.ID == "") {
			t.Fatal(row)
		}
		if name == "a.txt" {
			chosen = row
		}
	}
	if chosen.ID == "" || chosen.Kind != "documents" {
		t.Fatal(chosen)
	}
	cli, err := largeFiles(t.Context(), d.largeChoice.current(), 1)
	if err != nil || !cli.ReadOnly {
		t.Fatal(err)
	}
	for _, row := range cli.Items {
		if row.ID != "" {
			t.Fatal(row)
		}
	}
	ids := []string{chosen.ID}
	for _, action := range []string{"restore", "trash", "store", "duplicate"} {
		if _, err := d.ApplyFiles(t.Context(), action, ids); !errors.Is(err, staleFiles) {
			t.Fatal(action, err)
		}
	}
	for _, bad := range [][]string{nil, {chosen.Path}, {chosen.ID, chosen.ID}, {chosen.ID, "fake"}} {
		if _, err := d.ApplyFiles(t.Context(), "large", bad); !errors.Is(err, staleFiles) {
			t.Fatal(bad, err)
		}
	}
	approve := false
	d.files.confirm = func(_ context.Context, action string, rows []FileRow) (bool, error) {
		if action != "large" || len(rows) != 1 || rows[0] != chosen {
			t.Fatal(action, rows)
		}
		return approve, nil
	}
	if result, err := d.ApplyFiles(t.Context(), "large", ids); err != nil || !result.Cancelled {
		t.Fatal(result, err)
	}
	if _, err := os.Stat(d.recoveryRoot()); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	approve = true
	if result, err := d.ApplyFiles(t.Context(), "large", ids); err != nil || result.Completed != 1 || result.Bytes != chosen.Bytes {
		t.Fatal(result, err)
	}
	if _, err := os.Stat(chosen.Path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, err := d.ApplyFiles(t.Context(), "large", ids); !errors.Is(err, staleFiles) {
		t.Fatal(err)
	}
	fresh := &Disk{home: d.home}
	fresh.files.confirm = func(context.Context, string, []FileRow) (bool, error) { return true, nil }
	restore := func(want int) {
		t.Helper()
		stored, err := fresh.ReviewFiles(t.Context(), true)
		if err != nil || len(stored.Items) != 1 || stored.Items[0].Kind != "大文件" || stored.Items[0].Path != chosen.Path {
			t.Fatal(stored, err)
		}
		ids := []string{stored.Items[0].ID}
		if _, err := fresh.ApplyFiles(t.Context(), "large", ids); !errors.Is(err, staleFiles) {
			t.Fatal(err)
		}
		result, err := fresh.ApplyFiles(t.Context(), "restore", ids)
		if err != nil || result.Completed != want {
			t.Fatal(result, err)
		}
	}
	if err := os.WriteFile(chosen.Path, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	restore(0)
	if data, err := os.ReadFile(chosen.Path); err != nil || string(data) != "new" {
		t.Fatal(err)
	}
	if err := os.Remove(chosen.Path); err != nil {
		t.Fatal(err)
	}
	restore(1)
	if data, err := os.ReadFile(chosen.Path); err != nil || !bytes.Equal(data, bytes.Repeat([]byte{1}, 1<<20)) {
		t.Fatal(err)
	}
}

func TestLargeFilesRejectChangedAndExpiredSelections(t *testing.T) {
	d := testDisk(t)
	dir := filepath.Join(d.home, "Downloads")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	d.largeChoice.path = dir
	path := filepath.Join(dir, "only-copy.mp4")
	if err := os.WriteFile(path, bytes.Repeat([]byte{2}, 1<<20), 0600); err != nil {
		t.Fatal(err)
	}
	ticket := func() string {
		t.Helper()
		r, err := d.LargeFiles(t.Context(), -1, 1)
		if err != nil || r.ReadOnly || len(r.Items) != 1 || r.Items[0].ID == "" {
			t.Fatal(r, err)
		}
		return r.Items[0].ID
	}
	id := ticket()
	current := ticket()
	if _, err := d.ApplyFiles(t.Context(), "large", []string{id}); !errors.Is(err, staleFiles) {
		t.Fatal(err)
	}
	if _, err := d.SaveExclusions([]string{"*.mp4"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ApplyFiles(t.Context(), "large", []string{current}); !errors.Is(err, staleFiles) {
		t.Fatal(err)
	}
	if r, err := d.LargeFiles(t.Context(), -1, 1); err != nil || !r.ReadOnly || r.Count != 0 {
		t.Fatal(r, err)
	}
	if _, err := d.SaveExclusions(nil); err != nil {
		t.Fatal(err)
	}
	id = ticket()
	d.files.confirm = func(context.Context, string, []FileRow) (bool, error) {
		return true, os.WriteFile(path, []byte("replaced"), 0600)
	}
	if result, err := d.ApplyFiles(t.Context(), "large", []string{id}); err != nil || result.Skipped != 1 || result.Completed != 0 {
		t.Fatal(result, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "replaced" {
		t.Fatal(err)
	}
}
