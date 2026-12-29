package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type residueSource struct {
	root, kind string
	missing    func(string) (bool, error)
}

type residualState struct {
	// Session-only hints survive an exit and port refresh. Never grant cleanup.
	apps    sync.Map // app name -> last mapped executable
	mu      sync.Mutex
	visible map[string]bool
	tickets map[string]residualTicket
	confirm func(context.Context, []FileRow) (bool, error)
	trash   func(string) error
}

type residualTicket struct {
	row   FileRow
	stamp scan.Stamp
}

func (d *Disk) Residuals(ctx context.Context) (FileReport, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	sources, warnings, err := d.residueSources(ctx)
	if err != nil {
		return FileReport{}, err
	}
	r, err := residuals(ctx, sources, time.Now().Add(-30*24*time.Hour).UnixMilli())
	r.Warnings += warnings
	if err == nil {
		err = d.appendLinkedResidues(ctx, &r)
	}
	return r, err
}

// ReviewResiduals runs Residuals and issues single-use tickets for directories
// that pass identity and containment checks, enabling guarded Trash removal.
func (d *Disk) ReviewResiduals(ctx context.Context) (FileReport, error) {
	s := &d.residuals
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	r, err := d.Residuals(ctx)
	if err != nil {
		return FileReport{}, err
	}
	s.visible = map[string]bool{}
	s.tickets = map[string]residualTicket{}
	protected := d.protectedChecker()
	for i, item := range r.Items {
		s.visible[item.Path] = true
		if item.Level == keep {
			continue
		}
		if !contains(d.home, item.Path) || scan.CheckPath(item.Path) != nil || hasGitDir(item.Path) || (protected != nil && protected(item.Path)) {
			continue
		}
		stamp, err := scan.Identify(item.Path, true)
		if err != nil {
			continue
		}
		id := rand.Text()
		item.ID = id
		r.Items[i].ID = id
		s.tickets[id] = residualTicket{row: item, stamp: stamp}
		r.ReadOnly = false
	}
	return r, nil
}

func confirmResiduals(ctx context.Context, items []FileRow) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	for _, item := range items {
		lines = append(lines, fmt.Sprintf("%s · %s", item.Kind, item.Path))
		total += item.Bytes
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  parent,
		Title:   "DiskKite",
		Type:    mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个疑似残留目录移到系统回收站？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n共 %.1f MiB。请再次确认对应应用已卸载且目录内不含个人数据。移到系统回收站后清倒前可恢复。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) TrashResiduals(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.residuals
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 100 {
		return out, errors.New("请勾选 1 至 100 个疑似残留目录")
	}
	seen := map[string]bool{}
	var chosen []residualTicket
	var display []FileRow
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.row)
	}
	if !isPresetApproved(ctx) {
		confirm := s.confirm
		if confirm == nil {
			confirm = confirmResiduals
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

	// Re-verify against a fresh residual scan so newly installed or recently
	// touched directories are never moved.
	fresh, err := d.Residuals(ctx)
	if err != nil {
		return out, err
	}
	stillMissing := map[string]FileRow{}
	for _, item := range fresh.Items {
		if item.Level != keep {
			stillMissing[item.Path] = item
		}
	}
	busy, err := busyFiles(ctx)
	if err != nil {
		return out, err
	}
	trash := s.trash
	if trash == nil {
		trash = mygo.Shell.TrashItem
	}
	protected := d.protectedChecker()
	out.Moved = []string{}
	out.Skipped = []string{}
	for _, ticket := range chosen {
		p := ticket.row.Path
		current, ok := stillMissing[p]
		if !ok || current.ModifiedAt != ticket.row.ModifiedAt || ctx.Err() != nil || !contains(d.home, p) || scan.CheckPath(p) != nil || hasGitDir(p) || (protected != nil && protected(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		stamp, err := scan.Identify(p, true)
		if err != nil || stamp != ticket.stamp {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		if busy != nil {
			inUse := runtime.GOOS == "darwin" && busy(p)
			res, treeErr := scan.Tree(ctx, p, func(rel string, _ int64, _ int64, _ fs.FileMode) {
				if !inUse && busy(filepath.Join(p, filepath.FromSlash(rel))) {
					inUse = true
				}
			})
			if treeErr != nil || res.Warnings != 0 || inUse {
				out.Skipped = append(out.Skipped, p)
				continue
			}
		}
		if trash(p) != nil {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		out.Moved = append(out.Moved, p)
		out.Bytes += ticket.row.Bytes
	}
	if len(out.Moved) > 0 {
		d.recordLedger("residuals", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 个疑似残留目录", len(out.Moved)))
	}
	return out, nil
}

// Missing installation evidence is only a hint. CLI and read-only callers
// never issue cleanup tickets for these directories.
func residuals(ctx context.Context, sources []residueSource, cutoff int64) (FileReport, error) {
	r := FileReport{ReadOnly: true, Items: []FileRow{}}
	for _, src := range sources {
		if err := scan.CheckPath(src.root); err != nil {
			if !os.IsNotExist(err) {
				r.Warnings++
			}
			continue
		}
		entries, err := os.ReadDir(src.root)
		if err != nil {
			r.Warnings++
			continue
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return FileReport{}, err
			}
			if !entry.IsDir() {
				continue
			}
			missing, err := src.missing(entry.Name())
			if err != nil {
				r.Warnings++
				continue
			}
			if !missing {
				continue
			}
			path := filepath.Join(src.root, entry.Name())
			tree, err := scan.Tree(ctx, path, nil)
			if err != nil || tree.Warnings > 0 {
				r.Warnings++
				continue
			}
			if tree.LatestModifiedAt <= 0 || tree.LatestModifiedAt > cutoff || tree.Bytes <= 0 || len(tree.Items) == 0 {
				continue
			}
			r.Items = append(r.Items, FileRow{Path: path, Kind: src.kind, Bytes: tree.Bytes, ModifiedAt: tree.LatestModifiedAt})
			r.Bytes += tree.Bytes
		}
	}
	if err := ctx.Err(); err != nil {
		return FileReport{}, err
	}
	sort.SliceStable(r.Items, func(i, j int) bool { return r.Items[i].Bytes > r.Items[j].Bytes })
	r.Count = len(r.Items)
	return r, nil
}
