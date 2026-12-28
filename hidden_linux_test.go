//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHiddenSpaceLinuxTrashAndRecovery(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	trashFiles := filepath.Join(home, ".local", "share", "Trash", "files")
	if err := os.MkdirAll(trashFiles, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(trashFiles, "old.bin"), make([]byte, 8192), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))

	report, err := scanHiddenSpace(t.Context(), home)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Supported || !report.ReadOnly {
		t.Fatalf("expected supported read-only report on Linux, got %+v", report)
	}
	if report.TrashBytes <= 0 {
		t.Fatalf("expected positive TrashBytes, got %d", report.TrashBytes)
	}
}
