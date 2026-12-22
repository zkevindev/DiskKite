package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallersScanAndTrash(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dl := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(dl, 0700); err != nil {
		t.Fatal(err)
	}
	dmg := filepath.Join(dl, "SampleApp-1.0.dmg")
	note := filepath.Join(dl, "notes.txt")
	if err := os.WriteFile(dmg, make([]byte, 16384), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note, []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}

	d := &Disk{home: home}
	d.installers.confirm = func(context.Context, []InstallerItem) (bool, error) { return true, nil }
	var trashed []string
	d.installers.trash = func(p string) error {
		trashed = append(trashed, p)
		return os.Remove(p)
	}

	report, err := d.Installers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Items) != 1 || report.Items[0].Path != dmg || !report.Items[0].Eligible || report.Items[0].ID == "" {
		t.Fatalf("unexpected installer report: %+v", report)
	}
	res, err := d.TrashInstallers(context.Background(), []string{report.Items[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0] != dmg || len(trashed) != 1 {
		t.Fatalf("unexpected installer trash result: %+v", res)
	}
	if _, err := os.Stat(note); err != nil {
		t.Fatalf("non-installer file must remain intact: %v", err)
	}
}
