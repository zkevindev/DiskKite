package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type copyTicket struct {
	file        cacheTicket
	digest      [sha256.Size]byte
	group       int
	recoverable bool
	root        string
}

type CopySelection struct {
	ID   string `json:"id"`
	Keep string `json:"keep"`
}

func validateDuplicateDir(path string) (string, error) {
	path = filepath.Clean(strings.TrimSpace(path))
	if !filepath.IsAbs(path) {
		return "", errors.New("请提供绝对目录路径")
	}
	if err := scan.CheckPath(path); err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("目标不是目录")
	}
	return path, nil
}

func (d *Disk) ChooseDuplicateFolder() (Location, error) {
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	loc, err := d.duplicateChoice.pickDirectory("选择查重目录")
	if loc.Path != "" {
		d.files.dupExtras = nil
		d.files.copies = nil
	}
	return loc, err
}

func (d *Disk) SetDuplicateFolder(path string) (Location, error) {
	clean, err := validateDuplicateDir(path)
	if err != nil {
		return Location{}, err
	}
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	d.duplicateChoice.mu.Lock()
	d.duplicateChoice.path = clean
	d.duplicateChoice.mu.Unlock()
	d.files.dupExtras = nil
	d.files.copies = nil
	return Location{Name: filepath.Base(clean), Path: clean}, nil
}

func (d *Disk) SetDuplicateFolders(paths []string) ([]Location, error) {
	var valid []Location
	seen := map[string]bool{}
	for _, raw := range paths {
		clean, err := validateDuplicateDir(raw)
		if err != nil {
			return nil, err
		}
		if seen[clean] {
			continue
		}
		seen[clean] = true
		valid = append(valid, Location{Name: filepath.Base(clean), Path: clean})
	}
	if len(valid) == 0 {
		return nil, errors.New("请先选择查重目录")
	}
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	d.duplicateChoice.mu.Lock()
	d.duplicateChoice.path = valid[0].Path
	d.duplicateChoice.mu.Unlock()
	d.files.dupExtras = nil
	for _, loc := range valid[1:] {
		d.files.dupExtras = append(d.files.dupExtras, loc.Path)
	}
	d.files.copies = nil
	return valid, nil
}

func (d *Disk) AddDuplicateFolder() (Location, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: mygo.FocusedWindow(), Title: "添加对比查重目录", Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return Location{}, err
	}
	return d.AddDuplicateFolderPath(paths[0])
}

func (d *Disk) AddDuplicateFolderPath(path string) (Location, error) {
	clean, err := validateDuplicateDir(path)
	if err != nil {
		return Location{}, err
	}
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	primary := d.duplicateChoice.current()
	if primary == "" {
		d.duplicateChoice.mu.Lock()
		d.duplicateChoice.path = clean
		d.duplicateChoice.mu.Unlock()
		d.files.copies = nil
		return Location{Name: filepath.Base(clean), Path: clean}, nil
	}
	if primary == clean {
		return Location{Name: filepath.Base(clean), Path: clean}, nil
	}
	for _, existing := range d.files.dupExtras {
		if existing == clean {
			return Location{Name: filepath.Base(clean), Path: clean}, nil
		}
	}
	d.files.dupExtras = append(d.files.dupExtras, clean)
	d.files.copies = nil
	return Location{Name: filepath.Base(clean), Path: clean}, nil
}

func (d *Disk) RemoveDuplicateFolder(path string) {
	clean := filepath.Clean(strings.TrimSpace(path))
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	primary := d.duplicateChoice.current()
	if primary == clean {
		next := ""
		if len(d.files.dupExtras) > 0 {
			next = d.files.dupExtras[0]
			d.files.dupExtras = d.files.dupExtras[1:]
		}
		d.duplicateChoice.mu.Lock()
		d.duplicateChoice.path = next
		d.duplicateChoice.mu.Unlock()
		d.files.copies = nil
		return
	}
	var kept []string
	for _, existing := range d.files.dupExtras {
		if existing != clean {
			kept = append(kept, existing)
		}
	}
	d.files.dupExtras = kept
	d.files.copies = nil
}

func (d *Disk) duplicateFoldersLocked() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = filepath.Clean(strings.TrimSpace(p))
		if p == "" || p == "." || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	if primary := d.duplicateChoice.current(); primary != "" {
		add(primary)
	}
	for _, extra := range d.files.dupExtras {
		add(extra)
	}
	return out
}

func (d *Disk) DuplicateFolders() []string {
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	return d.duplicateFoldersLocked()
}

func (d *Disk) DuplicateQuickFolders() []Location {
	if d == nil || d.home == "" {
		return nil
	}
	candidates := []struct{ name, dir string }{
		{"下载目录", "Downloads"},
		{"桌面", "Desktop"},
		{"文稿", "Documents"},
		{"图片", "Pictures"},
		{"影片", "Movies"},
		{"视频", "Videos"},
		{"音乐", "Music"},
	}
	var out []Location
	for _, item := range candidates {
		p := filepath.Join(d.home, item.dir)
		if info, err := os.Lstat(p); err == nil && info.IsDir() {
			out = append(out, Location{Name: item.name, Path: p})
		}
	}
	return out
}

func isRestrictedDuplicatePath(home, path string) bool {
	clean := filepath.Clean(path)
	lower := strings.ToLower(filepath.ToSlash(clean))
	if home != "" {
		for _, sub := range []string{".diskkite", ".diskkite-recovery"} {
			if contains(filepath.Join(home, sub), clean) {
				return true
			}
		}
		if runtime.GOOS == "darwin" {
			for _, sub := range []string{"Library", "Applications"} {
				if contains(filepath.Join(home, sub), clean) {
					return true
				}
			}
		}
		if contains(home, clean) {
			return false
		}
	}
	switch runtime.GOOS {
	case "darwin":
		for _, blocked := range []string{"/System", "/Library", "/usr", "/bin", "/sbin", "/private/etc", "/private/var", "/Applications"} {
			if contains(blocked, clean) {
				return true
			}
		}
	case "linux":
		for _, blocked := range []string{"/usr", "/bin", "/sbin", "/lib", "/lib64", "/etc", "/var", "/boot", "/proc", "/sys", "/dev", "/opt"} {
			if contains(blocked, clean) {
				return true
			}
		}
	case "windows":
		for _, marker := range []string{"/windows/", "/program files/", "/program files (x86)/", "/programdata/", "/appdata/"} {
			if strings.Contains(lower+"/", marker) {
				return true
			}
		}
	}
	return false
}

func safeRelativeDuplicatePath(rel string) bool {
	if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || !utf8.ValidString(rel) || strings.IndexFunc(rel, unicode.IsControl) >= 0 {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) == 0 || len(parts[len(parts)-1]) > 251 {
		return false
	}
	for _, part := range parts {
		if part == "" || part == "." || strings.HasPrefix(part, ".") || strings.Contains(part, ":") {
			return false
		}
		switch strings.ToLower(filepath.Ext(part)) {
		case ".app", ".bundle", ".framework", ".photoslibrary", ".photolibrary", ".musiclibrary", ".logicx", ".pages", ".key", ".numbers", ".rtfd", ".xcodeproj", ".pkg", ".exe", ".dll", ".msi", ".bat", ".cmd", ".lnk":
			return false
		}
	}
	return true
}

func (d *Disk) checkedCustomDir(root, dir string) (scan.Stamp, error) {
	if !contains(root, dir) || scan.CheckPath(dir) != nil {
		return scan.Stamp{}, staleFiles
	}
	var first scan.Stamp
	for p := dir; ; p = filepath.Dir(p) {
		st, err := scan.Identify(p, true)
		if err != nil {
			return scan.Stamp{}, staleFiles
		}
		if first.Volume == 0 {
			first = st
		} else if st.Volume != first.Volume {
			return scan.Stamp{}, staleFiles
		}
		if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil || !os.IsNotExist(err) {
			return scan.Stamp{}, gitCacheProtected
		}
		if p == root {
			return first, nil
		}
		if filepath.Dir(p) == p {
			return scan.Stamp{}, staleFiles
		}
	}
}

func (d *Disk) customDuplicateFile(path string, roots []string) (cacheTicket, string, error) {
	if isRestrictedDuplicatePath(d.home, path) {
		return cacheTicket{}, "", staleFiles
	}
	var matchedRoot string
	for _, r := range roots {
		if contains(r, path) {
			matchedRoot = r
			break
		}
	}
	if matchedRoot == "" {
		return cacheTicket{}, "", staleFiles
	}
	rel, err := filepath.Rel(matchedRoot, path)
	if err != nil || !safeRelativeDuplicatePath(rel) {
		return cacheTicket{}, "", staleFiles
	}
	parent, err := d.checkedCustomDir(matchedRoot, filepath.Dir(path))
	if err != nil {
		return cacheTicket{}, "", staleFiles
	}
	if err := scan.CheckPath(path); err != nil {
		return cacheTicket{}, "", staleFiles
	}
	st, err := scan.Identify(path, false)
	if err != nil || parent.Volume != st.Volume {
		return cacheTicket{}, "", staleFiles
	}
	return cacheTicket{
		source: "duplicate",
		record: recoveryRecord{File: st, Parent: parent},
		row:    FileRow{Path: path, ModifiedAt: st.Modified / 1e6, Bytes: st.Allocated, Kind: "重复文件"},
	}, matchedRoot, nil
}

func (d *Disk) DuplicateFiles(ctx context.Context, minimum int) (scan.DuplicateReport, error) {
	if minimum < 1 || minimum > 1<<30 {
		return scan.DuplicateReport{}, errors.New("最低大小必须为 1 到 1073741824 MiB")
	}
	return d.duplicateFiles(ctx, int64(minimum)<<20, false)
}

func (d *Disk) DuplicateFilesNative(ctx context.Context, minBytes int64) (scan.DuplicateReport, error) {
	return d.duplicateFiles(ctx, minBytes, true)
}

func (d *Disk) duplicateFiles(ctx context.Context, minBytes int64, allowCustom bool) (scan.DuplicateReport, error) {
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	s.copies = nil
	s.generation++
	roots := d.duplicateFoldersLocked()
	if len(roots) == 0 {
		return scan.DuplicateReport{}, errors.New("请先选择查重目录")
	}
	rules, err := d.Exclusions()
	if err != nil {
		return scan.DuplicateReport{}, err
	}
	r, err := scan.DuplicatesMinBytes(ctx, roots, minBytes, rules...)
	if err != nil {
		return scan.DuplicateReport{}, err
	}
	protected := d.protectedChecker()
	tickets := map[string]copyTicket{}
	for i, g := range r.Groups {
		// A truncated group has no complete review surface.
		if g.Count != len(g.Copies) {
			continue
		}
		var eligible []scan.Copy
		type match struct {
			index       int
			ticket      cacheTicket
			recoverable bool
			root        string
		}
		var matches []match
		for j, c := range g.Copies {
			if err := ctx.Err(); err != nil {
				return scan.DuplicateReport{}, err
			}
			if protected != nil && protected(c.Path) {
				continue
			}
			t, err := d.personalFile(c.Path)
			recoverable := true
			root := ""
			if err != nil || !c.Matches(t.record.File) {
				if !allowCustom {
					continue
				}
				t, root, err = d.customDuplicateFile(c.Path, roots)
				if err != nil || !c.Matches(t.record.File) {
					continue
				}
				recoverable = false
			}
			t.source = "duplicate"
			t.row.Kind = "重复文件"
			eligible = append(eligible, c)
			matches = append(matches, match{j, t, recoverable, root})
		}
		if len(eligible) < 2 {
			continue
		}
		preferred := matches[scan.Preferred(eligible)].index
		for j := range g.Copies {
			g.Copies[j].Recommended = j == preferred
		}
		for _, m := range matches {
			c := &g.Copies[m.index]
			c.ID = fmt.Sprintf("copy-%d-%d", s.generation, len(tickets))
			c.TrashOnly = !m.recoverable
			tickets[c.ID] = copyTicket{file: m.ticket, digest: g.Digest, group: i, recoverable: m.recoverable, root: m.root}
			r.ReadOnly = false
		}
	}
	if err := ctx.Err(); err != nil {
		return scan.DuplicateReport{}, err
	}
	s.copies = tickets
	return r, nil
}

// Caller holds d.files.mu.
func (d *Disk) validateCopyPicksLocked(picks []CopySelection, requireRecoverable bool) ([]copyTicket, []copyTicket, error) {
	s := &d.files
	if len(picks) == 0 || len(picks) > maxFiles {
		return nil, nil, staleFiles
	}
	seen := map[string]bool{}
	chosen := map[int]string{}
	var sources []copyTicket
	var keepers []copyTicket
	for _, pick := range picks {
		a, ok := s.copies[pick.ID]
		b, found := s.copies[pick.Keep]
		if !ok || !found || seen[pick.ID] || pick.ID == pick.Keep || a.group != b.group || a.digest != b.digest || a.file.record.File.Inode == b.file.record.File.Inode {
			return nil, nil, staleFiles
		}
		if requireRecoverable && !a.recoverable {
			return nil, nil, staleFiles
		}
		if prev, ok := chosen[a.group]; ok && prev != pick.Keep {
			return nil, nil, staleFiles
		}
		seen[pick.ID] = true
		chosen[a.group] = pick.Keep
		sources = append(sources, a)
		keepers = append(keepers, b)
	}
	return sources, keepers, nil
}

// The webview supplies only ephemeral IDs. Require one consistent, distinct
// keeper per group and reject the whole selection before confirmation if stale.
func (d *Disk) StoreDuplicates(ctx context.Context, picks []CopySelection) (FileOutcome, error) {
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	sources, keepers, err := d.validateCopyPicksLocked(picks, true)
	if err != nil {
		return FileOutcome{}, err
	}
	files := make([]cacheTicket, len(sources))
	for i, src := range sources {
		files[i] = src.file
	}
	return d.applyBatch(ctx, "duplicate", files, keepers)
}

func confirmTrashDuplicates(ctx context.Context, files []FileRow) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("只能在应用内确认")
	}
	var lines []string
	var total int64
	for i, row := range files {
		if i < 6 {
			lines = append(lines, row.Path)
		}
		total += row.Bytes
	}
	if len(files) > 6 {
		lines = append(lines, fmt.Sprintf("另有 %d 个重复副本", len(files)-6))
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个重复副本直接移到系统回收站？", len(files)),
		Detail: strings.Join(lines, "\n") +
			fmt.Sprintf("\n\n共 %.2f MiB。仅移走勾选的副本，保留指定文件。此操作不经过 DiskKite 回收区，清倒系统回收站前可在系统中恢复。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

// TrashDuplicates moves verified duplicate copies directly to the OS Trash.
// Works for both personal folders and safe user-selected custom/external folders.
func (d *Disk) TrashDuplicates(ctx context.Context, picks []CopySelection) (FileOutcome, error) {
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	sources, keepers, err := d.validateCopyPicksLocked(picks, false)
	if err != nil {
		return FileOutcome{}, err
	}
	rows := make([]FileRow, len(sources))
	for i, src := range sources {
		rows[i] = src.file.row
	}
	var ok bool
	if s.confirm != nil {
		ok, err = s.confirm(ctx, "duplicate-trash", rows)
	} else {
		ok, err = confirmTrashDuplicates(ctx, rows)
	}
	if err != nil {
		return FileOutcome{}, err
	}
	if !ok {
		return FileOutcome{Cancelled: true}, nil
	}
	s.copies = nil
	if !d.moving.CompareAndSwap(false, true) {
		return FileOutcome{}, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)

	busy, err := busyFiles(ctx)
	if err != nil {
		return FileOutcome{}, err
	}
	protected := d.protectedChecker()
	recycle := s.recycle
	if recycle == nil {
		recycle = mygo.Shell.TrashItem
	}
	var result FileOutcome
	for i, src := range sources {
		if ctx.Err() != nil {
			result.Warning = "操作已中止，已完成的项目保留当前状态。"
			break
		}
		if protected != nil && protected(src.file.row.Path) {
			if result.Warning == "" {
				result.Warning = "包含受永久保护的路径，已跳过。"
			}
			continue
		}
		if !d.verifyCopyPair(ctx, src, keepers[i], busy) {
			if result.Warning == "" {
				result.Warning = "保留文件或副本已变化、正在使用或无法核实，已跳过。"
			}
			continue
		}
		if err := recycle(src.file.row.Path); err != nil {
			if result.Warning == "" {
				result.Warning = err.Error()
			}
			continue
		}
		result.Completed++
		result.Bytes += src.file.row.Bytes
	}
	result.Skipped = len(sources) - result.Completed
	if result.Completed > 0 {
		d.recordLedger("duplicates", "trash", result.Completed, result.Bytes, fmt.Sprintf("移至系统回收站 %d 个重复副本", result.Completed))
	}
	return result, nil
}

func (d *Disk) verifyCopyTicket(t copyTicket) bool {
	if t.recoverable {
		current, err := d.personalFile(t.file.row.Path)
		return err == nil && current.record == t.file.record
	}
	if t.root == "" {
		return false
	}
	current, _, err := d.customDuplicateFile(t.file.row.Path, []string{t.root})
	return err == nil && current.record == t.file.record
}

func (d *Disk) verifyCopyPair(ctx context.Context, source copyTicket, keeper copyTicket, busy func(string) bool) bool {
	for _, t := range []copyTicket{source, keeper} {
		if !d.verifyCopyTicket(t) || busy(t.file.row.Path) || !scan.VerifyDigest(ctx, t.file.row.Path, t.file.record.File, keeper.digest) {
			return false
		}
	}
	return ctx.Err() == nil && d.verifyCopyTicket(source) && d.verifyCopyTicket(keeper)
}

func (d *Disk) verifyPair(ctx context.Context, source cacheTicket, keeper copyTicket, busy func(string) bool) bool {
	return d.verifyCopyPair(ctx, copyTicket{file: source, digest: keeper.digest, recoverable: true}, keeper, busy)
}
