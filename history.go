package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/zkevindev/DiskKite/internal/scan"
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
	points := []SpacePoint{}
	dir := filepath.Join(home, ".diskkite")
	if err := scan.CheckPath(home); err != nil {
		return nil, err
	}
	if point != nil {
		if !point.valid() {
			return nil, errors.New("容量读数异常")
		}
		if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return nil, err
		}
	}
	if err := scan.CheckPath(dir); err != nil {
		if point == nil && os.IsNotExist(err) {
			return points, nil
		}
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	invalid := errors.New("空间记录异常，已保留原文件，请检查 ~/.diskkite/space.json")
	if st, err := root.Lstat(historyName); err == nil {
		if !st.Mode().IsRegular() || st.Size() > 32<<10 || scan.CheckPath(filepath.Join(dir, historyName)) != nil {
			return nil, invalid
		}
		data, err := root.ReadFile(historyName)
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(data, &points) != nil || points == nil || len(points) > maxPoints {
			return nil, invalid
		}
		for _, p := range points {
			if !p.valid() {
				return nil, invalid
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if point == nil {
		return points, nil
	}
	points = append(points, *point)
	if len(points) > maxPoints {
		points = points[len(points)-maxPoints:]
	}
	name := ".space-" + rand.Text()
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	defer root.Remove(name)
	err = json.NewEncoder(f).Encode(points)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if err := root.Rename(name, historyName); err != nil {
		return nil, err
	}
	return points, nil
}
