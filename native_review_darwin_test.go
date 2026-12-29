//go:build !classic

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeMacManifest(t *testing.T) {
	d := sampleTrash(t)
	rel := wechatRoot + "/Data/Documents"
	dir := filepath.Join(d.home, rel, "app_data")
	path := filepath.Join(dir, "log/mm_20260101.xlog")
	oldSample(t, path)
	oldSample(t, filepath.Join(dir, "config/main.db"))
	for i, loc := range d.Locations() {
		if loc.Path != d.home {
			continue
		}
		o := scanOptions{source: sourceChoice{mode: locationMode, index: i, path: d.home}}
		p, err := d.spaceData(t.Context(), rel, o)
		if err != nil || len(p.rows) != 1 || p.rows[0].id == "" || p.rows[0].path != dir {
			t.Fatal(p.rows, err)
		}
		folders := []string{p.rows[0].id}
		rows, err := d.manifestRows(folders)
		if err != nil || len(rows) != 1 || rows[0].path != path || rows[0].id == "" {
			t.Fatal(rows, err)
		}
		if _, _, err := applyNative(t.Context(), d, "manifest", folders); err == nil {
			t.Fatal("folder accepted as a file")
		}
		d.confirmTrash = func(context.Context, []trashFile) (bool, error) { return false, nil }
		if _, cancelled, err := applyNative(t.Context(), d, "manifest", []string{rows[0].id}); err != nil || !cancelled {
			t.Fatal(cancelled, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("home location missing")
}
