package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestToolchainsScanProtectsActiveAndTrashesOld(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	nvmRoot := filepath.Join(home, ".nvm", "versions", "node")
	activeDir := filepath.Join(nvmRoot, "v22.11.0")
	oldDir := filepath.Join(nvmRoot, "v18.19.0")
	for _, dir := range []string{activeDir, oldDir, filepath.Join(home, ".nvm", "alias")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".nvm", "alias", "default"), []byte("v22.11.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(activeDir, "node"), make([]byte, 4096), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "node"), make([]byte, 8192), 0600); err != nil {
		t.Fatal(err)
	}

	d := &Disk{home: home}
	d.toolchains.confirm = func(context.Context, []ToolchainItem) (bool, error) { return true, nil }
	var trashed []string
	d.toolchains.trash = func(p string) error {
		trashed = append(trashed, p)
		return os.RemoveAll(p)
	}

	report, err := d.Toolchains(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var oldID string
	foundActive := false
	for _, item := range report.Items {
		if item.Path == activeDir {
			foundActive = true
			if item.Eligible || !item.Active || item.ID != "" {
				t.Fatalf("active nvm version must be protected: %+v", item)
			}
		}
		if item.Path == oldDir {
			if !item.Eligible || item.Active || item.ID == "" {
				t.Fatalf("old nvm version should be eligible: %+v", item)
			}
			oldID = item.ID
		}
	}
	if !foundActive || oldID == "" {
		t.Fatalf("expected active and old nvm versions in report: %+v", report.Items)
	}
	res, err := d.TrashToolchains(context.Background(), []string{oldID})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0] != oldDir || len(trashed) != 1 {
		t.Fatalf("unexpected trash result: %+v trashed=%v", res, trashed)
	}
	if _, err := os.Stat(activeDir); err != nil {
		t.Fatalf("active version must remain untouched: %v", err)
	}
}
