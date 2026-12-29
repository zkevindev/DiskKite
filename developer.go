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
	base, npm, pip, pnpm, uv := ".cache", ".npm/_cacache", "pip", ".local/share/pnpm/store", ".cache/uv"
	switch platform {
	case "darwin":
		base = "Library/Caches"
		pnpm = "Library/pnpm/store"
	case "windows":
		base = "AppData/Local"
		npm = "AppData/Local/npm-cache/_cacache"
		pip = "pip/Cache"
		pnpm = "AppData/Local/pnpm/store"
		uv = "AppData/Local/uv/cache"
	}
	var items []Item
	add := func(kind, name, root, impact string) {
		items = append(items, Item{Kind: kind, Name: name, Path: filepath.Join(home, root), Impact: impact})
	}
	add("go", "Go 构建缓存", filepath.Join(base, "go-build"), "下次编译需要重新构建。")
	add("npm", "npm 包缓存", npm, "再次安装依赖可能需要联网下载。")
	add("pnpm", "pnpm 包存储", pnpm, "再次安装依赖可能需要重新下载包内容。")
	add("bun", "Bun 包缓存", ".bun/install/cache", "再次安装依赖可能需要重新下载。")
	add("pip", "Python · pip 缓存", filepath.Join(base, pip), "可能需要重新下载或构建 Python 包。")
	add("uv", "Python · uv 缓存", uv, "再次安装依赖可能需要重新下载或构建 Python 包。")
	add("cargo", "Rust · Cargo 缓存", ".cargo/registry/cache", "下次拉取依赖可能需要重新下载 crate 包，保留源码和配置。")
	add("gradle", "Gradle 构建缓存", ".gradle/caches/build-cache-1", "下次构建可能重新执行任务，保留依赖和配置。")
	if platform == "darwin" {
		add("xcode", "Xcode 模块缓存", "Library/Developer/Xcode/DerivedData/ModuleCache.noindex", "下次构建会重新编译模块，保留归档和模拟器。")
		add("cocoapods", "CocoaPods 缓存", "Library/Caches/CocoaPods/Pods", "再次执行 pod install 可能需要重新下载依赖。")
		add("brew", "Homebrew 下载包", "Library/Caches/Homebrew/downloads", "再次安装可能需要重新下载，保留已安装的软件。")
	}
	return items
}

type DeveloperGroup struct {
	Level       string                  `json:"level"`
	Status      string                  `json:"status,omitempty"`
	GitSkipped  int                     `json:"gitSkipped,omitempty"`
	BusyCount   int                     `json:"busyCount,omitempty"`
	RecentBytes int64                   `json:"recentBytes"`
	Kind        string                  `json:"kind"`
	Name        string                  `json:"name"`
	Impact      string                  `json:"impact"`
	Recognized  RecoveryTotals          `json:"recognized"`
	Eligible    map[int]*RecoveryTotals `json:"eligible"`
	ModifiedAt  int64                   `json:"modifiedAt"`
	Warnings    int                     `json:"warnings"`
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
	state := newInspection(d.inspectionContext(ctx))
	busy, busyErr := state.opened()
	// On Linux /proc may hide another process's fd table. Probe only
	// recognized regular files with the same lease check used before moving.
	partial := runtime.GOOS == "linux" && (busyErr != nil || busy == nil)
	if partial {
		busy, busyErr = busyFiles(ctx)
	}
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
		group.Level = developerGrade(item.Kind)
		group.Status = reviewStatus
		if group.Level == recommended {
			group.Status = readyStatus
		}
		if state.apps == nil || state.apps() == nil || busyErr != nil || busy == nil {
			group.Level, group.Status = keep, unknownStatus
		} else if state.apps().active(item.Kind) {
			group.Level, group.Status = keep, quitStatus
		}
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
				if size <= 0 {
					return
				}
				// Go stores linked binaries inside hash-d directories. Show their
				// occupancy, but never issue a recovery ticket for executables.
				executable := mode.Perm()&0111 != 0
				if executable {
					if item.Kind != "go" || !rules.CacheEntry("go", rel, false, uint16(mode.Perm())) {
						return
					}
				} else if !cacheLayout(item.Kind, rel) {
					return
				}
				group.Recognized.add(size)
				group.ModifiedAt = max(group.ModifiedAt, modified)
				if modified > 0 && modified <= now.UnixMilli() && !rules.Expired(modified, now, 7) {
					group.RecentBytes += size
				}
				if executable || !rules.Expired(modified, now, days) {
					return
				}
				path := filepath.Join(item.Path, filepath.FromSlash(rel))
				if busyErr == nil && busy != nil && busy(path) {
					group.BusyCount++
					return
				}
				if group.Level == keep {
					return
				}
				if state.protected != nil && state.protected(path) {
					return
				}
				ticket, err := d.candidate(item, path, now, days, parents)
				if err == gitCacheProtected {
					group.GitSkipped++
					return
				}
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
		if group.Level != keep && group.Eligible[7].Count == 0 && accept == nil {
			group.Level, group.Status = keep, ""
		} else if group.Level == recommended && (group.Warnings > 0 || partial) {
			group.Level, group.Status = review, reviewStatus
		}
		result.Warnings += group.Warnings
		result.Groups = append(result.Groups, group)
	}
	if !matched {
		return DeveloperReport{}, staleFiles
	}
	return result, ctx.Err()
}
