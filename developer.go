package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/zkevindev/DiskKite/internal/rules"
	"github.com/zkevindev/DiskKite/internal/scan"
)

// Environment overrides and paths chosen for analysis must never extend
// write access. Recovery uses the very same fixed roots.
func (d *Disk) safeCaches() []Item {
	return cacheRoots(d.home, runtime.GOOS)
}

func cacheRoots(home, platform string) []Item {
	base, npm, pip := ".cache", ".npm/_cacache", "pip"
	switch platform {
	case "darwin":
		base = "Library/Caches"
	case "windows":
		base = "AppData/Local"
		npm = "AppData/Local/npm-cache/_cacache"
		pip = "pip/Cache"
	}
	var items []Item
	add := func(kind, name, root, impact string) {
		items = append(items, Item{Kind: kind, Name: name, Path: filepath.Join(home, root), Impact: impact})
	}
	add("go", "Go 构建缓存", filepath.Join(base, "go-build"), "下次编译需要重新构建。")
	add("npm", "npm 包缓存", npm, "再次安装依赖可能需要联网下载。")
	add("pip", "Python · pip 缓存", filepath.Join(base, pip), "可能需要重新下载或构建 Python 包。")
	add("gradle", "Gradle 构建缓存", ".gradle/caches/build-cache-1", "下次构建可能重新执行任务，保留依赖和配置。")
	if platform == "darwin" {
		add("xcode", "Xcode 模块缓存", "Library/Developer/Xcode/DerivedData/ModuleCache.noindex", "下次构建会重新编译模块，保留归档和模拟器。")
		add("brew", "Homebrew 下载包", "Library/Caches/Homebrew/downloads", "再次安装可能需要重新下载，保留已安装的软件。")
	}
	return items
}

type DeveloperGroup struct {
	Kind       string                  `json:"kind"`
	Name       string                  `json:"name"`
	Impact     string                  `json:"impact"`
	Recognized RecoveryTotals          `json:"recognized"`
	Eligible   map[int]*RecoveryTotals `json:"eligible"`
	ModifiedAt int64                   `json:"modifiedAt"`
	Warnings   int                     `json:"warnings"`
}

type DeveloperReport struct {
	ReadOnly bool             `json:"readOnly"`
	Groups   []DeveloperGroup `json:"groups"`
	Warnings int              `json:"warnings"`
}

var cacheAges = [...]int{7, 30, 90}

// The overview and CLI do not issue tickets or return file names.
func (d *Disk) DeveloperCaches(ctx context.Context) (DeveloperReport, error) {
	return d.scanDeveloper(ctx, "", 7, nil)
}

func (d *Disk) ReviewDeveloper(ctx context.Context, kind string, days int) (FileReport, error) {
	return d.reviewFiles(ctx, false, kind, days)
}

func (d *Disk) scanDeveloper(ctx context.Context, kind string, days int, accept func(cacheTicket)) (DeveloperReport, error) {
	if !slices.Contains(cacheAges[:], days) {
		return DeveloperReport{}, staleFiles
	}
	result := DeveloperReport{ReadOnly: true, Groups: []DeveloperGroup{}}
	now := time.Now()
	matched := false
	for _, item := range d.safeCaches() {
		if err := ctx.Err(); err != nil {
			return DeveloperReport{}, err
		}
		if kind != "" && item.Kind != kind {
			continue
		}
		matched = true
		if _, err := os.Lstat(item.Path); os.IsNotExist(err) {
			continue
		}
		group := DeveloperGroup{Kind: item.Kind, Name: item.Name, Impact: item.Impact, Eligible: map[int]*RecoveryTotals{}}
		for _, age := range cacheAges {
			group.Eligible[age] = &RecoveryTotals{}
		}
		if _, err := d.checkedDir(item.Path); err != nil || (item.Kind == "go" && !goCacheMarker(item.Path)) {
			group.Warnings++
		} else {
			// Cache parent identities only during discovery. Every move rechecks
			// the file and its parents after the native confirmation.
			parents := map[string]scan.Stamp{}
			tree, err := scan.Tree(ctx, item.Path, func(rel string, size, modified int64, mode fs.FileMode) {
				if size <= 0 || mode.Perm()&0111 != 0 || !cacheLayout(item.Kind, rel) {
					return
				}
				group.Recognized.add(size)
				group.ModifiedAt = max(group.ModifiedAt, modified)
				if !rules.Expired(modified, now, days) {
					return
				}
				path := filepath.Join(item.Path, filepath.FromSlash(rel))
				ticket, err := d.candidate(item, path, now, days, parents)
				if err != nil {
					group.Warnings++
					return
				}
				if accept != nil {
					accept(ticket)
					return
				}
				for _, age := range cacheAges {
					if rules.Expired(ticket.row.ModifiedAt, now, age) {
						group.Eligible[age].add(ticket.row.Bytes)
					}
				}
			})
			if err != nil {
				return DeveloperReport{}, err
			}
			group.Warnings += tree.Warnings
		}
		result.Warnings += group.Warnings
		result.Groups = append(result.Groups, group)
	}
	if !matched {
		return DeveloperReport{}, staleFiles
	}
	return result, ctx.Err()
}
