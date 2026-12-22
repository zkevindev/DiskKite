package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Look at accessible file descriptors of processes owned by this user.
// Refuse to proceed if procfs itself is unavailable.
func busyFiles(ctx context.Context) (func(string) bool, error) {
	procs, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	busy := map[string]bool{}
	for _, proc := range procs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if _, err := strconv.Atoi(proc.Name()); err != nil {
			continue
		}
		info, err := proc.Info()
		if err != nil || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
			continue
		}
		dir := filepath.Join("/proc", proc.Name(), "fd")
		fds, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, fd := range fds {
			if name, err := os.Readlink(filepath.Join(dir, fd.Name())); err == nil && filepath.IsAbs(name) {
				busy[name] = true
			}
		}
	}
	return func(path string) bool { return busy[path] }, nil
}

func moveExclusive(from, to string) error {
	open := func(path string) (int, error) {
		// Pin each ancestor, including on kernels without openat2.
		const flags = unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_PATH
		fd, err := unix.Open("/", flags, 0)
		if err != nil {
			return -1, err
		}
		for _, part := range strings.Split(strings.TrimPrefix(filepath.Dir(path), "/"), "/") {
			child, err := unix.Openat(fd, part, flags, 0)
			unix.Close(fd)
			if err != nil {
				return -1, err
			}
			fd = child
		}
		return fd, nil
	}
	a, err := open(from)
	if err != nil {
		return err
	}
	defer unix.Close(a)
	b, err := open(to)
	if err != nil {
		return err
	}
	defer unix.Close(b)
	return unix.Renameat2(a, filepath.Base(from), b, filepath.Base(to), unix.RENAME_NOREPLACE)
}
