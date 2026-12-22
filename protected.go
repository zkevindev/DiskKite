package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

const protectedName = "protected.json"

var protectedMu sync.Mutex

func normalizeProtected(paths []string) ([]string, error) {
	if len(paths) > 100 {
		return nil, errors.New("最多添加 100 条永久保护路径")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if !filepath.IsAbs(p) {
			return nil, errors.New("保护路径必须为绝对路径")
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	slices.Sort(out)
	return out, nil
}

func (d *Disk) ProtectedPaths() ([]string, error) {
	protectedMu.Lock()
	defer protectedMu.Unlock()
	root, err := localDir(d.home, false)
	if err != nil || root == nil {
		return []string{}, err
	}
	defer root.Close()
	list, err := readList[string](root, protectedName)
	if err != nil {
		return nil, err
	}
	return normalizeProtected(list)
}

func (d *Disk) saveProtectedPaths(paths []string) ([]string, error) {
	clean, err := normalizeProtected(paths)
	if err != nil {
		return nil, err
	}
	root, err := localDir(d.home, true)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if _, err := readList[string](root, protectedName); err != nil {
		return nil, err
	}
	if err := writeList(root, protectedName, clean); err != nil {
		return nil, err
	}
	return clean, nil
}

func (d *Disk) AddProtectedPath(path string) ([]string, error) {
	p := filepath.Clean(strings.TrimSpace(path))
	if !filepath.IsAbs(p) || scan.CheckPath(p) != nil {
		return nil, errors.New("请选择有效的本地目录")
	}
	protectedMu.Lock()
	defer protectedMu.Unlock()
	root, err := localDir(d.home, false)
	var existing []string
	if err == nil && root != nil {
		existing, err = readList[string](root, protectedName)
		_ = root.Close()
	}
	if err != nil {
		return nil, err
	}
	return d.saveProtectedPaths(append(existing, p))
}

func (d *Disk) ChooseProtectedPath() ([]string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: mygo.FocusedWindow(), Title: "选择需要永久保护的目录", Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return d.ProtectedPaths()
	}
	return d.AddProtectedPath(paths[0])
}

func (d *Disk) RemoveProtectedPath(path string) ([]string, error) {
	target := filepath.Clean(strings.TrimSpace(path))
	protectedMu.Lock()
	defer protectedMu.Unlock()
	root, err := localDir(d.home, false)
	if err != nil || root == nil {
		return []string{}, err
	}
	existing, err := readList[string](root, protectedName)
	_ = root.Close()
	if err != nil {
		return nil, err
	}
	var next []string
	for _, p := range existing {
		if filepath.Clean(p) != target {
			next = append(next, p)
		}
	}
	return d.saveProtectedPaths(next)
}

func (d *Disk) protectedChecker() func(string) bool {
	list, err := d.ProtectedPaths()
	if err != nil || len(list) == 0 {
		return nil
	}
	return func(path string) bool {
		clean := filepath.Clean(path)
		for _, rule := range list {
			if clean == rule || contains(rule, clean) {
				return true
			}
		}
		return false
	}
}
