//go:build darwin

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/zkevindev/DiskKite/internal/scan"
)

var tmSnapshotPattern = regexp.MustCompile(`com\.apple\.TimeMachine\.([0-9]{4}-[0-9]{2}-[0-9]{2}-[0-9]{6})\.local`)

func queryPurgeableSpace(ctx context.Context) (avail, important int64, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	script := `ObjC.import("Foundation"); const u=$.NSURL.fileURLWithPath("/System/Volumes/Data"); const p=Ref(); const q=Ref(); u.getResourceValueForKeyError(p, $.NSURLVolumeAvailableCapacityForImportantUsageKey, null); u.getResourceValueForKeyError(q, $.NSURLVolumeAvailableCapacityKey, null); JSON.stringify({avail:Number(ObjC.unwrap(q[0])), important:Number(ObjC.unwrap(p[0]))})`
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", script).Output()
	if err != nil {
		return 0, 0, false
	}
	var res struct {
		Avail     int64 `json:"avail"`
		Important int64 `json:"important"`
	}
	if json.Unmarshal(out, &res) != nil || res.Avail < 0 || res.Important < 0 {
		return 0, 0, false
	}
	return res.Avail, res.Important, true
}

func parseLocalSnapshots(raw string) []SnapshotEntry {
	out := []SnapshotEntry{}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSpace(line)
		m := tmSnapshotPattern.FindStringSubmatch(line)
		if len(m) < 2 || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		date := m[1]
		out = append(out, SnapshotEntry{
			Name:    m[0],
			Date:    date,
			Command: "tmutil deletelocalsnapshots " + date,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out
}

func listLocalSnapshots(ctx context.Context) ([]SnapshotEntry, int) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/tmutil", "listlocalsnapshots", "/").Output()
	if err != nil {
		return []SnapshotEntry{}, 1
	}
	return parseLocalSnapshots(string(out)), 0
}

func readBackupInfo(ctx context.Context, dir string) (device, product, version string) {
	plist := filepath.Join(dir, "Info.plist")
	if scan.CheckPath(plist) != nil {
		return "", "", ""
	}
	st, err := os.Lstat(plist)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 {
		return "", "", ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(reqCtx, "/usr/bin/plutil", "-convert", "json", "-o", "-", plist).Output()
	if err != nil {
		return "", "", ""
	}
	var info struct {
		DeviceName     string `json:"Device Name"`
		ProductName    string `json:"Product Name"`
		ProductVersion string `json:"Product Version"`
	}
	if json.Unmarshal(raw, &info) != nil {
		return "", "", ""
	}
	return strings.TrimSpace(info.DeviceName), strings.TrimSpace(info.ProductName), strings.TrimSpace(info.ProductVersion)
}

func scanMobileBackups(ctx context.Context, home string) ([]BackupEntry, int64, int) {
	root := filepath.Join(home, "Library", "Application Support", "MobileSync", "Backup")
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return []BackupEntry{}, 0, 0
	}
	if scan.CheckPath(root) != nil {
		return []BackupEntry{}, 0, 1
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return []BackupEntry{}, 0, 1
	}
	var out []BackupEntry
	var total int64
	warnings := 0
	for _, entry := range entries {
		if ctx.Err() != nil {
			return out, total, warnings
		}
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		res, err := scan.Tree(ctx, dir, nil)
		if err != nil {
			warnings++
			continue
		}
		warnings += res.Warnings
		device, product, version := readBackupInfo(ctx, dir)
		name := device
		if name == "" {
			name = entry.Name()
		}
		if product == "" {
			product = "iOS / iPadOS 设备备份"
		}
		out = append(out, BackupEntry{
			Name:       name,
			Device:     product,
			Version:    version,
			Path:       dir,
			Bytes:      res.Bytes,
			ModifiedAt: max(res.LatestModifiedAt, res.ModifiedAt),
		})
		total += res.Bytes
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bytes > out[j].Bytes })
	return out, total, warnings
}

func scanHiddenSpace(ctx context.Context, home string) (HiddenSpaceReport, error) {
	if err := ctx.Err(); err != nil {
		return HiddenSpaceReport{}, err
	}
	vol, err := readVolume()
	if err != nil {
		return HiddenSpaceReport{}, err
	}
	report := HiddenSpaceReport{
		ReadOnly:                true,
		Supported:               true,
		TotalBytes:              vol.Total,
		AvailableBytes:          vol.Available,
		ImportantAvailableBytes: vol.Available,
		TrashBytes:              -1,
		Snapshots:               []SnapshotEntry{},
		Backups:                 []BackupEntry{},
	}
	if avail, important, ok := queryPurgeableSpace(ctx); ok {
		report.AvailableBytes = avail
		report.ImportantAvailableBytes = max(important, avail)
		report.PurgeableBytes = max(int64(0), important-avail)
	}
	snaps, snapWarn := listLocalSnapshots(ctx)
	report.Snapshots = snaps
	report.Warnings += snapWarn

	backups, backupBytes, backupWarn := scanMobileBackups(ctx, home)
	report.Backups = backups
	report.BackupsBytes = backupBytes
	report.Warnings += backupWarn

	// Measure ~/.Trash if readable (macOS may restrict Trash without Full Disk Access).
	trashDir := filepath.Join(home, ".Trash")
	if res, err := scan.Tree(ctx, trashDir, nil); err == nil {
		report.TrashBytes = res.Bytes
	}
	// Measure DiskKite recovery zone if present.
	recDir := filepath.Join(home, ".diskkite-recovery")
	if _, err := os.Lstat(recDir); err == nil {
		if res, err := scan.Tree(ctx, recDir, nil); err == nil {
			report.RecoveryBytes = res.Bytes
		}
	}
	return report, ctx.Err()
}
