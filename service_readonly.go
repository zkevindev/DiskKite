//go:build linux || windows

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/zkevindev/DiskKite/internal/rules"
	"github.com/zkevindev/DiskKite/internal/scan"
)

// Directory and app analysis remain read-only. Cache recovery has separate tickets.
type Disk struct {
	ports           portState
	worktrees       worktreeState
	aiModels        aiModelState
	xcode           xcodeState
	containers      containerState
	hidden          hiddenState
	residuals       residualState
	ideCaches       ideCacheState
	toolchains      toolchainState
	appCaches       appCacheState
	installers      installerState
	archives        archiveState
	sysHealth       sysHealthState
	volumes         volumeState
	presetReview    presetReviewState
	growthPaths     map[string]bool
	growthChoice    folderChoice
	projects        projectState
	duplicateChoice folderChoice
	files           fileState
	largeChoice     folderChoice
	home            string
	roots           []Location
	choice          folderChoice
	moving          atomic.Bool
	dedupConfirm    func(context.Context, []cacheTicket) (bool, error)
}

func newDisk() (*Disk, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(home) {
		return nil, errors.New("个人目录路径无效")
	}
	d := &Disk{home: home}
	seen := make(map[string]bool)
	add := func(name, path string) {
		if !filepath.IsAbs(path) || seen[path] {
			return
		}
		if st, err := os.Lstat(path); err != nil || !st.IsDir() {
			return
		}
		seen[path] = true
		d.roots = append(d.roots, Location{name, path})
	}
	cache, _ := os.UserCacheDir()
	config, _ := os.UserConfigDir()
	add("用户缓存", cache)
	add("临时目录", os.TempDir())
	add("下载目录", filepath.Join(home, "Downloads"))
	add("应用配置", config)
	add("应用数据", userDataDir(home))
	add("个人目录", home)
	if len(d.roots) == 0 {
		return nil, errors.New("未找到可访问的用户目录")
	}
	return d, nil
}

func (d *Disk) Locations() []Location   { return d.roots }
func (d *Disk) Volume() (Volume, error) { return volumeAt(d.home) }
func (d *Disk) resetReview()            {}
func (d *Disk) cachePath(path string) bool {
	for _, item := range developerCaches(d.home) {
		if path == item.Path {
			return true
		}
	}
	return false
}

func (d *Disk) Analyze(ctx context.Context, index int, relative string) (Breakdown, error) {
	if index < 0 || index >= len(d.roots) {
		return Breakdown{}, errors.New("无效目录")
	}
	path, err := resolve(d.roots[index].Path, relative)
	if err != nil {
		return Breakdown{}, err
	}
	return readOnly(ctx, path, d.home)
}

func (d *Disk) Scan(ctx context.Context) (Report, error) {
	volume, err := d.Volume()
	if err != nil {
		return Report{}, err
	}
	report := Report{ReadOnly: true, Volume: volume, Items: []Item{}}
	for _, item := range developerCaches(d.home) {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		tree, err := scan.Tree(ctx, item.Path, func(rel string, size, modified int64, mode fs.FileMode) {
			if !rules.CacheEntry(item.Kind, rel, false, uint16(mode.Perm())) {
				return
			}
			item.Count++
			item.Bytes += size
			item.ModifiedAt = max(item.ModifiedAt, modified)
		})
		if ctx.Err() != nil {
			return Report{}, ctx.Err()
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			report.Skipped++
			continue
		}
		report.Skipped += tree.Warnings
		item.Blocked = "只读统计，未检查文件占用"
		report.Items = append(report.Items, item)
	}
	report.ScannedAt = time.Now().UnixMilli()
	return report, nil
}

func (d *Disk) appendLinkedResidues(context.Context, *FileReport) error { return nil }

func (d *Disk) appVersions(context.Context, bool) (AppVersionReport, error) {
	return AppVersionReport{}, errors.New("应用版本分析仅支持 macOS")
}
