package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestArchivesScanDetectsUnpackedSiblingAndProtectsStandalone(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dl := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(filepath.Join(dl, "dataset"), 0700); err != nil {
		t.Fatal(err)
	}
	unpackedZip := filepath.Join(dl, "dataset.zip")
	standaloneZip := filepath.Join(dl, "backup-only.zip")
	payload := make([]byte, 6<<20)
	if err := os.WriteFile(unpackedZip, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(standaloneZip, payload, 0600); err != nil {
		t.Fatal(err)
	}

	d := &Disk{home: home}
	d.archives.confirm = func(context.Context, []ArchiveItem) (bool, error) { return true, nil }
	var trashed []string
	d.archives.trash = func(p string) error {
		trashed = append(trashed, p)
		return os.Remove(p)
	}

	report, err := d.ArchivesAndVMs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Items) != 1 || report.Items[0].Path != unpackedZip || !report.Items[0].Eligible || report.Items[0].ID == "" {
		t.Fatalf("expected only unpacked sibling archive, got: %+v", report.Items)
	}
	res, err := d.TrashArchives(context.Background(), []string{report.Items[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0] != unpackedZip || len(trashed) != 1 {
		t.Fatalf("unexpected trash result: %+v", res)
	}
	if _, err := os.Stat(standaloneZip); err != nil {
		t.Fatalf("standalone zip must never be touched: %v", err)
	}
}
