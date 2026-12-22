//go:build linux || windows

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/zkevindev/DiskKite/internal/apps"
	"github.com/zkevindev/DiskKite/internal/scan"
)

func userDataDir(home string) string {
	if runtime.GOOS == "windows" {
		return ""
	}
	if path := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(home, ".local", "share")
}

func (d *Disk) catalog() []apps.Group {
	config, _ := os.UserConfigDir()
	cache, _ := os.UserCacheDir()
	return apps.Catalog(apps.Layout{OS: runtime.GOOS, Home: d.home, Config: config, Cache: cache, Data: userDataDir(d.home)})
}

func (d *Disk) Applications() []Location {
	locations := []Location{}
	for _, group := range d.catalog() {
		locations = append(locations, Location{Name: group.Name, Path: group.Parts[0].Path})
	}
	return locations
}

func (d *Disk) AnalyzeApp(ctx context.Context, path string) (Breakdown, error) {
	return d.appFootprint(ctx, path)
}

func (d *Disk) appFootprint(ctx context.Context, path string) (Breakdown, error) {
	if err := ctx.Err(); err != nil {
		return Breakdown{}, err
	}
	// Resolve the selection again. A path supplied by the UI cannot nominate
	// an arbitrary directory or introduce additional roots.
	for _, group := range d.catalog() {
		if group.Parts[0].Path == path {
			return d.measureGroup(ctx, group)
		}
	}
	return Breakdown{}, errors.New("应用目录已变化，请重新选择")
}

func (d *Disk) measureGroup(ctx context.Context, group apps.Group) (Breakdown, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	usage := &AppUsage{}
	result := Breakdown{App: usage, ReadOnly: true}
	var session scan.Session
	for _, part := range group.Parts {
		sub, err := inspectReadOnly(ctx, part.Path, d.home, &session, true)
		if ctx.Err() != nil {
			return Breakdown{}, ctx.Err()
		}
		if err != nil {
			result.Warnings++
			continue
		}
		item := sub.Items[0]
		item.Name = part.Label + " · " + item.Name
		item.Category = part.Category
		if item.Advice.State == "unknown" {
			item.Advice = Advice{State: "keep", Reason: "应用目录可能包含配置、账号或个人文件。点击名称可查看子目录，不能据此判断可以删除。"}
		}
		result.Items = append(result.Items, item)
		result.Bytes += item.Bytes
		result.Warnings += sub.Warnings
		switch part.Category {
		case "binary":
			usage.Binary += item.Bytes
		case "cache":
			usage.Cache += item.Bytes
		default:
			usage.Data += item.Bytes
		}
	}
	if len(result.Items) == 0 {
		return Breakdown{}, errors.New("无法读取该应用的关联目录")
	}
	sort.SliceStable(result.Items, func(i, j int) bool { return result.Items[i].Bytes > result.Items[j].Bytes })
	return result, nil
}
