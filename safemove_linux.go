package main

import (
	"context"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Probe this file rather than requiring access to the descriptor tables
// of unrelated processes. A write lease is denied while others have it open.
// Unsupported filesystems fail closed. Closing the descriptor releases it.
func busyFiles(ctx context.Context) (func(string) bool, error) {
	return func(path string) bool {
		fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
		if err != nil {
			return true
		}
		defer unix.Close(fd)
		_, err = unix.FcntlInt(uintptr(fd), unix.F_SETLEASE, unix.F_WRLCK)
		return err != nil
	}, ctx.Err()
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
