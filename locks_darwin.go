//go:build darwin

package main

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func parseLsofFDMode(fd string) string {
	switch fd {
	case "cwd", "rtd":
		return "cwd"
	case "txt", "mem":
		return "mmap"
	}
	if len(fd) == 0 {
		return "open"
	}
	switch fd[len(fd)-1] {
	case 'r':
		return "read"
	case 'w':
		return "write"
	case 'u':
		return "read/write"
	default:
		return "open"
	}
}

func parseLsofLocks(data []byte, target, resolved string, isDir bool) []FileLockHolder {
	var holders []FileLockHolder
	var pid int
	var procName, user, fd string
	for raw := range bytes.SplitSeq(data, []byte{0}) {
		field := strings.TrimLeft(string(raw), "\n")
		if len(field) < 2 {
			continue
		}
		val := field[1:]
		switch field[0] {
		case 'p':
			pid, _ = strconv.Atoi(val)
			procName = ""
			user = ""
			fd = ""
		case 'c':
			procName = val
		case 'L':
			user = val
		case 'f':
			fd = val
		case 'n':
			if pid <= 0 || !strings.HasPrefix(val, "/") {
				continue
			}
			norm := normalizeLockPath(val)
			if strings.HasPrefix(norm, "/tmp/") {
				norm = "/private" + norm
			}
			if !lockPathMatches(norm, target, resolved, isDir) {
				continue
			}
			holders = append(holders, FileLockHolder{
				PID:      pid,
				Process:  procName,
				User:     user,
				FD:       fd,
				Mode:     parseLsofFDMode(fd),
				FilePath: norm,
			})
		}
	}
	return holders
}

func findFileLocks(ctx context.Context, target, resolved string, isDir bool) ([]FileLockHolder, string, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	var args []string
	if isDir {
		// Scanning process open tables once and filtering in Go avoids slow tree walks (`+D`).
		args = []string{"-nP", "-F0pcLfn"}
	} else {
		args = []string{"-nP", "-F0pcLfn", "--", resolved}
	}
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil && len(data) == 0 {
		if ctx.Err() != nil {
			return nil, "", nil, ctx.Err()
		}
		// lsof exits with code 1 when no process holds the target file.
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return []FileLockHolder{}, "", nil, nil
		}
	}

	holders := parseLsofLocks(data, target, resolved, isDir)
	if len(holders) == 0 {
		var warnings []string
		if stderr.Len() > 0 && isDir {
			warnings = append(warnings, "部分系统或其他用户进程受权限限制未能核查")
		}
		return []FileLockHolder{}, "", warnings, nil
	}

	// Enrich with executable paths and sanitized commands in one batch.
	pidSet := map[int]bool{}
	var pids []int
	for _, h := range holders {
		if !pidSet[h.PID] {
			pidSet[h.PID] = true
			pids = append(pids, h.PID)
		}
	}
	exeByPID := map[int]string{}
	if fn := portPIDPath(); fn != nil {
		buf := make([]byte, 4096)
		for _, pid := range pids {
			if n := fn(int32(pid), &buf[0], uint32(len(buf))); n > 0 {
				exeByPID[pid] = filepath.Clean(string(buf[:n]))
			}
		}
	}
	cmdByPID := map[int]string{}
	parts := make([]string, 0, len(pids))
	for _, pid := range pids {
		parts = append(parts, strconv.Itoa(pid))
	}
	if psRaw, err := exec.CommandContext(ctx, "/bin/ps", "-ww", "-o", "pid=,args=", "-p", strings.Join(parts, ",")).Output(); err == nil && len(psRaw) > 0 {
		cmdByPID = parsePSArgs(psRaw)
	}
	for i := range holders {
		if exe := exeByPID[holders[i].PID]; exe != "" {
			holders[i].Executable = exe
		}
		if rawCmd := cmdByPID[holders[i].PID]; rawCmd != "" {
			holders[i].Command = sanitizePortCommand(rawCmd, holders[i].Executable)
		}
	}

	var warnings []string
	if stderr.Len() > 0 {
		warnings = append(warnings, "仅显示当前用户权限可见的进程句柄")
	}
	return holders, "", warnings, nil
}
