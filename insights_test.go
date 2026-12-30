package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func insightDir(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func TestResidualsRequireOldContentsAndMissingApp(t *testing.T) {
	root := insightDir(t)
	old := time.Now().Add(-40 * 24 * time.Hour)
	for _, name := range []string{"missing", "installed", "unknown", "active", "newdir"} {
		dir := filepath.Join(root, name)
		sub := filepath.Join(dir, "nested")
		path := filepath.Join(sub, "file")
		if err := os.MkdirAll(sub, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, 16384), 0600); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{path, sub, dir} {
			if name == "active" && p == path || name == "newdir" && p == sub {
				continue
			}
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	missing := func(s string) (bool, error) {
		if s == "unknown" {
			return false, os.ErrPermission
		}
		return s != "installed", nil
	}
	sources := []residueSource{{root, "test", missing}}
	cutoff := time.Now().Add(-30 * 24 * time.Hour).UnixMilli()
	r, err := residuals(t.Context(), sources, cutoff)
	if err != nil || !r.ReadOnly || r.Warnings != 1 || r.Count != 1 || r.Bytes <= 0 || len(r.Items) != 1 {
		t.Fatal(r, err)
	}
	item := r.Items[0]
	if item.ID != "" || filepath.Base(item.Path) != "missing" || item.ModifiedAt > cutoff {
		t.Fatal(item)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := residuals(ctx, sources, cutoff); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestResidualTrashRejectsStaleTickets(t *testing.T) {
	d := testDisk(t)
	if _, err := d.TrashResiduals(t.Context(), []string{"invalid"}); err == nil {
		t.Fatal("accepted invalid residual ticket")
	}
	if _, err := d.TrashResiduals(t.Context(), nil); err == nil {
		t.Fatal("accepted empty residual selection")
	}
}

func TestHistoryExplicitBoundedAndCorrupt(t *testing.T) {
	home := insightDir(t)
	d := &Disk{home: home}
	points, err := d.SpaceHistory()
	if err != nil || points == nil || len(points) != 0 {
		t.Fatal(points, err)
	}
	dir := filepath.Join(home, ".diskkite")
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatal("read created history")
	}
	if _, err := d.DuplicateFiles(t.Context(), 1); err == nil {
		t.Fatal("unselected root")
	}
	for i := 1; i <= maxPoints+1; i++ {
		if _, err := spaceHistory(home, &SpacePoint{At: int64(i), Total: 500, Available: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	points, err = d.SpaceHistory()
	if err != nil || len(points) != maxPoints || points[0].At != 2 || points[maxPoints-1].Available != maxPoints+1 {
		t.Fatal(points, err)
	}
	path := filepath.Join(dir, historyName)
	for _, bad := range []string{"[", "null", `[{"at":1,"total":1,"available":2}]`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := spaceHistory(home, &SpacePoint{At: 5, Total: 10, Available: 5}); err == nil {
			t.Fatal("bad history accepted")
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != bad {
			t.Fatal("overwrote corrupt history", err)
		}
	}
}

func TestHistoryRefusesLink(t *testing.T) {
	home, other := insightDir(t), insightDir(t)
	if err := os.Symlink(other, filepath.Join(home, ".diskkite")); err != nil {
		t.Skip(err)
	}
	if _, err := spaceHistory(home, &SpacePoint{At: 1, Total: 10, Available: 5}); err == nil {
		t.Fatal("wrote through link")
	}
	if _, err := os.Stat(filepath.Join(other, historyName)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
