//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLocalSnapshots(t *testing.T) {
	raw := `Snapshots for disk /:
com.apple.TimeMachine.2026-12-20-101500.local
com.apple.TimeMachine.2026-12-22-183045.local
com.apple.TimeMachine.2026-12-20-101500.local
`
	snaps := parseLocalSnapshots(raw)
	if len(snaps) != 2 || snaps[0].Date != "2026-12-22-183045" || snaps[1].Command != "tmutil deletelocalsnapshots 2026-12-20-101500" {
		t.Fatal(snaps)
	}
}

func TestHiddenSpaceScanAndBackups(t *testing.T) {
	d := testDisk(t)
	ctx := t.Context()

	backupDir := filepath.Join(d.home, "Library", "Application Support", "MobileSync", "Backup", "00008130-TESTBACKUP")
	projectFiles(t, backupDir, "Manifest.db")
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Device Name</key><string>我的 iPhone</string>
<key>Product Name</key><string>iPhone 16 Pro</string>
<key>Product Version</key><string>18.2</string>
</dict></plist>`
	if err := os.WriteFile(filepath.Join(backupDir, "Info.plist"), []byte(plist), 0600); err != nil {
		t.Fatal(err)
	}
	projectFiles(t, filepath.Join(d.home, ".Trash"), "deleted.bin")
	projectFiles(t, filepath.Join(d.home, ".diskkite-recovery"), "batch/item.bin")

	report, err := d.HiddenSpace(ctx)
	if err != nil || !report.ReadOnly || !report.Supported || report.TotalBytes <= 0 {
		t.Fatal(report, err)
	}
	if len(report.Backups) != 1 || report.Backups[0].Name != "我的 iPhone" || report.Backups[0].Device != "iPhone 16 Pro" || report.Backups[0].Version != "18.2" || report.BackupsBytes <= 0 {
		t.Fatal(report.Backups)
	}
	if report.TrashBytes <= 0 || report.RecoveryBytes <= 0 {
		t.Fatal(report.TrashBytes, report.RecoveryBytes)
	}
	if !strings.HasPrefix(report.Backups[0].Path, d.home) {
		t.Fatal(report.Backups[0].Path)
	}
}
