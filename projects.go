package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type projectState struct {
	mu      sync.Mutex
	root    folderChoice
	days    int
	tickets map[string]scan.ProjectItem
	confirm func(context.Context, []scan.ProjectItem) (bool, error)
	trash   func(string) error
}

func (d *Disk) ChooseProjectFolder() (Location, error) {
	s := &d.projects
	s.mu.Lock()
	defer s.mu.Unlock()
	loc, err := s.root.pickDirectory("选择项目或工作目录")
	if loc.Path != "" {
		s.tickets = nil
	}
	return loc, err
}

func (d *Disk) ProjectFolders(ctx context.Context, days int) (scan.ProjectReport, error) {
	s := &d.projects
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	root := s.root.current()
	if root == "" {
		return scan.ProjectReport{}, errors.New("请先选择项目目录")
	}
	r, err := scan.Projects(ctx, root, days)
	if err != nil {
		return scan.ProjectReport{}, err
	}
	s.days = days
	s.tickets = map[string]scan.ProjectItem{}
	protected := d.protectedChecker()
	r.EligibleBytes = 0
	for i, item := range r.Items {
		if item.Eligible && protected != nil && (protected(item.Path) || protected(item.Project)) {
			r.Items[i].Eligible = false
			r.Items[i].Reason = "已加入永久保护"
			continue
		}
		if item.Eligible {
			id := rand.Text()
			s.tickets[id] = item
			r.Items[i].ID = id
			r.EligibleBytes += item.Bytes
		}
	}
	r.ReadOnly = len(s.tickets) == 0
	return r, nil
}

type ProjectResult struct {
	Cancelled bool     `json:"cancelled"`
	Moved     []string `json:"moved"`
	Skipped   []string `json:"skipped"`
	Bytes     int64    `json:"bytes"`
}

func confirmProjects(ctx context.Context, items []scan.ProjectItem) (bool, error) {
	parent := mygo.CallerWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	for _, item := range items {
		lines = append(lines, item.Path)
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个完整目录移到系统回收站？", len(items)),
		Detail:  strings.Join(lines, "\n") + "\n\n目录中的手动改动也会移走。请先退出构建和开发工具。可能需要重新安装依赖或构建，恢复请使用系统回收站。",
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) TrashProjects(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.projects
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 10 {
		return out, errors.New("请勾选 1 至 10 个项目产物目录")
	}
	seen := map[string]bool{}
	var items []scan.ProjectItem
	for _, id := range ids {
		item, ok := s.tickets[id]
		if !ok || seen[id] || !contains(s.root.current(), item.Path) || filepath.Dir(item.Path) != item.Project {
			return out, staleFiles
		}
		seen[id] = true
		items = append(items, item)
	}
	confirm := s.confirm
	if confirm == nil {
		confirm = confirmProjects
	}
	ok, err := confirm(ctx, items)
	if err != nil {
		return out, err
	}
	if !ok {
		return ProjectResult{Cancelled: true}, nil
	}
	s.tickets = nil
	if !d.moving.CompareAndSwap(false, true) {
		return out, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	// Rescan each selected project once before moving anything. Removing a
	// sibling output changes the parent directory's own modification time.
	current := map[string]scan.ProjectItem{}
	checked := map[string]bool{}
	for _, item := range items {
		if checked[item.Project] {
			continue
		}
		checked[item.Project] = true
		r, err := scan.Projects(ctx, item.Project, s.days)
		if err != nil {
			continue
		}
		for _, row := range r.Items {
			if row.Project == item.Project {
				current[row.Path] = row
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return out, err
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
	for _, item := range items {
		if (protected != nil && (protected(item.Path) || protected(item.Project))) || current[item.Path] != item || item.Recheck(ctx, busy) != nil || ctx.Err() != nil || trash(item.Path) != nil {
			out.Skipped = append(out.Skipped, item.Path)
			continue
		}
		out.Moved = append(out.Moved, item.Path)
		out.Bytes += item.Bytes
	}
	if len(out.Moved) > 0 {
		d.recordLedger("projects", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 个项目依赖与构建产物", len(out.Moved)))
	}
	return out, nil
}
