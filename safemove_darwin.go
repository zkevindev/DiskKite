package main

import (
	"context"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func busyFiles(ctx context.Context) (func(string) bool, error) {
	opened, err := openSet(ctx)
	return func(path string) bool { return opened[strings.ToLower(path)] }, err
}

func moveExclusive(from, to string) error {
	a, err := openDirFD(filepath.Dir(from))
	if err != nil {
		return err
	}
	defer unix.Close(a)
	b, err := openDirFD(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer unix.Close(b)
	return unix.RenameatxNp(a, filepath.Base(from), b, filepath.Base(to), unix.RENAME_EXCL)
}
