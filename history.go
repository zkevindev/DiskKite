package main

import (
	"errors"
	"sync"
	"time"
)

type SpacePoint struct {
	At        int64 `json:"at"`
	Total     int64 `json:"total"`
	Available int64 `json:"available"`
}

const historyName = "space.json"
const maxPoints = 90

var historyMu sync.Mutex

func (d *Disk) SpaceHistory() ([]SpacePoint, error) {
	return spaceHistory(d.home, nil)
}

// Explicit samples are never throttled. Only time and volume counters persist.
func (d *Disk) RecordSpace() ([]SpacePoint, error) {
	v, err := d.Volume()
	if err != nil {
		return nil, err
	}
	return spaceHistory(d.home, &SpacePoint{time.Now().UnixMilli(), v.Total, v.Available})
}

func (p SpacePoint) valid() bool {
	return p.At > 0 && p.Total > 0 && p.Available >= 0 && p.Available <= p.Total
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
	_, err := updateSpaceHistory(d.home, &SpacePoint{r.ScannedAt, r.Volume.Total, r.Volume.Available}, true)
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
