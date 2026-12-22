package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

const manifestVersion = 1
const maxManifestBytes = 4 << 20

type recoveryManifest struct {
	Version  int              `json:"version"`
	Batch    string           `json:"batch"`
	Source   string           `json:"source"`
	StoredAt int64            `json:"storedAt"`
	Files    []recoveryRecord `json:"files"`
}

func validSource(source string) bool {
	return source == "store" || source == "large" || source == "duplicate"
}

func writeManifest(batch, source string, files []cacheTicket) error {
	if !validSource(source) || len(files) == 0 || len(files) > maxFiles {
		return staleFiles
	}
	m := recoveryManifest{
		Version: manifestVersion, Batch: filepath.Base(batch), Source: source,
		StoredAt: time.Now().UnixMilli(), Files: make([]recoveryRecord, len(files)),
	}
	for i, t := range files {
		if t.source != source {
			return staleFiles
		}
		m.Files[i] = t.record
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(data) > maxManifestBytes {
		return errors.New("恢复清单过大，请减少勾选数量")
	}
	name := filepath.Join(batch, manifestName)
	f, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

// A single versioned format. Never guess a batch's origin or age from its
// filenames, directory timestamps or a previous version's recovery layout.
func readManifest(batch string) (recoveryManifest, error) {
	var m recoveryManifest
	name := filepath.Join(batch, manifestName)
	st, err := os.Lstat(name)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxManifestBytes || scan.CheckPath(name) != nil {
		return m, staleFiles
	}
	f, err := os.Open(name)
	if err != nil {
		return m, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxManifestBytes+1))
	if err != nil || len(data) > maxManifestBytes || json.Unmarshal(data, &m) != nil ||
		m.Version != manifestVersion || m.Batch != filepath.Base(batch) || !validSource(m.Source) ||
		m.StoredAt <= 0 || time.UnixMilli(m.StoredAt).Year() > 9999 || len(m.Files) == 0 || len(m.Files) > maxFiles {
		return recoveryManifest{}, staleFiles
	}
	return m, nil
}

type RecoveryTotals struct {
	Count int   `json:"count"`
	Bytes int64 `json:"bytes"`
}

func (t *RecoveryTotals) add(size int64) { t.Count++; t.Bytes += size }

// No paths, identifiers or action tickets are exposed by --recovery.
type RecoveryStats struct {
	ReadOnly       bool                       `json:"readOnly"`
	AllocatedBytes int64                      `json:"allocatedBytes"`
	Batches        int                        `json:"batches"`
	Tracked        RecoveryTotals             `json:"tracked"`
	ThirtyDays     RecoveryTotals             `json:"thirtyDays"`
	Cutoff         int64                      `json:"cutoff"`
	Sources        map[string]*RecoveryTotals `json:"sources"`
	Warnings       int                        `json:"warnings"`
	Problems       map[string]int             `json:"problems"`
}

func (s *RecoveryStats) warn(reason string, n int) {
	if n > 0 {
		s.Warnings += n
		s.Problems[reason] += n
	}
}

func (d *Disk) storedKind(source, relative string) string {
	if !filepath.IsLocal(relative) || filepath.Clean(relative) != relative {
		return ""
	}
	switch source {
	case "large", "duplicate":
		if !personalLocation(relative) {
			return ""
		}
		if source == "large" {
			return "大文件"
		}
		return "重复文件"
	case "store":
		for _, item := range d.safeCaches() {
			if eligible(item, filepath.Join(d.home, relative)) {
				return item.Name
			}
		}
	}
	return ""
}

func (d *Disk) RevealRecovery() error {
	root := d.recoveryRoot()
	if _, err := d.checkedDir(root); err != nil {
		return staleFiles
	}
	mygo.Shell.ShowItemInFolder(root)
	return nil
}

func (d *Disk) readBatches(ctx context.Context, accept func(cacheTicket)) (*RecoveryStats, error) {
	stats := &RecoveryStats{
		ReadOnly: true, Cutoff: time.Now().Add(-30 * 24 * time.Hour).UnixMilli(),
		Sources: map[string]*RecoveryTotals{}, Problems: map[string]int{},
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root := d.recoveryRoot()
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return stats, nil
	}
	if _, err := d.checkedDir(root); err != nil {
		return nil, err
	}
	// Measure allocated blocks independently of manifest validity. Even a
	// damaged batch still uses space, but must not receive movement tickets.
	usage, err := scan.Tree(ctx, root, nil)
	if err != nil {
		return nil, err
	}
	stats.AllocatedBytes = usage.Bytes
	stats.warn("unreadable", usage.Warnings)
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "batch-") {
			stats.warn("unlisted", 1)
			continue
		}
		batch := filepath.Join(root, entry.Name())
		if _, err := d.checkedDir(batch); err != nil {
			stats.warn("unreadable", 1)
			continue
		}
		m, err := readManifest(batch)
		if err != nil {
			stats.warn("manifest", 1)
			continue
		}
		content, err := os.ReadDir(batch)
		if err != nil {
			stats.warn("unreadable", 1)
			continue
		}
		names := map[string]bool{}
		for _, child := range content {
			if child.Name() != manifestName {
				names[child.Name()] = true
			}
		}
		before := stats.Tracked.Count
		for i, r := range m.Files {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			kind := d.storedKind(m.Source, r.Relative)
			if kind == "" {
				stats.warn("invalid", 1)
				continue
			}
			source := payload(batch, i, r)
			// Absent files may have been restored or never moved.
			if !names[filepath.Base(source)] {
				continue
			}
			delete(names, filepath.Base(source))
			st, err := scan.Identify(source, false)
			if err != nil || st != r.File {
				stats.warn("changed", 1)
				continue
			}
			stats.Tracked.add(st.Allocated)
			if m.StoredAt <= stats.Cutoff {
				stats.ThirtyDays.add(st.Allocated)
			}
			if stats.Sources[m.Source] == nil {
				stats.Sources[m.Source] = &RecoveryTotals{}
			}
			stats.Sources[m.Source].add(st.Allocated)
			if accept != nil {
				row := FileRow{Path: filepath.Join(d.home, r.Relative), Kind: kind, Bytes: st.Allocated, ModifiedAt: st.Modified / 1e6, StoredAt: m.StoredAt, BatchID: m.Batch}
				accept(cacheTicket{record: r, stored: source, row: row, source: m.Source})
			}
		}
		stats.warn("unlisted", len(names))
		if stats.Tracked.Count > before {
			stats.Batches++
		} else if len(content) == 1 {
			stats.warn("empty", 1)
		}
	}
	return stats, nil
}
