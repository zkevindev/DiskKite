//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHiddenSpaceWindowsWSL2VHDX(t *testing.T) {
	home := t.TempDir()
	localApp := filepath.Join(home, "AppData", "Local")
	vhdxDir := filepath.Join(localApp, "Packages", "CanonicalGroupLimited.Ubuntu", "LocalState")
	if err := os.MkdirAll(vhdxDir, 0755); err != nil {
		t.Fatal(err)
	}
	vhdxPath := filepath.Join(vhdxDir, "ext4.vhdx")
	if err := os.WriteFile(vhdxPath, make([]byte, 16384), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", localApp)

	report, err := scanHiddenSpace(t.Context(), home)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Supported || !report.ReadOnly {
		t.Fatalf("expected supported read-only report on Windows, got %+v", report)
	}
	found := false
	for _, item := range report.Diagnostics {
		if item.Path == vhdxPath && item.Bytes == 16384 && strings.Contains(item.Command, "Optimize-VHD") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected WSL2 ext4.vhdx diagnostic in %+v", report.Diagnostics)
	}
}
