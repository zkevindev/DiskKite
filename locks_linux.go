//go:build linux

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func readLinuxProcessMeta(pidDir string) (name, exe, cmd string) {
	if raw, err := os.ReadFile(filepath.Join(pidDir, "comm")); err == nil {
		name = strings.TrimSpace(string(raw))
	}
	if link, err := os.Readlink(filepath.Join(pidDir, "exe")); err == nil {
		exe = strings.TrimSuffix(link, " (deleted)")
	}
	if raw, err := os.ReadFile(filepath.Join(pidDir, "cmdline")); err == nil && len(raw) > 0 {
		parts := bytes.Split(bytes.TrimRight(raw, "\x00"), []byte{0})
		args := make([]string, 0, len(parts))
		for _, p := range parts {
			if len(p) > 0 {
				args = append(args, string(p))
			}
		}
		if len(args) > 0 {
			cmd = sanitizePortCommand(strings.Join(args, " "), exe)
		}
	}
	return name, exe, cmd
}

func findFileLocks(ctx context.Context, target, resolved string, isDir bool) ([]FileLockHolder, string, []string, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, "无法读取 /proc 进程信息", nil, nil
	}
	var holders []FileLockHolder
	var skipped int
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil, "", nil, ctx.Err()
		}
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		pidDir := filepath.Join("/proc", entry.Name())
		var matched []struct {
			fd, mode, path string
		}
		if cwd, err := os.Readlink(filepath.Join(pidDir, "cwd")); err == nil {
			cwd = strings.TrimSuffix(cwd, " (deleted)")
			if lockPathMatches(cwd, target, resolved, isDir) {
				matched = append(matched, struct{ fd, mode, path string }{"cwd", "cwd", cwd})
			}
		}
		fds, err := os.ReadDir(filepath.Join(pidDir, "fd"))
		if err != nil {
			if os.IsPermission(err) {
				skipped++
			}
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(pidDir, "fd", fd.Name()))
			if err != nil {
				continue
			}
			link = strings.TrimSuffix(link, " (deleted)")
			if !strings.HasPrefix(link, "/") {
				continue
			}
			if lockPathMatches(link, target, resolved, isDir) {
				matched = append(matched, struct{ fd, mode, path string }{fd.Name(), "open", link})
			}
		}
		if len(matched) == 0 {
			continue
		}
		name, exe, cmd := readLinuxProcessMeta(pidDir)
		for _, m := range matched {
			holders = append(holders, FileLockHolder{
				PID:        pid,
				Process:    name,
				Executable: exe,
				Command:    cmd,
				FD:         m.fd,
				Mode:       m.mode,
				FilePath:   m.path,
			})
		}
	}
	var warnings []string
	if skipped > 0 {
		warnings = append(warnings, "部分其他用户或系统进程受权限限制未能核查")
	}
	return holders, "", warnings, nil
}
