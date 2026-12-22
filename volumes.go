package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
)

type VolumeInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Total     int64  `json:"total"`
	Data      int64  `json:"data"`
	Available int64  `json:"available"`
	Builtin   bool   `json:"builtin"`
}

type volumeState struct {
	mu      sync.Mutex
	allowed map[string]bool
}

func (d *Disk) Volumes() ([]VolumeInfo, error) {
	list, err := listVolumes(d.home)
	if err != nil {
		return nil, err
	}
	d.volumes.mu.Lock()
	d.volumes.allowed = map[string]bool{}
	for _, v := range list {
		d.volumes.allowed[v.Path] = true
	}
	d.volumes.mu.Unlock()
	return list, nil
}

func (d *Disk) volumeAllowed(path string) bool {
	d.volumes.mu.Lock()
	defer d.volumes.mu.Unlock()
	for root := range d.volumes.allowed {
		if contains(root, path) {
			return true
		}
	}
	return false
}

// AnalyzeVolume inspects any discovered mounted volume strictly read-only.
func (d *Disk) AnalyzeVolume(ctx context.Context, volPath, relative string) (Breakdown, error) {
	volPath = filepath.Clean(volPath)
	d.volumes.mu.Lock()
	ok := d.volumes.allowed[volPath]
	d.volumes.mu.Unlock()
	if !ok {
		if _, err := d.Volumes(); err != nil {
			return Breakdown{}, err
		}
		d.volumes.mu.Lock()
		ok = d.volumes.allowed[volPath]
		d.volumes.mu.Unlock()
	}
	if !ok {
		return Breakdown{}, errors.New("未找到该挂载卷，请刷新卷列表后重试")
	}
	path, err := resolve(volPath, relative)
	if err != nil {
		return Breakdown{}, err
	}
	d.resetReview()
	return readOnly(ctx, path, d.home)
}
