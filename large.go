package main

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"

	"github.com/zkevindev/DiskKite/internal/scan"
)

const maxFiles = 500

type FileRow struct {
	Level      string `json:"level,omitempty"`
	AppName    string `json:"appName,omitempty"`
	Reason     string `json:"reason,omitempty"`
	ID         string `json:"id,omitempty"`
	Path       string `json:"path"`
	Kind       string `json:"kind,omitempty"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	StoredAt   int64  `json:"storedAt,omitempty"`
	BatchID    string `json:"batchId,omitempty"`
}

type FileReport struct {
	Recovery *RecoveryStats `json:"recovery,omitempty"`
	Items    []FileRow      `json:"items"`
	Count    int            `json:"count"`
	Bytes    int64          `json:"bytes"`
	Warnings int            `json:"warnings"`
	ReadOnly bool           `json:"readOnly"`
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
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	s.copies = nil
	s.generation++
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
	report, err := largeFiles(ctx, path, minimum, rules...)
	if err != nil {
		return FileReport{}, err
	}
	// Only issue tickets for visible personal files in the returned top 500.
	// The command line calls largeFiles directly and never receives tickets.
	tickets := map[string]cacheTicket{}
	for i := range report.Items {
		if err := ctx.Err(); err != nil {
			return FileReport{}, err
		}
		row := &report.Items[i]
		row.Kind = fileKind(filepath.ToSlash(row.Path))
		t, err := d.personalFile(row.Path)
		if err != nil || t.row.Bytes != row.Bytes || t.row.ModifiedAt != row.ModifiedAt {
			continue
		}
		row.ID = fmt.Sprintf("large-%d-%d", s.generation, i)
		t.row = *row
		t.source = "large"
		tickets[row.ID] = t
	}
	if err := ctx.Err(); err != nil {
		return FileReport{}, err
	}
	report.ReadOnly = len(tickets) == 0
	s.tickets = tickets
	return report, nil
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
