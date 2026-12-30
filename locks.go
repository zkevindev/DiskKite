package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo"
)

// FileLockHolder describes a process currently holding an open handle,
// working directory, or memory mapping on a target file or directory.
type FileLockHolder struct {
	PID        int    `json:"pid"`
	Process    string `json:"process"`
	User       string `json:"user,omitempty"`
	Executable string `json:"executable,omitempty"`
	Command    string `json:"command,omitempty"`
	FD         string `json:"fd,omitempty"`
	Mode       string `json:"mode,omitempty"`
	FilePath   string `json:"filePath"`
}

// FileLockReport is a strictly read-only snapshot of processes holding a path.
type FileLockReport struct {
	ReadOnly  bool             `json:"readOnly"`
	Target    string           `json:"target"`
	IsDir     bool             `json:"isDir"`
	SizeBytes int64            `json:"sizeBytes,omitempty"`
	Count     int              `json:"count"`
	Holders   []FileLockHolder `json:"holders"`
	Note      string           `json:"note,omitempty"`
	Warnings  []string         `json:"warnings,omitempty"`
}

const maxLockHolders = 200

func normalizeLockPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "/System/Volumes/Data/") {
		p = strings.TrimPrefix(p, "/System/Volumes/Data")
	}
	return filepath.Clean(p)
}

func lockPathMatches(candidate, target, resolved string, isDir bool) bool {
	if candidate == "" {
		return false
	}
	candidate = normalizeLockPath(candidate)
	matchOne := func(base string) bool {
		base = normalizeLockPath(base)
		if base == "" {
			return false
		}
		if candidate == base {
			return true
		}
		if !isDir {
			return false
		}
		sep := string(filepath.Separator)
		if strings.HasSuffix(base, sep) {
			return strings.HasPrefix(candidate, base)
		}
		return strings.HasPrefix(candidate, base+sep)
	}
	return matchOne(target) || (resolved != "" && resolved != target && matchOne(resolved))
}

func cleanLockHolders(raw []FileLockHolder) ([]FileLockHolder, bool) {
	selfPID := os.Getpid()
	seen := make(map[string]bool, len(raw))
	out := make([]FileLockHolder, 0, len(raw))
	for _, h := range raw {
		if h.PID <= 0 || h.PID == selfPID {
			continue
		}
		h.Process = strings.TrimSpace(h.Process)
		h.FilePath = normalizeLockPath(h.FilePath)
		if h.Process == "" && h.Executable != "" {
			h.Process = filepath.Base(h.Executable)
		}
		if h.Process == "" {
			h.Process = "unknown"
		}
		key := strings.Join([]string{
			h.Process,
			strconv.Itoa(h.PID),
			h.FD,
			h.FilePath,
		}, "\x00")
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, h)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].PID != out[j].PID {
			return out[i].PID < out[j].PID
		}
		if out[i].FilePath != out[j].FilePath {
			return out[i].FilePath < out[j].FilePath
		}
		return out[i].FD < out[j].FD
	})
	truncated := false
	if len(out) > maxLockHolders {
		out = out[:maxLockHolders]
		truncated = true
	}
	return out, truncated
}

// InspectFileLocks checks which processes currently hold open file descriptors,
// working directories, or mappings on target. Strictly read-only.
func (d *Disk) InspectFileLocks(ctx context.Context, target string) (FileLockReport, error) {
	target = strings.TrimSpace(target)
	if target == "" || strings.IndexFunc(target, unicode.IsControl) >= 0 {
		return FileLockReport{}, errors.New("请提供有效的文件或目录路径")
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return FileLockReport{}, err
	}
	clean := normalizeLockPath(abs)
	info, err := os.Lstat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return FileLockReport{}, errors.New("目标路径不存在，请核对路径")
		}
		return FileLockReport{}, err
	}
	resolved := clean
	if r, err := filepath.EvalSymlinks(clean); err == nil && r != "" {
		resolved = normalizeLockPath(r)
	}
	var size int64
	if !info.IsDir() {
		size = info.Size()
	}
	holders, note, warnings, err := findFileLocks(ctx, clean, resolved, info.IsDir())
	if err != nil {
		return FileLockReport{}, err
	}
	holders, truncated := cleanLockHolders(holders)
	if truncated {
		warnings = append(warnings, "占用句柄过多，仅展示前 200 条记录")
	}
	if note == "" && len(holders) == 0 {
		note = "未发现当前用户可见进程占用该路径"
	}
	return FileLockReport{
		ReadOnly:  true,
		Target:    clean,
		IsDir:     info.IsDir(),
		SizeBytes: size,
		Count:     len(holders),
		Holders:   holders,
		Note:      note,
		Warnings:  warnings,
	}, nil
}

// ChooseLockPath opens a native file/folder picker for lock inspection.
func (d *Disk) ChooseLockPath(directory bool) (string, error) {
	title := "选择要排查占用的文件"
	if directory {
		title = "选择要排查占用的目录"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    mygo.FocusedWindow(),
		Directory: directory,
		Title:     title,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return filepath.Clean(paths[0]), nil
}
