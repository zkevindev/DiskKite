package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

func scanBusy(ctx context.Context) (func(string) bool, error) {
	list, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	busy := map[string]bool{}
	for _, e := range list {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		fds, err := os.ReadDir(filepath.Join(dir, "fd"))
		if os.IsPermission(err) {
			return nil, err
		}
		names := []string{"exe", "cwd"}
		for _, fd := range fds {
			names = append(names, filepath.Join("fd", fd.Name()))
		}
		for _, n := range names {
			target, err := os.Readlink(filepath.Join(dir, n))
			if err != nil || !filepath.IsAbs(target) {
				continue
			}
			for p := target; p != "/" && !busy[p]; p = filepath.Dir(p) {
				busy[p] = true
			}
		}
	}
	return func(p string) bool { return busy[p] }, nil
}
