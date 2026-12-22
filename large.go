package main

import (
	"container/heap"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"sort"

	"github.com/zkevindev/DiskKite/internal/scan"
)

const maxFiles = 500

type FileRow struct {
	ID         string `json:"id,omitempty"`
	Path       string `json:"path"`
	Kind       string `json:"kind,omitempty"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	StoredAt   int64  `json:"storedAt,omitempty"`
}

type FileReport struct {
	Items    []FileRow `json:"items"`
	Count    int       `json:"count"`
	Bytes    int64     `json:"bytes"`
	Warnings int       `json:"warnings"`
	ReadOnly bool      `json:"readOnly"`
}

type largest []FileRow

func (h largest) Len() int { return len(h) }
func (h largest) Less(i, j int) bool {
	if h[i].Bytes == h[j].Bytes {
		return h[i].Path > h[j].Path
	}
	return h[i].Bytes < h[j].Bytes
}
func (h largest) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *largest) Push(v any)   { *h = append(*h, v.(FileRow)) }
func (h *largest) Pop() any     { last := len(*h) - 1; v := (*h)[last]; *h = (*h)[:last]; return v }

func (d *Disk) LargeFiles(ctx context.Context, index, minimum int) (FileReport, error) {
	roots := d.Locations()
	path := d.largeChoice.current()
	if index >= 0 && index < len(roots) {
		path = roots[index].Path
	} else if index != -1 || path == "" {
		return FileReport{}, errors.New("请选择要分析的目录")
	}
	rules, err := d.Exclusions()
	if err != nil {
		return FileReport{}, err
	}
	return largeFiles(ctx, path, minimum, rules...)
}

func largeFiles(ctx context.Context, path string, minimum int, patterns ...string) (FileReport, error) {
	if minimum < 1 || minimum > 1<<30 {
		return FileReport{}, errors.New("最低占用必须为 1 到 1073741824 MiB")
	}
	result := FileReport{ReadOnly: true}
	top := largest{}
	rules, err := scan.CompileExclusions(patterns)
	if err != nil {
		return FileReport{}, err
	}
	session := scan.Session{Exclude: rules}
	tree, err := session.Tree(ctx, path, func(rel string, size, modified int64, _ fs.FileMode) {
		if size < int64(minimum)<<20 {
			return
		}
		result.Count++
		result.Bytes += size
		if len(top) == maxFiles && size <= top[0].Bytes {
			return
		}
		row := FileRow{Path: filepath.Join(path, filepath.FromSlash(rel)), Bytes: size, ModifiedAt: modified}
		if len(top) < maxFiles {
			heap.Push(&top, row)
		} else {
			top[0] = row
			heap.Fix(&top, 0)
		}
	})
	if err != nil {
		return FileReport{}, err
	}
	sort.Sort(sort.Reverse(top))
	result.Items = top
	result.Warnings = tree.Warnings
	return result, nil
}
