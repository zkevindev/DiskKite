package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/zkevindev/DiskKite/internal/scan"
)

const timelineName = "timeline.json"

var timelineMu sync.Mutex

type TimelineSnapshot struct {
	ID        string           `json:"id"`
	At        int64            `json:"at"`
	Label     string           `json:"label"`
	Total     int64            `json:"total"`
	Available int64            `json:"available"`
	Folders   map[string]int64 `json:"folders"`
}

type TimelineDiffItem struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Delta  int64  `json:"delta"`
}

type TimelineDiffReport struct {
	ReadOnly  bool               `json:"readOnly"`
	From      TimelineSnapshot   `json:"from"`
	To        TimelineSnapshot   `json:"to"`
	NetDelta  int64              `json:"netDelta"`
	FreeDelta int64              `json:"freeDelta"`
	Items     []TimelineDiffItem `json:"items"`
	TopGrown  []TimelineDiffItem `json:"topGrown"`
}

func readTimelineFile(home string) ([]TimelineSnapshot, error) {
	timelineMu.Lock()
	defer timelineMu.Unlock()
	root, err := localDir(home, false)
	if err != nil || root == nil {
		return []TimelineSnapshot{}, err
	}
	defer root.Close()
	st, err := root.Lstat(timelineName)
	if os.IsNotExist(err) {
		return []TimelineSnapshot{}, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 || scan.CheckPath(filepath.Join(root.Name(), timelineName)) != nil {
		return nil, errors.New("时间轴快照文件异常")
	}
	raw, err := root.ReadFile(timelineName)
	if err != nil {
		return nil, err
	}
	var list []TimelineSnapshot
	if json.Unmarshal(raw, &list) != nil {
		return nil, errors.New("时间轴快照格式无效")
	}
	if list == nil {
		list = []TimelineSnapshot{}
	}
	return list, nil
}

func writeTimelineFile(home string, list []TimelineSnapshot) error {
	timelineMu.Lock()
	defer timelineMu.Unlock()
	if len(list) > 30 {
		list = list[len(list)-30:]
	}
	root, err := localDir(home, true)
	if err != nil {
		return err
	}
	defer root.Close()
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := ".tmp-" + rand.Text()
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cErr := f.Close(); err == nil {
		err = cErr
	}
	if err != nil {
		return err
	}
	return root.Rename(tmp, timelineName)
}

func (d *Disk) TimelineSnapshots() ([]TimelineSnapshot, error) {
	list, err := readTimelineFile(d.home)
	if err != nil {
		return nil, err
	}
	// Return newest first
	out := make([]TimelineSnapshot, len(list))
	for i := range list {
		out[len(list)-1-i] = list[i]
	}
	return out, nil
}

func (d *Disk) TakeTimelineSnapshot(ctx context.Context, label string) (TimelineSnapshot, error) {
	vol, err := d.Volume()
	if err != nil {
		return TimelineSnapshot{}, err
	}
	if label == "" {
		label = "手动快照"
	}
	folders := map[string]int64{}
	// Measure top-level subdirectories inside key user roots quickly (home + Library/Caches).
	scanRoots := []string{d.home}
	if cacheDir, err := os.UserCacheDir(); err == nil && filepath.IsAbs(cacheDir) {
		scanRoots = append(scanRoots, cacheDir)
	}
	for _, root := range scanRoots {
		if ctx.Err() != nil {
			return TimelineSnapshot{}, ctx.Err()
		}
		if scan.CheckPath(root) != nil {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return TimelineSnapshot{}, ctx.Err()
			}
			name := e.Name()
			if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || name == ".Trash" || name == "Library" && root == d.home {
				continue
			}
			full := filepath.Join(root, name)
			if scan.CheckPath(full) != nil {
				continue
			}
			res, err := scan.Tree(ctx, full, nil)
			if err == nil && res.Bytes > 0 {
				folders[full] = res.Bytes
			}
		}
	}
	snap := TimelineSnapshot{
		ID:        "snap-" + rand.Text()[:10],
		At:        time.Now().UnixMilli(),
		Label:     label,
		Total:     vol.Total,
		Available: vol.Available,
		Folders:   folders,
	}
	list, _ := readTimelineFile(d.home)
	list = append(list, snap)
	if err := writeTimelineFile(d.home, list); err != nil {
		return TimelineSnapshot{}, err
	}
	return snap, nil
}

func (d *Disk) CompareTimeline(fromID, toID string) (TimelineDiffReport, error) {
	list, err := readTimelineFile(d.home)
	if err != nil {
		return TimelineDiffReport{}, err
	}
	var fromSnap, toSnap *TimelineSnapshot
	for i := range list {
		if list[i].ID == fromID {
			fromSnap = &list[i]
		}
		if list[i].ID == toID {
			toSnap = &list[i]
		}
	}
	if fromSnap == nil || toSnap == nil {
		return TimelineDiffReport{}, errors.New("未找到所选的历史快照")
	}
	if fromSnap.At > toSnap.At {
		fromSnap, toSnap = toSnap, fromSnap
	}
	keys := map[string]bool{}
	for k := range fromSnap.Folders {
		keys[k] = true
	}
	for k := range toSnap.Folders {
		keys[k] = true
	}
	items := make([]TimelineDiffItem, 0, len(keys))
	var net int64
	for p := range keys {
		b := fromSnap.Folders[p]
		a := toSnap.Folders[p]
		delta := a - b
		if delta == 0 {
			continue
		}
		net += delta
		items = append(items, TimelineDiffItem{
			Path:   p,
			Name:   filepath.Base(p),
			Before: b,
			After:  a,
			Delta:  delta,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Delta != items[j].Delta {
			return items[i].Delta > items[j].Delta
		}
		return items[i].After > items[j].After
	})
	topGrown := make([]TimelineDiffItem, 0, 10)
	for _, it := range items {
		if it.Delta > 0 && len(topGrown) < 10 {
			topGrown = append(topGrown, it)
		}
	}
	return TimelineDiffReport{
		ReadOnly:  true,
		From:      *fromSnap,
		To:        *toSnap,
		NetDelta:  net,
		FreeDelta: toSnap.Available - fromSnap.Available,
		Items:     items,
		TopGrown:  topGrown,
	}, nil
}

func (d *Disk) DeleteTimelineSnapshot(id string) ([]TimelineSnapshot, error) {
	list, err := readTimelineFile(d.home)
	if err != nil {
		return nil, err
	}
	next := make([]TimelineSnapshot, 0, len(list))
	for _, s := range list {
		if s.ID != id {
			next = append(next, s)
		}
	}
	if err := writeTimelineFile(d.home, next); err != nil {
		return nil, err
	}
	return d.TimelineSnapshots()
}
