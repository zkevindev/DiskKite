package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

const referenceFile = "project-roots.json"

var referenceMu sync.Mutex

func (d *Disk) ReferenceRoots() ([]string, error) {
	referenceMu.Lock()
	defer referenceMu.Unlock()
	return readReferenceRoots(d.home)
}

func readReferenceRoots(home string) ([]string, error) {
	root, err := localDir(home, false)
	if err != nil || root == nil {
		return []string{}, err
	}
	defer root.Close()
	paths, err := readList[string](root, referenceFile)
	if err != nil {
		return nil, err
	}
	if len(paths) > 12 {
		return nil, errors.New("最多添加 12 个项目引用目录")
	}
	for _, p := range paths {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p || filepath.Dir(p) == p {
			return nil, errors.New("项目引用目录无效")
		}
	}
	return paths, nil
}

func (d *Disk) ChooseReferenceRoot() ([]string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: mygo.FocusedWindow(), Directory: true, Title: "选择需要检查引用的项目目录"})
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return d.ReferenceRoots()
	}
	return d.changeReferenceRoot(paths[0], true)
}

func (d *Disk) RemoveReferenceRoot(p string) ([]string, error) {
	return d.changeReferenceRoot(p, false)
}

func (d *Disk) changeReferenceRoot(p string, add bool) ([]string, error) {
	referenceMu.Lock()
	defer referenceMu.Unlock()
	paths, err := readReferenceRoots(d.home)
	if err != nil {
		return nil, err
	}
	if add {
		if slices.Contains(paths, p) {
			return paths, nil
		}
		if len(paths) >= 12 {
			return nil, errors.New("最多添加 12 个项目引用目录")
		}
		st, err := os.Lstat(p)
		if err != nil || !st.IsDir() || filepath.Dir(p) == p || scan.CheckPath(p) != nil {
			return nil, errors.New("请选择有效的项目目录")
		}
		paths = append(paths, p)
	} else {
		paths = slices.DeleteFunc(paths, func(v string) bool { return v == p })
	}
	root, err := localDir(d.home, true)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return paths, writeList(root, referenceFile, paths)
}
