package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/zkevindev/DiskKite/internal/scan"
)

// Each mode has one explicit baseline. Comparing never advances it.
const growthLimit = 2 << 20

var growthMu sync.Mutex
var noBaseline = errors.New("请先在「空间趋势」中记录基准")
var changedBaseline = errors.New("基准已变化，请重新打开空间趋势")

type GrowthEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}
type GrowthBaseline struct {
	Kind     string        `json:"kind"`
	Root     string        `json:"root"`
	Identity string        `json:"identity"`
	At       int64         `json:"at"`
	Entries  []GrowthEntry `json:"entries"`
}

type GrowthRow struct {
	GrowthEntry
	Before int64  `json:"before"`
	Delta  int64  `json:"delta"`
	State  string `json:"state"`
}
type GrowthReport struct {
	Kind       string      `json:"kind"`
	Root       string      `json:"root"`
	At         int64       `json:"at"`
	ComparedAt int64       `json:"comparedAt"`
	Before     int64       `json:"before"`
	Bytes      int64       `json:"bytes"`
	ReadOnly   bool        `json:"readOnly"`
	Items      []GrowthRow `json:"items"`
}

func growthFile(kind string) (string, error) {
	switch kind {
	case "folders", "projects", "apps":
		return "growth-" + kind + ".json", nil
	}
	return "", errors.New("请选择 folders、projects 或 apps")
}

func (b GrowthBaseline) valid() bool {
	if b.At <= 0 || b.Entries == nil || len(b.Entries) > 10000 {
		return false
	}
	if b.Kind == "apps" {
		if b.Root != "" || b.Identity != "" || len(b.Entries) == 0 || len(b.Entries) > 12 {
			return false
		}
	} else if !filepath.IsAbs(b.Root) || filepath.Clean(b.Root) != b.Root || b.Identity == "" {
		return false
	}
	seen := map[string]bool{}
	var total int64
	for _, e := range b.Entries {
		if e.Bytes < 0 || e.Bytes > (1<<53-1)-total || e.Name == "" || !utf8.ValidString(e.Name) || !utf8.ValidString(e.Path) || !filepath.IsAbs(e.Path) || filepath.Clean(e.Path) != e.Path || seen[e.Path] {
			return false
		}
		if b.Kind != "apps" && !contains(b.Root, e.Path) {
			return false
		}
		seen[e.Path] = true
		total += e.Bytes
	}
	return true
}

func (d *Disk) GrowthBase(kind string) (GrowthBaseline, error) {
	growthMu.Lock()
	defer growthMu.Unlock()
	return loadGrowth(d.home, kind)
}

func loadGrowth(home, kind string) (GrowthBaseline, error) {
	b := GrowthBaseline{Kind: kind, Entries: []GrowthEntry{}}
	name, err := growthFile(kind)
	if err != nil {
		return b, err
	}
	dir, err := localDir(home, false)
	if err != nil || dir == nil {
		return b, err
	}
	defer dir.Close()
	list, err := readLimitedList[GrowthBaseline](dir, name, growthLimit)
	if err != nil || len(list) == 0 {
		return b, err
	}
	if len(list) != 1 || list[0].Kind != kind || !list[0].valid() {
		return b, errors.New("基准记录异常，已保留原文件，请检查 ~/.diskkite/" + name)
	}
	return list[0], nil
}

func (d *Disk) ChooseGrowthFolder() (Location, error) {
	return d.growthChoice.pickDirectory("选择要追踪的目录")
}

// expected is the timestamp displayed at confirmation. Do not replace a
// newer baseline if a previous scan takes longer than the user expects.
func (d *Disk) storeGrowth(b GrowthBaseline, expected int64) error {
	growthMu.Lock()
	defer growthMu.Unlock()
	old, err := loadGrowth(d.home, b.Kind)
	if err != nil {
		return err
	}
	if old.At != expected {
		return changedBaseline
	}
	name, _ := growthFile(b.Kind)
	dir, err := localDir(d.home, b.At != 0)
	if err != nil || dir == nil {
		return err
	}
	defer dir.Close()
	if b.At == 0 {
		err := dir.Remove(name)
		if err == nil {
			d.growthPaths = nil
		}
		return err
	}
	if !b.valid() {
		return errors.New("记录无效或超出 10000 项，请缩小扫描范围")
	}
	err = writeLimitedList(dir, name, []GrowthBaseline{b}, growthLimit)
	if err == nil {
		d.growthPaths = nil
	}
	return err
}

func (d *Disk) ClearGrowth(kind string, expected int64) error {
	if expected <= 0 {
		return noBaseline
	}
	return d.storeGrowth(GrowthBaseline{Kind: kind}, expected)
}

func growthIdentity(root string) (string, error) {
	if err := scan.CheckPath(root); err != nil {
		return "", err
	}
	stamp, err := scan.Identify(root, true)
	if err != nil || stamp.Inode == 0 {
		return "", errors.New("无法核实目录，请选择有权限的个人目录")
	}
	return fmt.Sprintf("%d/%d", stamp.Volume, stamp.Inode), nil
}

func (d *Disk) RecordGrowth(ctx context.Context, kind string, apps []string, expected int64) (GrowthBaseline, error) {
	b := GrowthBaseline{Kind: kind, Entries: []GrowthEntry{}}
	if _, err := growthFile(kind); err != nil {
		return b, err
	}
	if kind == "apps" {
		if len(apps) < 1 || len(apps) > 12 {
			return b, errors.New("请勾选 1 至 12 个应用")
		}
		catalog := map[string]string{}
		for _, app := range d.Applications() {
			catalog[app.Path] = app.Name
		}
		for _, p := range apps {
			name, ok := catalog[p]
			if !ok {
				return b, errors.New("请重新选择应用")
			}
			delete(catalog, p)
			b.Entries = append(b.Entries, GrowthEntry{Name: name, Path: p})
		}
	} else {
		b.Root = d.growthChoice.current()
		if b.Root == "" {
			return b, errors.New("请先选择目录")
		}
	}
	current, err := d.measureGrowth(ctx, b)
	if err != nil {
		return b, err
	}
	if err := ctx.Err(); err != nil {
		return b, err
	}
	if current.At == expected {
		current.At++
	}
	return current, d.storeGrowth(current, expected)
}

func (d *Disk) measureGrowth(ctx context.Context, base GrowthBaseline) (GrowthBaseline, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	b := GrowthBaseline{Kind: base.Kind, Root: base.Root, Entries: []GrowthEntry{}}
	if err := ctx.Err(); err != nil {
		return b, err
	}
	if base.Kind == "apps" {
		for _, app := range base.Entries {
			result, err := d.appFootprint(ctx, app.Path)
			if ctx.Err() != nil {
				return b, ctx.Err()
			}
			if err != nil || result.Warnings != 0 {
				return b, fmt.Errorf("无法完整统计「%s」，请检查应用和目录权限。原基准已保留", app.Name)
			}
			app.Bytes = result.Bytes
			b.Entries = append(b.Entries, app)
		}
	} else {
		id, err := growthIdentity(b.Root)
		if err != nil {
			return b, err
		}
		if base.Identity != "" && base.Identity != id {
			return b, errors.New("目录已被替换或卷已更换，请核实后重新记录基准")
		}
		b.Identity = id
		var warnings int
		if b.Kind == "folders" {
			session := scan.Session{Exclude: scan.Exclusions{}}
			r, err := session.Tree(ctx, b.Root, nil)
			if err != nil {
				return b, err
			}
			warnings = r.Warnings
			direct := r.Bytes
			for _, item := range r.Items {
				if item.Folder {
					b.Entries = append(b.Entries, GrowthEntry{item.Name, filepath.Join(b.Root, item.Name), item.Bytes})
					direct -= item.Bytes
				}
			}
			b.Entries = append(b.Entries, GrowthEntry{"直属文件与目录本身", b.Root, direct})
		} else {
			r, err := scan.Projects(ctx, b.Root, 30)
			if err != nil {
				return b, err
			}
			warnings = r.Warnings
			for _, item := range r.Items {
				rel, err := filepath.Rel(b.Root, item.Path)
				if err != nil {
					return b, err
				}
				b.Entries = append(b.Entries, GrowthEntry{rel, item.Path, item.Bytes})
			}
		}
		if warnings != 0 {
			return b, fmt.Errorf("有 %d 项无法完整读取，请检查权限或缩小范围。原基准已保留", warnings)
		}
		if after, err := growthIdentity(b.Root); err != nil || after != id {
			return b, errors.New("扫描期间目录发生变化，请重试")
		}
	}
	b.At = time.Now().UnixMilli()
	return b, ctx.Err()
}

func (d *Disk) CompareGrowth(ctx context.Context, kind string) (GrowthReport, error) {
	base, err := d.GrowthBase(kind)
	if err != nil {
		return GrowthReport{}, err
	}
	if base.At == 0 {
		return GrowthReport{}, noBaseline
	}
	current, err := d.measureGrowth(ctx, base)
	if err != nil {
		return GrowthReport{}, err
	}
	if !current.valid() {
		return GrowthReport{}, errors.New("当前记录无效或超出 10000 项，请缩小范围")
	}
	// Only currently observed paths can be revealed, never a missing path
	// supplied by a saved snapshot.
	growthMu.Lock()
	defer growthMu.Unlock()
	latest, err := loadGrowth(d.home, kind)
	if err != nil {
		return GrowthReport{}, err
	}
	if latest.At != base.At {
		return GrowthReport{}, changedBaseline
	}
	d.growthPaths = make(map[string]bool, len(current.Entries))
	for _, e := range current.Entries {
		d.growthPaths[e.Path] = true
	}
	return diffGrowth(base, current), nil
}

func diffGrowth(base, current GrowthBaseline) GrowthReport {
	r := GrowthReport{Kind: base.Kind, Root: base.Root, At: base.At, ComparedAt: current.At, ReadOnly: true, Items: []GrowthRow{}}
	old := map[string]GrowthEntry{}
	for _, item := range base.Entries {
		old[item.Path] = item
		r.Before += item.Bytes
	}
	for _, item := range current.Entries {
		prev, exists := old[item.Path]
		delete(old, item.Path)
		row := GrowthRow{GrowthEntry: item, Before: prev.Bytes, Delta: item.Bytes - prev.Bytes, State: "same"}
		switch {
		case !exists:
			row.State = "new"
		case row.Delta > 0:
			row.State = "up"
		case row.Delta < 0:
			row.State = "down"
		}
		r.Bytes += item.Bytes
		r.Items = append(r.Items, row)
	}
	for _, item := range old {
		size := item.Bytes
		item.Bytes = 0
		r.Items = append(r.Items, GrowthRow{item, size, -size, "missing"})
	}
	sort.Slice(r.Items, func(i, j int) bool {
		a, b := r.Items[i], r.Items[j]
		if a.Delta != b.Delta {
			return a.Delta > b.Delta
		}
		return a.Path < b.Path
	})
	return r
}
