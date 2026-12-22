package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/zkevindev/DiskKite/internal/scan"
)

func (d *Disk) ChooseDuplicateFolder() (Location, error) { return d.duplicateChoice.pick() }

func (d *Disk) DuplicateFiles(ctx context.Context, minimum int) (scan.DuplicateReport, error) {
	path := d.duplicateChoice.current()
	if path == "" {
		return scan.DuplicateReport{}, errors.New("请先选择查重目录")
	}
	return scan.Duplicates(ctx, path, minimum)
}

type residueSource struct {
	root, kind string
	missing    func(string) (bool, error)
}

func (d *Disk) Residuals(ctx context.Context) (FileReport, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	sources, warnings, err := d.residueSources(ctx)
	if err != nil {
		return FileReport{}, err
	}
	r, err := residuals(ctx, sources, time.Now().Add(-30*24*time.Hour).UnixMilli())
	r.Warnings += warnings
	return r, err
}

// Missing installation evidence is only a hint. Never issue cleanup tickets
// for these directories, even when every timestamp is old.
func residuals(ctx context.Context, sources []residueSource, cutoff int64) (FileReport, error) {
	r := FileReport{ReadOnly: true, Items: []FileRow{}}
	for _, src := range sources {
		if err := scan.CheckPath(src.root); err != nil {
			if !os.IsNotExist(err) {
				r.Warnings++
			}
			continue
		}
		entries, err := os.ReadDir(src.root)
		if err != nil {
			r.Warnings++
			continue
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return FileReport{}, err
			}
			if !entry.IsDir() {
				continue
			}
			missing, err := src.missing(entry.Name())
			if err != nil {
				r.Warnings++
				continue
			}
			if !missing {
				continue
			}
			path := filepath.Join(src.root, entry.Name())
			tree, err := scan.Tree(ctx, path, nil)
			if err != nil || tree.Warnings > 0 {
				r.Warnings++
				continue
			}
			if tree.LatestModifiedAt <= 0 || tree.LatestModifiedAt > cutoff || tree.Bytes <= 0 || len(tree.Items) == 0 {
				continue
			}
			r.Items = append(r.Items, FileRow{Path: path, Kind: src.kind, Bytes: tree.Bytes, ModifiedAt: tree.LatestModifiedAt})
			r.Bytes += tree.Bytes
		}
	}
	if err := ctx.Err(); err != nil {
		return FileReport{}, err
	}
	sort.SliceStable(r.Items, func(i, j int) bool { return r.Items[i].Bytes > r.Items[j].Bytes })
	r.Count = len(r.Items)
	return r, nil
}
