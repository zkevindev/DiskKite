package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type installerState struct {
	mu      sync.Mutex
	visible map[string]bool
	tickets map[string]installerTicket
	confirm func(context.Context, []InstallerItem) (bool, error)
	trash   func(string) error
}

type installerTicket struct {
	item  InstallerItem
	stamp scan.Stamp
}

type InstallerItem struct {
	Level      string `json:"level"`
	ID         string `json:"id,omitempty"`
	Name       string `json:"name"`
	Ext        string `json:"ext"`
	Source     string `json:"source"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	Eligible   bool   `json:"eligible"`
	Reason     string `json:"reason"`
}

type InstallerReport struct {
	ReadOnly      bool            `json:"readOnly"`
	Items         []InstallerItem `json:"items"`
	Bytes         int64           `json:"bytes"`
	EligibleBytes int64           `json:"eligibleBytes"`
	Warnings      int             `json:"warnings"`
}

var installerExts = map[string]bool{
	".dmg":      true,
	".pkg":      true,
	".mpkg":     true,
	".iso":      true,
	".xip":      true,
	".exe":      true,
	".msi":      true,
	".appimage": true,
	".deb":      true,
	".rpm":      true,
}

func mountedImagePaths(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	if runtime.GOOS != "darwin" {
		return out
	}
	raw, err := exec.CommandContext(ctx, "/usr/bin/hdiutil", "info").Output()
	if err != nil {
		return nil
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "image-path") {
			_, rhs, ok := strings.Cut(line, ":")
			if ok {
				p := filepath.Clean(strings.TrimSpace(rhs))
				out[p] = true
				if resolved, err := filepath.EvalSymlinks(p); err == nil {
					out[filepath.Clean(resolved)] = true
				}
			}
		}
	}
	return out
}

func scanInstallers(ctx context.Context, home string, protected func(string) bool) (InstallerReport, []installerTicket, error) {
	if err := ctx.Err(); err != nil {
		return InstallerReport{}, nil, err
	}
	mounted := mountedImagePaths(ctx)
	roots := []struct{ label, path string }{
		{"下载", filepath.Join(home, "Downloads")},
		{"桌面", filepath.Join(home, "Desktop")},
		{"文稿", filepath.Join(home, "Documents")},
	}
	var tickets []installerTicket
	warnings := 0

	inspectFile := func(source, full string) {
		ext := strings.ToLower(filepath.Ext(full))
		if !installerExts[ext] {
			return
		}
		st, err := os.Lstat(full)
		if err != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 || st.Size() <= 0 {
			return
		}
		if scan.CheckPath(full) != nil {
			warnings++
			return
		}
		stamp, err := scan.Identify(full, false)
		if err != nil {
			warnings++
			return
		}
		eligible := true
		reason := "遗留安装包 · 核对后可移入回收站"
		cleanFull := filepath.Clean(full)
		resolvedFull := cleanFull
		if r, err := filepath.EvalSymlinks(cleanFull); err == nil {
			resolvedFull = filepath.Clean(r)
		}
		if mounted == nil && (ext == ".dmg" || ext == ".iso") {
			eligible = false
			reason = "无法核实挂载状态"
		} else if mounted[cleanFull] || mounted[resolvedFull] {
			eligible = false
			reason = "镜像当前已挂载（请先推出）"
		} else if protected != nil && protected(full) {
			eligible = false
			reason = "已加入永久保护"
		}
		tickets = append(tickets, installerTicket{
			item: InstallerItem{
				Name:       filepath.Base(full),
				Ext:        strings.TrimPrefix(ext, "."),
				Source:     source,
				Path:       full,
				Bytes:      st.Size(),
				ModifiedAt: st.ModTime().UnixMilli(),
				Eligible:   eligible,
				Reason:     reason,
			},
			stamp: stamp,
		})
	}

	for _, r := range roots {
		if ctx.Err() != nil {
			return InstallerReport{}, nil, ctx.Err()
		}
		if st, err := os.Lstat(r.path); err != nil || !st.IsDir() || scan.CheckPath(r.path) != nil {
			continue
		}
		entries, err := os.ReadDir(r.path)
		if err != nil {
			warnings++
			continue
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return InstallerReport{}, nil, ctx.Err()
			}
			if e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			full := filepath.Join(r.path, e.Name())
			if !e.IsDir() {
				inspectFile(r.label, full)
				continue
			}
			// Scan one level deeper for installer subfolders (e.g. Downloads/Apps/*.dmg)
			if subEntries, err := os.ReadDir(full); err == nil && scan.CheckPath(full) == nil {
				for _, se := range subEntries {
					if se.IsDir() || se.Type()&os.ModeSymlink != 0 || strings.HasPrefix(se.Name(), ".") {
						continue
					}
					inspectFile(r.label+"/"+e.Name(), filepath.Join(full, se.Name()))
				}
			}
		}
	}

	state := newInspection(ctx)
	ctx = withBundleIndex(ctx, home)

	for j := range tickets {
		if ctx.Err() != nil {
			return InstallerReport{}, nil, ctx.Err()
		}
		i := &tickets[j].item

		grade := installerGrade(ctx, home, i)
		i.Level = state.assess(i.Path, &i.Eligible, &i.Reason, grade)
	}
	if ctx.Err() != nil {
		return InstallerReport{}, nil, ctx.Err()
	}
	sort.SliceStable(tickets, func(i, j int) bool {
		if tickets[i].item.Eligible != tickets[j].item.Eligible {
			return tickets[i].item.Eligible
		}
		return tickets[i].item.Bytes > tickets[j].item.Bytes
	})
	report := InstallerReport{ReadOnly: true, Items: make([]InstallerItem, 0, len(tickets)), Warnings: warnings}
	for _, t := range tickets {
		report.Items = append(report.Items, t.item)
		report.Bytes += t.item.Bytes
		if t.item.Eligible {
			report.EligibleBytes += t.item.Bytes
		}
	}
	return report, tickets, nil
}

func (d *Disk) Installers(ctx context.Context) (InstallerReport, error) {
	s := &d.installers
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	report, tickets, err := scanInstallers(ctx, d.home, d.protectedChecker())
	if err != nil {
		return InstallerReport{}, err
	}
	s.visible = map[string]bool{}
	s.tickets = map[string]installerTicket{}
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

func confirmInstallers(ctx context.Context, items []InstallerItem) (bool, error) {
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
		Message: fmt.Sprintf("将 %d 个遗留安装包移到系统回收站？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n共 %.1f MiB。移到系统回收站后清倒前可恢复。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) TrashInstallers(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.installers
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 200 {
		return out, errors.New("请勾选 1 至 200 个遗留安装包")
	}
	seen := map[string]bool{}
	var chosen []installerTicket
	var display []InstallerItem
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.item)
	}
	if !isPresetApproved(ctx) {
		confirm := s.confirm
		if confirm == nil {
			confirm = confirmInstallers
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
	mounted := mountedImagePaths(ctx)
	protected := d.protectedChecker()
	trash := s.trash
	if trash == nil {
		trash = mygo.Shell.TrashItem
	}
	out.Moved = []string{}
	out.Skipped = []string{}
	ctx = withBundleIndex(ctx, d.home)
	for _, ticket := range chosen {
		p := ticket.item.Path
		cleanP := filepath.Clean(p)
		if ctx.Err() != nil || !contains(d.home, p) || scan.CheckPath(p) != nil || mounted == nil || mounted[cleanP] || (protected != nil && protected(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		stamp, err := scan.Identify(p, false)
		if err != nil || stamp != ticket.stamp || (busy != nil && busy(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		if ticket.item.Level == recommended && (installerGrade(ctx, d.home, &ticket.item) != recommended || !ticket.item.Eligible || ctx.Err() != nil) {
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
		d.recordLedger("installers", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 个遗留安装包", len(out.Moved)))
	}
	return out, nil
}
