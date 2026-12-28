//go:build !darwin && !linux && !windows

package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/zkevindev/DiskKite/internal/scan"
)

func scanHiddenSpace(ctx context.Context, home string) (HiddenSpaceReport, error) {
	report := HiddenSpaceReport{
		ReadOnly:   true,
		Supported:  false,
		TrashBytes: -1,
		Snapshots:  []SnapshotEntry{},
		Backups:    []BackupEntry{},
	}
	recDir := filepath.Join(home, ".diskkite-recovery")
	if _, err := os.Lstat(recDir); err == nil {
		if res, err := scan.Tree(ctx, recDir, nil); err == nil {
			report.RecoveryBytes = res.Bytes
		}
	}
	return report, ctx.Err()
}
