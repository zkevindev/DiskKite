package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/rules"
	"github.com/zkevindev/DiskKite/internal/scan"
)

const goMarker = "This directory holds cached build artifacts from the Go build system."
const manifestName = "manifest.json"

var staleFiles = errors.New("文件选择已失效，请重新扫描")

type fileState struct {
	copies     map[string]copyTicket
	mu         sync.Mutex
	generation uint64
	tickets    map[string]cacheTicket
	confirm    func(context.Context, string, []FileRow) (bool, error)
	recycle    func(string) error
}

type recoveryRecord struct {
	Duplicate    bool `json:",omitempty"`
	Large        bool `json:",omitempty"`
	Relative     string
	File, Parent scan.Stamp
}

type cacheTicket struct {
	record recoveryRecord
	stored string
	row    FileRow
}

type FileOutcome struct {
	Cancelled bool   `json:"cancelled"`
	BatchID   string `json:"batchId,omitempty"`
	Completed int    `json:"completed"`
	Skipped   int    `json:"skipped"`
	Bytes     int64  `json:"bytes"`
	Warning   string `json:"warning"`
}

func (d *Disk) recoveryRoot() string { return filepath.Join(d.home, ".diskkite-recovery") }

// Only conventional developer caches under the home directory qualify.
// Analysis roots, user choices and environment overrides confer no write access.
func (d *Disk) safeCaches() []Item {
	goRoot, npmRoot := ".cache/go-build", ".npm/_cacache"
	switch runtime.GOOS {
	case "darwin":
		goRoot = "Library/Caches/go-build"
	case "windows":
		goRoot = "AppData/Local/go-build"
		npmRoot = "AppData/Local/npm-cache/_cacache"
	}
	return []Item{
		{Kind: "go", Name: "Go 构建缓存", Path: filepath.Join(d.home, goRoot)},
		{Kind: "npm", Name: "npm 包缓存", Path: filepath.Join(d.home, npmRoot)},
	}
}

func eligible(item Item, path string) bool {
	rel, err := filepath.Rel(item.Path, path)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	name := filepath.ToSlash(rel)
	if item.Kind == "npm" && !strings.HasPrefix(name, "content-v2/") {
		return false
	}
	return rules.CacheEntry(item.Kind, name, false, 0)
}

func goCacheMarker(root string) bool {
	name := filepath.Join(root, "README")
	if scan.CheckPath(name) != nil {
		return false
	}
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return false
	}
	f, err := os.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4096))
	return err == nil && strings.HasPrefix(string(data), goMarker)
}

func (d *Disk) checkedDir(path string) (scan.Stamp, error) {
	if !contains(d.home, path) || scan.CheckPath(path) != nil {
		return scan.Stamp{}, staleFiles
	}
	var first scan.Stamp
	for p := path; ; p = filepath.Dir(p) {
		st, err := scan.Identify(p, true)
		if err != nil {
			return scan.Stamp{}, err
		}
		if p == path {
			first = st
		}
		if st.Volume != first.Volume {
			return scan.Stamp{}, staleFiles
		}
		if p == d.home {
			break
		}
		if p == filepath.Dir(p) {
			return scan.Stamp{}, staleFiles
		}
		if _, err := os.Lstat(filepath.Join(p, ".git")); !os.IsNotExist(err) {
			return scan.Stamp{}, staleFiles
		}
	}
	return first, nil
}

func (d *Disk) candidate(item Item, path string, now time.Time, parents map[string]scan.Stamp) (cacheTicket, error) {
	if !eligible(item, path) {
		return cacheTicket{}, staleFiles
	}
	dir := filepath.Dir(path)
	parent, cached := parents[dir]
	if !cached {
		var err error
		parent, err = d.checkedDir(dir)
		if err != nil {
			return cacheTicket{}, err
		}
		if parents != nil {
			parents[dir] = parent
		}
	}
	file, err := scan.Identify(path, false)
	if err != nil || file.Volume != parent.Volume || !rules.Expired(file.Modified/1e6, now, 7) {
		return cacheTicket{}, staleFiles
	}
	rel, err := filepath.Rel(d.home, path)
	if err != nil || !filepath.IsLocal(rel) {
		return cacheTicket{}, staleFiles
	}
	return cacheTicket{record: recoveryRecord{Relative: rel, File: file, Parent: parent}, row: FileRow{Path: path, Kind: item.Name, ModifiedAt: file.Modified / 1e6, Bytes: file.Allocated}}, nil
}

// A view has its own expiring set of tickets. Neither filenames supplied by
// the webview nor previous scans can be used as move instructions.
func (d *Disk) ReviewFiles(ctx context.Context, stored bool) (FileReport, error) {
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	s.tickets = nil
	s.copies = nil
	report := FileReport{Items: []FileRow{}}
	pending := map[string]cacheTicket{}
	accept := func(t cacheTicket) {
		report.Count++
		report.Bytes += t.row.Bytes
		t.row.ID = fmt.Sprintf("cache-%d-%d", s.generation, len(report.Items))
		pending[t.row.ID] = t
		report.Items = append(report.Items, t.row)
	}
	if stored {
		warnings, err := d.readBatches(ctx, accept)
		if err != nil {
			return FileReport{}, err
		}
		report.Warnings = warnings
	} else {
		now := time.Now()
		// Cache directory identities only for discovery. Every move checks
		// its ancestors and the file again after native confirmation.
		parents := make(map[string]scan.Stamp)
		for _, item := range d.safeCaches() {
			if _, err := os.Lstat(item.Path); os.IsNotExist(err) {
				continue
			}
			if _, err := d.checkedDir(item.Path); err != nil || (item.Kind == "go" && !goCacheMarker(item.Path)) {
				report.Warnings++
				continue
			}
			tree, err := scan.Tree(ctx, item.Path, func(rel string, size, modified int64, mode fs.FileMode) {
				if size <= 0 || !rules.Expired(modified, now, 7) || mode.Perm()&0111 != 0 {
					return
				}
				path := filepath.Join(item.Path, filepath.FromSlash(rel))
				if !eligible(item, path) {
					return
				}
				ticket, err := d.candidate(item, path, now, parents)
				if err != nil {
					report.Warnings++
					return
				}
				accept(ticket)
			})
			if err != nil {
				return FileReport{}, err
			}
			report.Warnings += tree.Warnings
		}
	}
	if err := ctx.Err(); err != nil {
		return FileReport{}, err
	}
	sort.SliceStable(report.Items, func(i, j int) bool { return report.Items[i].Bytes > report.Items[j].Bytes })
	s.tickets = pending
	return report, nil
}

func payload(batch string, index int, r recoveryRecord) string {
	return filepath.Join(batch, fmt.Sprintf("%03d-%s", index, filepath.Base(r.Relative)))
}

// Write the recovery map before moving anything. Missing payloads represent
// interrupted moves or files already restored. No recursive removal is used.
func (d *Disk) saveBatch(files []cacheTicket) (string, error) {
	root := d.recoveryRoot()
	if err := scan.CheckPath(d.home); err != nil {
		return "", err
	}
	if err := os.Mkdir(root, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	if _, err := d.checkedDir(root); err != nil {
		return "", err
	}
	batch, err := os.MkdirTemp(root, "batch-")
	if err != nil {
		return "", err
	}
	records := make([]recoveryRecord, len(files))
	for i, f := range files {
		records[i] = f.record
	}
	file, err := os.OpenFile(filepath.Join(batch, manifestName), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(records)
	if err == nil && len(data) > 4<<20 {
		err = errors.New("恢复清单过大，请减少勾选数量")
	}
	if err == nil {
		_, err = file.Write(data)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	return batch, errors.Join(err, closeErr)
}

func loadRecords(batch string) ([]recoveryRecord, int64, error) {
	name := filepath.Join(batch, manifestName)
	st, err := os.Lstat(name)
	if err != nil || !st.Mode().IsRegular() || scan.CheckPath(name) != nil || st.Size() > 4<<20 {
		return nil, 0, staleFiles
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	var records []recoveryRecord
	if err != nil || len(data) > 4<<20 || json.Unmarshal(data, &records) != nil || len(records) == 0 || len(records) > maxFiles {
		return nil, 0, staleFiles
	}
	return records, st.ModTime().UnixMilli(), nil
}

func (d *Disk) readBatches(ctx context.Context, accept func(cacheTicket)) (int, error) {
	root := d.recoveryRoot()
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return 0, nil
	}
	if _, err := d.checkedDir(root); err != nil {
		return 0, err
	}
	batches, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	warnings := 0
	for _, entry := range batches {
		if err := ctx.Err(); err != nil {
			return warnings, err
		}
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "batch-") {
			continue
		}
		batch := filepath.Join(root, entry.Name())
		if _, err := d.checkedDir(batch); err != nil {
			warnings++
			continue
		}
		records, storedAt, err := loadRecords(batch)
		if err != nil {
			warnings++
			continue
		}
		for i, r := range records {
			if !filepath.IsLocal(r.Relative) || filepath.Clean(r.Relative) != r.Relative {
				warnings++
				continue
			}
			source := payload(batch, i, r)
			st, err := scan.Identify(source, false)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil || st != r.File {
				warnings++
				continue
			}
			original := filepath.Join(d.home, r.Relative)
			var kind string
			if r.Duplicate || r.Large {
				if r.Duplicate != r.Large && personalLocation(r.Relative) {
					kind = "重复文件"
					if r.Large {
						kind = "大文件"
					}
				}
			} else {
				for _, item := range d.safeCaches() {
					if eligible(item, original) {
						kind = item.Name
						break
					}
				}
			}
			if kind == "" {
				warnings++
				continue
			}
			accept(cacheTicket{record: r, stored: source, row: FileRow{Path: original, Kind: kind, Bytes: st.Allocated, ModifiedAt: st.Modified / 1e6, StoredAt: storedAt, BatchID: entry.Name()}})
		}
	}
	return warnings, nil
}

func confirmFileAction(ctx context.Context, action string, rows []FileRow) (bool, error) {
	parent := mygo.CallerWindow(ctx)
	if parent == nil {
		return false, errors.New("只能在应用内确认")
	}
	label := map[string]string{"large": "移到回收区", "duplicate": "移到回收区", "store": "移到回收区", "restore": "恢复到原位置", "trash": "移到系统回收站"}[action]
	note := map[string]string{
		"large":     "这些文件可能是唯一副本。移入后原路径将不可用，云端可能同步此变更。回收区仍占用空间，可在 DiskKite 中恢复。",
		"duplicate": "仅移动勾选的副本，保留指定文件。云同步目录的变动可能同步到其他设备。移入后仍占用空间，可在回收区恢复。",
		"store":     "缓存可能需要重新生成或下载。移入后仍占用磁盘空间，可在 DiskKite 中恢复。",
		"restore":   "原目录已变化或存在同名文件时会跳过，不覆盖现有文件。",
		"trash":     "操作后无法在 DiskKite 中恢复。请通过系统回收站管理文件，清空后才会释放空间。",
	}[action]
	var lines []string
	var bytes int64
	for i, row := range rows {
		if i < 4 {
			lines = append(lines, row.Path)
		}
		bytes += row.Bytes
	}
	if len(rows) > 4 {
		lines = append(lines, fmt.Sprintf("另有 %d 个文件", len(rows)-4))
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个文件%s？", len(rows), label), Detail: fmt.Sprintf("%s\n\n共 %.2f MiB。%s", strings.Join(lines, "\n"), float64(bytes)/(1<<20), note),
		Buttons: []string{"取消", label}, DefaultButton: 0, CancelButton: 0})
	return answer.Button == 1, err
}

func (t cacheTicket) allows(action string) bool {
	switch {
	case t.stored != "":
		return action == "restore" || action == "trash"
	case t.record.Duplicate:
		return false // StoreDuplicates must also verify a keeper.
	case t.record.Large:
		return action == "large"
	default:
		return action == "store"
	}
}

// Resolve only current tickets. Batch IDs are display metadata, never paths
// or authorization to move the contents of a directory. Caller holds s.mu.
func (s *fileState) selected(action string, ids []string) ([]cacheTicket, error) {
	if len(ids) == 0 || len(ids) > maxFiles {
		return nil, staleFiles
	}
	seen := map[string]bool{}
	files := make([]cacheTicket, 0, len(ids))
	for _, id := range ids {
		f, ok := s.tickets[id]
		if !ok || seen[id] || !f.allows(action) {
			return nil, staleFiles
		}
		seen[id] = true
		files = append(files, f)
	}
	return files, nil
}

// PreviewRestore only inspects the requested files. A successful preview does
// not bypass the identity, usage and destination checks after confirmation.
func (d *Disk) PreviewRestore(ctx context.Context, ids []string) (map[string]string, error) {
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	files, err := s.selected("restore", ids)
	if err != nil {
		return nil, err
	}
	issues := map[string]string{}
	targets := map[string]int{}
	for _, f := range files {
		targets[f.row.Path]++
	}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if targets[f.row.Path] > 1 {
			issues[f.row.ID] = "多个版本指向同一路径，请返回仅选一份。"
			continue
		}
		if _, err := d.checkedDir(filepath.Dir(f.stored)); err != nil {
			issues[f.row.ID] = "回收区目录已变化或不可访问。"
			continue
		}
		if st, err := scan.Identify(f.stored, false); err != nil || st != f.record.File {
			issues[f.row.ID] = "回收区文件已变化或不可访问。"
			continue
		}
		if err := d.checkDestination(f.row.Path, f.record, true); err != nil {
			issues[f.row.ID] = err.Error()
		}
	}
	return issues, nil
}

func (d *Disk) ApplyFiles(ctx context.Context, action string, ids []string) (FileOutcome, error) {
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	files, err := s.selected(action, ids)
	if err != nil {
		return FileOutcome{}, err
	}
	return d.applyBatch(ctx, action, files, nil)
}

// Called with files.mu held. Only the duplicate review can provide a keeper.
func (d *Disk) applyBatch(ctx context.Context, action string, files []cacheTicket, keepers []copyTicket) (FileOutcome, error) {
	var result FileOutcome
	s := &d.files
	rows := make([]FileRow, len(files))
	for i, f := range files {
		rows[i] = f.row
	}
	confirm := s.confirm
	if confirm == nil {
		confirm = confirmFileAction
	}
	ok, err := confirm(ctx, action, rows)
	if err != nil {
		return result, err
	}
	if !ok {
		return FileOutcome{Cancelled: true}, nil
	}
	s.tickets = nil
	s.copies = nil
	if err := ctx.Err(); err != nil {
		return result, err
	}
	busy, err := busyFiles(ctx)
	if err != nil {
		return result, fmt.Errorf("未能核实文件占用，未执行操作。%w", err)
	}
	if !d.moving.CompareAndSwap(false, true) {
		return result, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	batch := ""
	batches := map[string]bool{}
	if action == "store" || action == "duplicate" || action == "large" {
		batch, err = d.saveBatch(files)
		if err != nil {
			return result, err
		}
		batches[batch] = true
	}
	for i, t := range files {
		if ctx.Err() != nil {
			result.Warning = "操作已中止，已完成的项目保留当前状态。"
			break
		}
		if t.stored != "" {
			batches[filepath.Dir(t.stored)] = true
		}
		var err error
		if action == "duplicate" && !d.verifyPair(ctx, t, keepers[i], busy) {
			err = errors.New("保留文件或副本已变化、正在使用或无法核实，已跳过。")
		} else {
			err = d.applyOne(action, batch, i, t, busy)
		}
		if err != nil {
			if result.Warning == "" {
				result.Warning = err.Error()
			}
			continue
		}
		if batch != "" {
			result.BatchID = filepath.Base(batch)
		}
		result.Completed++
		result.Bytes += t.row.Bytes
	}
	result.Skipped = len(files) - result.Completed
	for folder := range batches {
		if _, err := d.checkedDir(folder); err != nil {
			continue
		}
		entries, err := os.ReadDir(folder)
		if err == nil && len(entries) == 1 && entries[0].Name() == manifestName && entries[0].Type().IsRegular() {
			if os.Remove(filepath.Join(folder, manifestName)) == nil {
				_ = os.Remove(folder)
			}
		}
	}
	return result, nil
}

func (d *Disk) applyOne(action, batch string, index int, t cacheTicket, busy func(string) bool) error {
	original := t.row.Path
	from, to := t.stored, original
	if action == "duplicate" || action == "store" || action == "large" {
		from, to = original, payload(batch, index, t.record)
	}
	if action == "store" {
		valid := false
		for _, item := range d.safeCaches() {
			if !eligible(item, from) {
				continue
			}
			check, err := d.candidate(item, from, time.Now(), nil)
			valid = err == nil && check.record == t.record && (item.Kind != "go" || goCacheMarker(item.Path))
		}
		if !valid {
			return staleFiles
		}
	}
	src, err := d.checkedDir(filepath.Dir(from))
	if err != nil {
		return staleFiles
	}
	file, err := scan.Identify(from, false)
	if err != nil || file != t.record.File || src.Volume != file.Volume || (action == "duplicate" || action == "large") && src != t.record.Parent {
		return staleFiles
	}
	if busy(from) {
		return errors.New("文件正在使用或权限无法核实，已跳过。")
	}
	if action == "trash" {
		recycle := d.files.recycle
		if recycle == nil {
			recycle = mygo.Shell.TrashItem
		}
		return recycle(from)
	}
	if err := d.checkDestination(to, t.record, action == "restore"); err != nil {
		return err
	}
	if err := moveExclusive(from, to); err != nil {
		return err
	}
	if after, err := scan.Identify(to, false); err != nil || after != file {
		if err := moveExclusive(to, from); err != nil {
			return fmt.Errorf("无法回滚，请检查 %s", to)
		}
		return staleFiles
	}
	return nil
}

func (d *Disk) checkDestination(to string, record recoveryRecord, restore bool) error {
	dest, err := d.checkedDir(filepath.Dir(to))
	if err != nil || dest.Volume != record.File.Volume || (restore && dest != record.Parent) {
		return errors.New("目标目录已变化或不可访问，文件保留在原处。")
	}
	if _, err := os.Lstat(to); err == nil {
		return errors.New("目标位置已有同名文件，不会覆盖。")
	} else if !os.IsNotExist(err) {
		return errors.New("无法核实目标位置，已跳过。")
	}
	return nil
}
