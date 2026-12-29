package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
)

func scanBusy(ctx context.Context) (func(string) bool, error) {
	probe, err := busyFiles(ctx)
	if err != nil {
		return nil, err
	}
	return func(root string) bool {
		// Never assume a directory is free after an incomplete probe.
		count := 0
		return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			count++
			if count > 5000 || d.Type()&os.ModeSymlink != 0 || !d.IsDir() && probe(p) {
				return fs.ErrPermission
			}
			return nil
		}) != nil
	}, nil
}
