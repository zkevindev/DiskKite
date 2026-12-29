package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type archiveState struct {
	mu      sync.Mutex
	visible map[string]bool
	tickets map[string]archiveTicket
	confirm func(context.Context, []ArchiveItem) (bool, error)
	trash   func(string) error
}

type archiveTicket struct {
	verified bool
	folder   string
	item     ArchiveItem
	stamp    scan.Stamp
}

type ArchiveItem struct {
	Level      string `json:"level"`
	ID         string `json:"id,omitempty"`
	Kind       string `json:"kind"` // "archive" or "vm"
	Name       string `json:"name"`
	Detail     string `json:"detail,omitempty"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	Eligible   bool   `json:"eligible"`
	Reason     string `json:"reason"`
	Command    string `json:"command,omitempty"`
}

type ArchiveReport struct {
	ReadOnly      bool          `json:"readOnly"`
	Items         []ArchiveItem `json:"items"`
	Bytes         int64         `json:"bytes"`
	EligibleBytes int64         `json:"eligibleBytes"`
	Warnings      int           `json:"warnings"`
}

var archiveSuffixes = []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst", ".tgz", ".zip", ".7z", ".rar"}
var vmDiskExts = map[string]bool{".vmdk": true, ".qcow2": true, ".vhdx": true, ".vdi": true, ".hdd": true}

func archiveStem(name string) (string, string, bool) {
	lower := strings.ToLower(name)
	for _, suf := range archiveSuffixes {
		if strings.HasSuffix(lower, suf) && len(name) > len(suf) {
			return name[:len(name)-len(suf)], suf, true
		}
	}
	return "", "", false
}

func scanArchivesAndVMs(ctx context.Context, home string, protected func(string) bool) (ArchiveReport, []archiveTicket, error) {
	if err := ctx.Err(); err != nil {
		return ArchiveReport{}, nil, err
	}
	var tickets []archiveTicket
	seen := map[string]bool{}
	warnings := 0
	const minArchiveBytes = 5 << 20 // 5 MiB

	checkDir := func(dir, sourceLabel string) {
		entries, err := os.ReadDir(dir)
		if err != nil || scan.CheckPath(dir) != nil {
			return
		}
		dirNames := map[string]string{} // lowercase -> actual name
		for _, e := range entries {
			if e.IsDir() && e.Type()&os.ModeSymlink == 0 && !strings.HasPrefix(e.Name(), ".") {
				dirNames[strings.ToLower(e.Name())] = e.Name()
			}
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return
			}
			if e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			full := filepath.Join(dir, e.Name())
			if seen[full] {
				continue
			}
			extLower := strings.ToLower(filepath.Ext(e.Name()))
			if vmDiskExts[extLower] {
				st, err := os.Lstat(full)
				if err != nil || !st.Mode().IsRegular() || st.Size() < 50<<20 {
					continue
				}
				seen[full] = true
				stamp, err := scan.Identify(full, false)
				if err != nil {
					continue
				}
				tickets = append(tickets, archiveTicket{
					item: ArchiveItem{
						Kind:       "vm",
						Name:       e.Name(),
						Detail:     sourceLabel + " · 虚拟磁盘镜像（只读诊断，请在对应虚拟机软件内压缩或移除）",
						Path:       full,
						Bytes:      st.Size(),
						ModifiedAt: st.ModTime().UnixMilli(),
						Eligible:   false,
						Reason:     "虚拟磁盘镜像（只读保护）",
					},
					stamp: stamp,
				})
				continue
			}
			stem, suf, ok := archiveStem(e.Name())
			if !ok {
				continue
			}
			matchedDir, hasSibling := dirNames[strings.ToLower(stem)]
			if !hasSibling {
				continue
			}
			st, err := os.Lstat(full)
			if err != nil || !st.Mode().IsRegular() || st.Size() < minArchiveBytes {
				continue
			}
			if scan.CheckPath(full) != nil {
				warnings++
				continue
			}
			stamp, err := scan.Identify(full, false)
			if err != nil {
				warnings++
				continue
			}
			seen[full] = true
			eligible := true
			reason := "存在同名解压目录 · 可核对移入回收站"
			if protected != nil && protected(full) {
				eligible = false
				reason = "已加入永久保护"
			}
			tickets = append(tickets, archiveTicket{
				folder: filepath.Join(dir, matchedDir),
				item: ArchiveItem{
					Kind:       "archive",
					Name:       e.Name(),
					Detail:     fmt.Sprintf("%s · 同级已有解压目录 %s/（%s）", sourceLabel, matchedDir, suf),
					Path:       full,
					Bytes:      st.Size(),
					ModifiedAt: st.ModTime().UnixMilli(),
					Eligible:   eligible,
					Reason:     reason,
				},
				stamp: stamp,
			})
		}
	}

	roots := []struct{ label, path string }{
		{"下载", filepath.Join(home, "Downloads")},
		{"桌面", filepath.Join(home, "Desktop")},
		{"文稿", filepath.Join(home, "Documents")},
	}
	for _, r := range roots {
		if ctx.Err() != nil {
			return ArchiveReport{}, nil, ctx.Err()
		}
		if st, err := os.Lstat(r.path); err != nil || !st.IsDir() || scan.CheckPath(r.path) != nil {
			continue
		}
		checkDir(r.path, r.label)
		if entries, err := os.ReadDir(r.path); err == nil {
			for _, e := range entries {
				if e.IsDir() && e.Type()&os.ModeSymlink == 0 && !strings.HasPrefix(e.Name(), ".") {
					checkDir(filepath.Join(r.path, e.Name()), r.label+"/"+e.Name())
				}
			}
		}
	}

	// Known VM disk directories (read-only diagnostics)
	vmDirs := []struct{ label, path, cmd string }{
		{"Parallels", filepath.Join(home, "Parallels"), ""},
		{"VMware", filepath.Join(home, "Virtual Machines.localized"), ""},
		{"VirtualBox", filepath.Join(home, "VirtualBox VMs"), ""},
	}
	if runtime.GOOS == "darwin" && checkFullDiskAccess(home) == "granted" {
		vmDirs = append(vmDirs,
			struct{ label, path, cmd string }{"UTM", filepath.Join(home, "Library/Containers/com.utmapp.UTM/Data/Documents"), ""},
			struct{ label, path, cmd string }{"OrbStack", filepath.Join(home, "Library/Group Containers/HUAQ24HBR6.dev.orbstack/data"), "orbctl"},
		)
	}
	if runtime.GOOS == "windows" {
		vmDirs = append(vmDirs, struct{ label, path, cmd string }{
			"WSL2", filepath.Join(home, "AppData/Local/Packages"), "wsl --shutdown && Optimize-VHD -Mode Full",
		})
	}
	for _, vm := range vmDirs {
		if ctx.Err() != nil {
			break
		}
		if st, err := os.Lstat(vm.path); err != nil || !st.IsDir() || scan.CheckPath(vm.path) != nil {
			continue
		}
		entries, err := os.ReadDir(vm.path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				break
			}
			full := filepath.Join(vm.path, e.Name())
			if seen[full] || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if !e.IsDir() && (vmDiskExts[ext] || e.Name() == "data.img") {
				st, err := os.Lstat(full)
				if err != nil || !st.Mode().IsRegular() || st.Size() < 100<<20 {
					continue
				}
				seen[full] = true
				stamp, _ := scan.Identify(full, false)
				tickets = append(tickets, archiveTicket{
					item: ArchiveItem{
						Kind:       "vm",
						Name:       vm.label + " · " + e.Name(),
						Detail:     "虚拟机/容器磁盘镜像（只读诊断）",
						Path:       full,
						Bytes:      st.Size(),
						ModifiedAt: st.ModTime().UnixMilli(),
						Eligible:   false,
						Reason:     "虚拟磁盘镜像（只读保护）",
						Command:    vm.cmd,
					},
					stamp: stamp,
				})
			} else if e.IsDir() && (ext == ".pvm" || ext == ".vmwarevm" || ext == ".utm") {
				res, err := scan.Tree(ctx, full, nil)
				if err != nil || res.Bytes < 100<<20 {
					continue
				}
				seen[full] = true
				stamp, _ := scan.Identify(full, true)
				tickets = append(tickets, archiveTicket{
					item: ArchiveItem{
						Kind:       "vm",
						Name:       vm.label + " · " + e.Name(),
						Detail:     "虚拟机整机包（只读诊断，请在虚拟机应用内管理）",
						Path:       full,
						Bytes:      res.Bytes,
						ModifiedAt: max(res.LatestModifiedAt, res.ModifiedAt),
						Eligible:   false,
						Reason:     "虚拟机包（只读保护）",
						Command:    vm.cmd,
					},
					stamp: stamp,
				})
			}
		}
	}

	state := newInspection(ctx)

	for j := range tickets {
		if ctx.Err() != nil {
			return ArchiveReport{}, nil, ctx.Err()
		}
		i := &tickets[j].item

		grade := archiveGrade(ctx, &tickets[j])
		i.Level = state.assess(i.Path, &i.Eligible, &i.Reason, grade)
	}
	if ctx.Err() != nil {
		return ArchiveReport{}, nil, ctx.Err()
	}
	sort.SliceStable(tickets, func(i, j int) bool {
		if tickets[i].item.Eligible != tickets[j].item.Eligible {
			return tickets[i].item.Eligible
		}
		return tickets[i].item.Bytes > tickets[j].item.Bytes
	})
	report := ArchiveReport{ReadOnly: true, Items: make([]ArchiveItem, 0, len(tickets)), Warnings: warnings}
	for _, t := range tickets {
		report.Items = append(report.Items, t.item)
		report.Bytes += t.item.Bytes
		if t.item.Eligible {
			report.EligibleBytes += t.item.Bytes
		}
	}
	return report, tickets, nil
}

func (d *Disk) ArchivesAndVMs(ctx context.Context) (ArchiveReport, error) {
	s := &d.archives
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	report, tickets, err := scanArchivesAndVMs(ctx, d.home, d.protectedChecker())
	if err != nil {
		return ArchiveReport{}, err
	}
	s.visible = map[string]bool{}
	s.tickets = map[string]archiveTicket{}
	for i, t := range tickets {
		s.visible[t.item.Path] = true
		if t.item.Eligible {
			id := rand.Text()
			t.item.ID = id
			s.tickets[id] = t
			report.Items[i].ID = id
			report.ReadOnly = false
		}
	}
	return report, nil
}

func confirmArchives(ctx context.Context, items []ArchiveItem) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	for _, item := range items {
		lines = append(lines, fmt.Sprintf("%s (%s)", item.Name, item.Path))
		total += item.Bytes
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个已解压的压缩包移到系统回收站？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n共 %.1f MiB。对应的解压目录保持不动；压缩包移到系统回收站后清倒前可恢复。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) TrashArchives(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.archives
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 200 {
		return out, errors.New("请勾选 1 至 200 个压缩包")
	}
	seen := map[string]bool{}
	var chosen []archiveTicket
	var display []ArchiveItem
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] || ticket.item.Kind != "archive" {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.item)
	}
	if !isPresetApproved(ctx) {
		confirm := s.confirm
		if confirm == nil {
			confirm = confirmArchives
		}
		ok, err := confirm(ctx, display)
		if err != nil {
			return out, err
		}
		if !ok {
			return ProjectResult{Cancelled: true}, nil
		}
	}
	s.tickets = nil
	if !d.moving.CompareAndSwap(false, true) {
		return out, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	busy, err := busyFiles(ctx)
	if err != nil {
		return out, err
	}
	protected := d.protectedChecker()
	trash := s.trash
	if trash == nil {
		trash = mygo.Shell.TrashItem
	}
	out.Moved = []string{}
	out.Skipped = []string{}
	for _, ticket := range chosen {
		p := ticket.item.Path
		if ctx.Err() != nil || !contains(d.home, p) || scan.CheckPath(p) != nil || (protected != nil && protected(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		stamp, err := scan.Identify(p, false)
		if err != nil || stamp != ticket.stamp || (busy != nil && busy(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		grade := archiveGrade(ctx, &ticket)
		if !ticket.item.Eligible || ctx.Err() != nil || ticket.item.Level == recommended && grade != recommended {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		if trash(p) != nil {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		out.Moved = append(out.Moved, p)
		out.Bytes += ticket.item.Bytes
	}
	if len(out.Moved) > 0 {
		d.recordLedger("archives", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 个已解压压缩包", len(out.Moved)))
	}
	return out, nil
}
