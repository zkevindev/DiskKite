package main

import (
	"errors"
	"path/filepath"
	"sort"
	"sync"
	"time"
	"unicode/utf8"
)

type SpacePoint struct {
	At         int64            `json:"at"`
	Total      int64            `json:"total"`
	Available  int64            `json:"available"`
	Source     string           `json:"source,omitempty"`
	Categories map[string]int64 `json:"categories,omitempty"`
	Folders    map[string]int64 `json:"folders,omitempty"`
}

// SpaceAttributionItem represents a single category or folder whose size
// changed between two recorded SpacePoints.
type SpaceAttributionItem struct {
	Kind   string `json:"kind"` // "category" or "folder"
	Key    string `json:"key"`
	Label  string `json:"label"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Delta  int64  `json:"delta"`
}

// SpaceAttribution summarizes free-space change between two points and the
// categories/folders that grew or shrank most.
type SpaceAttribution struct {
	FromAt        int64                  `json:"fromAt"`
	ToAt          int64                  `json:"toAt"`
	FromAvailable int64                  `json:"fromAvailable"`
	ToAvailable   int64                  `json:"toAvailable"`
	FreeDelta     int64                  `json:"freeDelta"`
	TopGrown      []SpaceAttributionItem `json:"topGrown"`
	TopShrunk     []SpaceAttributionItem `json:"topShrunk,omitempty"`
}

const historyName = "space.json"
const maxPoints = 90

var historyMu sync.Mutex

var checkupCategoryLabels = map[string]string{
	"safe":       "安全清理缓存",
	"docker":     "容器与镜像",
	"aimodels":   "AI 模型与本地 Agent",
	"xcode":      "Xcode 衍生数据与归档",
	"residuals":  "疑似卸载残留",
	"idecaches":  "IDE 与测试工具缓存",
	"toolchains": "多版本语言工具链",
	"appcaches":  "浏览器、通讯与日志缓存",
	"installers": "遗留安装包",
	"archives":   "冗余压缩包与镜像",
	"bin":        "DiskKite 回收区",
	"hidden":     "隐形空间",
}

func checkupCategoryTitle(key string) string {
	if title, ok := checkupCategoryLabels[key]; ok {
		return title
	}
	return key
}

func (d *Disk) SpaceHistory() ([]SpacePoint, error) {
	return spaceHistory(d.home, nil)
}

// Explicit samples are never throttled. Only time and volume counters persist.
func (d *Disk) RecordSpace() ([]SpacePoint, error) {
	v, err := d.Volume()
	if err != nil {
		return nil, err
	}
	return spaceHistory(d.home, &SpacePoint{
		At:        time.Now().UnixMilli(),
		Total:     v.Total,
		Available: v.Available,
		Source:    "manual",
	})
}

func topFolderSummary(folders map[string]int64, limit int) map[string]int64 {
	if len(folders) == 0 {
		return nil
	}
	type pair struct {
		k string
		v int64
	}
	list := make([]pair, 0, len(folders))
	for k, v := range folders {
		if k != "" && v > 0 && utf8.ValidString(k) {
			list = append(list, pair{k, v})
		}
	}
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	if len(list) > limit {
		list = list[:limit]
	}
	out := make(map[string]int64, len(list))
	for _, item := range list {
		out[item.k] = item.v
	}
	return out
}

func (d *Disk) recordGuardSpace(vol Volume, folders map[string]int64) ([]SpacePoint, error) {
	return spaceHistory(d.home, &SpacePoint{
		At:        time.Now().UnixMilli(),
		Total:     vol.Total,
		Available: vol.Available,
		Source:    "guard",
		Folders:   topFolderSummary(folders, 15),
	})
}

func validBreakdownMap(m map[string]int64, maxEntries int) bool {
	if len(m) > maxEntries {
		return false
	}
	for k, v := range m {
		if k == "" || !utf8.ValidString(k) || v < 0 {
			return false
		}
	}
	return true
}

func (p SpacePoint) valid() bool {
	return p.At > 0 && p.Total > 0 && p.Available >= 0 && p.Available <= p.Total &&
		validBreakdownMap(p.Categories, 32) &&
		validBreakdownMap(p.Folders, 64)
}

func spaceHistory(home string, point *SpacePoint) ([]SpacePoint, error) {
	return updateSpaceHistory(home, point, false)
}

// Called only when the native window accepts a completed checkup.
// CLI, exports, cancelled scans and stale worker results remain read-only.
func (d *Disk) recordCheckupSpace(r CheckupReport, enabled bool) error {
	if !enabled || r.ScannedAt <= 0 {
		return nil
	}
	cats := make(map[string]int64, len(r.Categories))
	for _, c := range r.Categories {
		if c.Key != "" && c.TotalBytes > 0 {
			cats[c.Key] = c.TotalBytes
		}
	}
	if len(cats) == 0 {
		cats = nil
	}
	_, err := updateSpaceHistory(d.home, &SpacePoint{
		At:         r.ScannedAt,
		Total:      r.Volume.Total,
		Available:  r.Volume.Available,
		Source:     "checkup",
		Categories: cats,
	}, true)
	return err
}

func updateSpaceHistory(home string, point *SpacePoint, automatic bool) ([]SpacePoint, error) {
	historyMu.Lock()
	defer historyMu.Unlock()

	if point != nil && !point.valid() {
		return nil, errors.New("容量读数异常")
	}
	root, err := localDir(home, point != nil)
	if err != nil || root == nil {
		return []SpacePoint{}, err
	}
	defer root.Close()
	points, err := readList[SpacePoint](root, historyName)
	if err != nil {
		return nil, err
	}
	invalid := errors.New("空间记录异常，已保留原文件，请检查 ~/.diskkite/space.json")
	if len(points) > maxPoints {
		return nil, invalid
	}
	for _, p := range points {
		if !p.valid() {
			return nil, invalid
		}
	}
	if point == nil {
		return points, nil
	}
	if automatic && len(points) > 0 {
		last := points[len(points)-1]
		elapsed := point.At - last.At
		delta := point.Available - last.Available
		if elapsed <= 0 || last.Total == point.Total && elapsed < time.Hour.Milliseconds() && delta > -(1<<30) && delta < 1<<30 {
			return points, nil
		}
	}
	points = append(points, *point)
	if len(points) > maxPoints {
		points = points[len(points)-maxPoints:]
	}
	if err := writeList(root, historyName, points); err != nil {
		return nil, err
	}
	return points, nil
}

// CompareSpacePoints attributes free-space changes between two SpacePoints
// using recorded category and/or top-folder breakdowns.
func CompareSpacePoints(from, to SpacePoint) SpaceAttribution {
	attr := SpaceAttribution{
		FromAt:        from.At,
		ToAt:          to.At,
		FromAvailable: from.Available,
		ToAvailable:   to.Available,
		FreeDelta:     to.Available - from.Available,
		TopGrown:      []SpaceAttributionItem{},
	}

	diffMap := func(kind string, a, b map[string]int64, labelFn func(string) string) {
		if len(a) == 0 || len(b) == 0 {
			return
		}
		keys := map[string]bool{}
		for k := range a {
			keys[k] = true
		}
		for k := range b {
			keys[k] = true
		}
		for k := range keys {
			before, after := a[k], b[k]
			delta := after - before
			if delta == 0 {
				continue
			}
			item := SpaceAttributionItem{
				Kind:   kind,
				Key:    k,
				Label:  labelFn(k),
				Before: before,
				After:  after,
				Delta:  delta,
			}
			if delta > 0 {
				attr.TopGrown = append(attr.TopGrown, item)
			} else {
				attr.TopShrunk = append(attr.TopShrunk, item)
			}
		}
	}

	diffMap("category", from.Categories, to.Categories, checkupCategoryTitle)
	diffMap("folder", from.Folders, to.Folders, func(p string) string {
		if base := filepath.Base(p); base != "" && base != "." && base != string(filepath.Separator) {
			return base
		}
		return p
	})

	sort.SliceStable(attr.TopGrown, func(i, j int) bool {
		if attr.TopGrown[i].Delta != attr.TopGrown[j].Delta {
			return attr.TopGrown[i].Delta > attr.TopGrown[j].Delta
		}
		return attr.TopGrown[i].Key < attr.TopGrown[j].Key
	})
	sort.SliceStable(attr.TopShrunk, func(i, j int) bool {
		if attr.TopShrunk[i].Delta != attr.TopShrunk[j].Delta {
			return attr.TopShrunk[i].Delta < attr.TopShrunk[j].Delta
		}
		return attr.TopShrunk[i].Key < attr.TopShrunk[j].Key
	})
	return attr
}

// LatestDropAttribution returns attribution for the most recent notable free-space
// drop (or the latest pair if no drop occurred).
func LatestDropAttribution(points []SpacePoint) *SpaceAttribution {
	if len(points) < 2 {
		return nil
	}
	for i := len(points) - 1; i >= 1; i-- {
		if points[i].Available < points[i-1].Available {
			attr := CompareSpacePoints(points[i-1], points[i])
			return &attr
		}
	}
	attr := CompareSpacePoints(points[len(points)-2], points[len(points)-1])
	return &attr
}
