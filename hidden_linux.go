//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/zkevindev/DiskKite/internal/scan"
)

func scanHiddenSpace(ctx context.Context, home string) (HiddenSpaceReport, error) {
	if err := ctx.Err(); err != nil {
		return HiddenSpaceReport{}, err
	}
	vol, _ := volumeAt(home)
	report := HiddenSpaceReport{
		ReadOnly:                true,
		Supported:               true,
		TotalBytes:              vol.Total,
		AvailableBytes:          vol.Available,
		ImportantAvailableBytes: vol.Available,
		TrashBytes:              -1,
		Snapshots:               []SnapshotEntry{},
		Backups:                 []BackupEntry{},
		Diagnostics:             []HiddenItem{},
	}

	// User Trash (~/.local/share/Trash/files)
	trashDir := filepath.Join(userDataDir(home), "Trash", "files")
	if _, err := os.Lstat(trashDir); err == nil {
		if res, err := scan.Tree(ctx, trashDir, nil); err == nil {
			report.TrashBytes = res.Bytes
		}
	} else if os.IsNotExist(err) {
		report.TrashBytes = 0
	}

	// DiskKite recovery zone
	recDir := filepath.Join(home, ".diskkite-recovery")
	if _, err := os.Lstat(recDir); err == nil {
		if res, err := scan.Tree(ctx, recDir, nil); err == nil {
			report.RecoveryBytes = res.Bytes
		}
	}

	// Systemd journal logs (/var/log/journal)
	journalDir := "/var/log/journal"
	if st, err := os.Lstat(journalDir); err == nil && st.IsDir() {
		if res, err := scan.Tree(ctx, journalDir, nil); err == nil && res.Bytes > 0 {
			report.Diagnostics = append(report.Diagnostics, HiddenItem{
				Group:   "系统日志与快照",
				Name:    "systemd 日志归档 (/var/log/journal)",
				Detail:  "systemd journal 长期积累可能占用数 GiB，可按需限制保留体积。",
				Path:    journalDir,
				Bytes:   res.Bytes,
				Command: "sudo journalctl --vacuum-size=200M",
			})
			report.DiagnosticsBytes += res.Bytes
		}
	}

	// Snap cache (/var/lib/snapd/cache)
	snapCache := "/var/lib/snapd/cache"
	if st, err := os.Lstat(snapCache); err == nil && st.IsDir() {
		if res, err := scan.Tree(ctx, snapCache, nil); err == nil && res.Bytes > 0 {
			report.Diagnostics = append(report.Diagnostics, HiddenItem{
				Group:   "系统包与容器",
				Name:    "Snap 下载缓存 (/var/lib/snapd/cache)",
				Detail:  "Snap 保留的历史包缓存与旧版本修订。",
				Path:    snapCache,
				Bytes:   res.Bytes,
				Command: "snap list --all",
			})
			report.DiagnosticsBytes += res.Bytes
		}
	}

	// Flatpak runtime store (~/.local/share/flatpak)
	flatpakDir := filepath.Join(userDataDir(home), "flatpak")
	if st, err := os.Lstat(flatpakDir); err == nil && st.IsDir() {
		if res, err := scan.Tree(ctx, flatpakDir, nil); err == nil && res.Bytes > 0 {
			report.Diagnostics = append(report.Diagnostics, HiddenItem{
				Group:   "系统包与容器",
				Name:    "Flatpak 用户运行时 (~/.local/share/flatpak)",
				Detail:  "卸载应用后可能残留未被引用的 Flatpak 运行时，可运行下方命令安全清理。",
				Path:    flatpakDir,
				Bytes:   res.Bytes,
				Command: "flatpak uninstall --unused",
			})
			report.DiagnosticsBytes += res.Bytes
		}
	}

	// Detect Btrfs / ZFS filesystems holding snapshots
	if raw, err := os.ReadFile("/proc/mounts"); err == nil {
		var fsTypes []string
		for line := range strings.SplitSeq(string(raw), "\n") {
			f := strings.Fields(line)
			if len(f) >= 3 && (f[2] == "btrfs" || f[2] == "zfs") {
				fsTypes = append(fsTypes, f[2]+" ("+f[1]+")")
			}
		}
		if len(fsTypes) > 0 {
			cmd := "sudo btrfs subvolume list /"
			if strings.HasPrefix(fsTypes[0], "zfs") {
				cmd = "zfs list -t snapshot"
			}
			report.Diagnostics = append(report.Diagnostics, HiddenItem{
				Group:   "系统日志与快照",
				Name:    "CoW 文件系统快照提示",
				Detail:  "检测到 " + strings.Join(fsTypes[:min(3, len(fsTypes))], "、") + "；删除大文件后若空间未释放，请检查快照占用。",
				Bytes:   0,
				Command: cmd,
			})
		}
	}

	return report, ctx.Err()
}
