// Package scan measures a single volume. Only Duplicates reads regular file contents.
package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Entry struct {
	Name       string
	Bytes      int64
	ModifiedAt int64
	Folder     bool
}

type Result struct {
	LatestModifiedAt int64
	Items            []Entry
	Bytes            int64
	Warnings         int
	ModifiedAt       int64
}

type identity struct{ device, inode uint64 }

type metadata struct {
	identity
	allocated  int64
	modifiedAt int64
	linked     bool
}

// Visit is called once per counted regular file. Relative paths use '/' on all systems.
type Visit func(relative string, bytes, modifiedAt int64, mode fs.FileMode)

// CheckPath rejects links including directory junctions in any component.
// The caller must explicitly resolve trusted OS aliases before entering the scanner.
func CheckPath(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return errors.New("请选择有效的绝对路径")
	}
	for {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if link(info) {
			return errors.New("已跳过链接或重解析点")
		}
		parent := filepath.Dir(path)
		if parent == path {
			return nil
		}
		path = parent
	}
}

// Tree attributes a hard-linked file to its first name in lexical walk order.
// Root directory blocks count towards the total but have no row of their own.
func Tree(ctx context.Context, path string, visit Visit) (Result, error) {
	return new(Session).Tree(ctx, path, visit)
}

// Session counts a physical file only once across the locations of one app.
// Use it sequentially and discard it after the report.
type Session struct {
	Exclude Exclusions
	seen    map[identity]struct{}
	onFile  func(string, fs.FileInfo, metadata)
}

func (s *Session) Tree(ctx context.Context, path string, visit Visit) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := CheckPath(path); err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	root, err := os.OpenRoot(path)
	if err != nil {
		return Result{}, err
	}
	defer root.Close()

	result := Result{Items: []Entry{}}
	var device uint64
	if s.seen == nil {
		s.seen = make(map[identity]struct{})
	}
	err = fs.WalkDir(root.FS(), ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if rel == "." {
				return walkErr
			}
			result.Warnings++
			return nil
		}
		skip := func() error {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if rel != "." && s.Exclude != nil && s.Exclude.skips(rel, entry.Name()) {
			return skip()
		}
		info, err := entry.Info()
		if err != nil {
			if rel == "." {
				return err
			}
			result.Warnings++
			return skip()
		}
		if link(info) || (!info.IsDir() && !info.Mode().IsRegular()) {
			return skip()
		}
		stat, err := measure(path, rel, info)
		if err != nil {
			if rel == "." {
				return err
			}
			result.Warnings++
			return skip()
		}
		if rel == "." {
			device = stat.device
			result.ModifiedAt = stat.modifiedAt
		}
		if stat.device != device {
			return skip()
		}
		if info.IsDir() || stat.linked {
			if _, exists := s.seen[stat.identity]; exists {
				return skip()
			}
			s.seen[stat.identity] = struct{}{}
		}
		result.LatestModifiedAt = max(result.LatestModifiedAt, stat.modifiedAt)
		result.Bytes += stat.allocated
		if rel == "." {
			return nil
		}
		modified := stat.modifiedAt
		// WalkDir visits each top-level entry immediately before its subtree.
		if !strings.Contains(rel, "/") {
			result.Items = append(result.Items, Entry{Name: rel, ModifiedAt: modified, Folder: info.IsDir()})
		}
		result.Items[len(result.Items)-1].Bytes += stat.allocated
		if s.onFile != nil && !info.IsDir() {
			s.onFile(rel, info, stat)
		}
		if visit != nil && !info.IsDir() {
			visit(rel, stat.allocated, modified, info.Mode())
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	sort.SliceStable(result.Items, func(i, j int) bool { return result.Items[i].Bytes > result.Items[j].Bytes })
	return result, nil
}
