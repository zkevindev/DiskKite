//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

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

	// DiskKite recovery zone
	recDir := filepath.Join(home, ".diskkite-recovery")
	if _, err := os.Lstat(recDir); err == nil {
		if res, err := scan.Tree(ctx, recDir, nil); err == nil {
			report.RecoveryBytes = res.Bytes
		}
	}

	// 1. WSL2 & Docker Desktop virtual disks (ext4.vhdx / docker_data.vhdx)
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		localAppData = filepath.Join(home, "AppData", "Local")
	}
	var vhdxPaths []string
	for _, pattern := range []string{
		filepath.Join(localAppData, "Packages", "*", "LocalState", "*.vhdx"),
		filepath.Join(localAppData, "Docker", "wsl", "*", "*.vhdx"),
		filepath.Join(localAppData, "Docker", "wsl", "disk", "*.vhdx"),
		filepath.Join(localAppData, "wsl", "*", "*.vhdx"),
	} {
		if matches, err := filepath.Glob(pattern); err == nil {
			vhdxPaths = append(vhdxPaths, matches...)
		}
	}
	seenVHDX := map[string]bool{}
	for _, p := range vhdxPaths {
		if ctx.Err() != nil {
			break
		}
		clean := filepath.Clean(p)
		if seenVHDX[clean] {
			continue
		}
		seenVHDX[clean] = true
		st, err := os.Lstat(clean)
		if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 {
			continue
		}
		label := filepath.Base(filepath.Dir(filepath.Dir(clean))) + " / " + filepath.Base(clean)
		report.Diagnostics = append(report.Diagnostics, HiddenItem{
			Group:   "WSL2 与虚拟磁盘",
			Name:    "WSL2 虚拟磁盘 (" + label + ")",
			Detail:  "WSL2 / Docker 删除内部文件后 .vhdx 默认不会自动收缩。先关闭 WSL，再以管理员权限压缩虚拟磁盘。",
			Path:    clean,
			Bytes:   st.Size(),
			Command: fmt.Sprintf(`wsl --shutdown && Optimize-VHD -Path "%s" -Mode Full`, clean),
		})
		report.DiagnosticsBytes += st.Size()
	}

	// 2. Hibernation & page files on system drive
	sysDrive := filepath.VolumeName(home)
	if sysDrive == "" {
		sysDrive = "C:"
	}
	if st, err := os.Lstat(sysDrive + `\hiberfil.sys`); err == nil && st.Size() > 0 {
		report.Diagnostics = append(report.Diagnostics, HiddenItem{
			Group:   "Windows 系统保留文件",
			Name:    "休眠文件 (hiberfil.sys)",
			Detail:  "如不使用休眠或快速启动，可以管理员终端关闭休眠以立即释放此部分空间。",
			Path:    sysDrive + `\hiberfil.sys`,
			Bytes:   st.Size(),
			Command: "powercfg /h off",
		})
		report.DiagnosticsBytes += st.Size()
	}
	if st, err := os.Lstat(sysDrive + `\pagefile.sys`); err == nil && st.Size() > 0 {
		report.Diagnostics = append(report.Diagnostics, HiddenItem{
			Group:  "Windows 系统保留文件",
			Name:   "虚拟内存分页文件 (pagefile.sys)",
			Detail: "由 Windows 动态管理的虚拟内存交换文件（仅只读诊断）。",
			Path:   sysDrive + `\pagefile.sys`,
			Bytes:  st.Size(),
		})
		report.DiagnosticsBytes += st.Size()
	}

	// 3. User TEMP directory
	if tempDir := os.TempDir(); filepath.IsAbs(tempDir) {
		if res, err := scan.Tree(ctx, tempDir, nil); err == nil && res.Bytes > 0 {
			report.Diagnostics = append(report.Diagnostics, HiddenItem{
				Group:  "临时与待清理目录",
				Name:   "用户临时目录 (%TEMP%)",
				Detail: "部分安装程序与编译器会在此留下临时目录，可在定位目录后按需清理。",
				Path:   tempDir,
				Bytes:  res.Bytes,
			})
			report.DiagnosticsBytes += res.Bytes
		}
	}

	sort.SliceStable(report.Diagnostics, func(i, j int) bool {
		return report.Diagnostics[i].Bytes > report.Diagnostics[j].Bytes
	})
	return report, ctx.Err()
}
