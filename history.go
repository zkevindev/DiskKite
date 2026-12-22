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

// A sample is saved only on an explicit click. No file names or scan
// results are persisted with the time and the two volume counters.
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
	points = append(points, *point)
	if len(points) > maxPoints {
		points = points[len(points)-maxPoints:]
	}
	if err := writeList(root, historyName, points); err != nil {
		return nil, err
	}
	return points, nil
}
