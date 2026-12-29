package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type xcodeState struct {
	mu      sync.Mutex
	days    int
	visible map[string]bool
	tickets map[string]xcodeTicket
	confirm func(context.Context, []XcodeItem) (bool, error)
	trash   func(string) error
}

type xcodeTicket struct {
	item  XcodeItem
	stamp scan.Stamp
}

type XcodeItem struct {
	Level      string `json:"level"`
	ID         string `json:"id,omitempty"`
	Category   string `json:"category"`
	Name       string `json:"name"`
	Detail     string `json:"detail,omitempty"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	Eligible   bool   `json:"eligible"`
	Reason     string `json:"reason"`
}

type XcodeReport struct {
	ReadOnly      bool        `json:"readOnly"`
	Days          int         `json:"days"`
	Items         []XcodeItem `json:"items"`
	Bytes         int64       `json:"bytes"`
	EligibleBytes int64       `json:"eligibleBytes"`
	Warnings      int         `json:"warnings"`
}

var xcodeAges = [...]int{0, 30, 90}

func (d *Disk) XcodeStorage(ctx context.Context, days int) (XcodeReport, error) {
	if !slices.Contains(xcodeAges[:], days) {
		return XcodeReport{}, staleFiles
	}
	s := &d.xcode
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	report, tickets, err := scanXcode(d.inspectionContext(ctx), d.home, days)
	if err != nil {
		return XcodeReport{}, err
	}
	s.days = days
	s.visible = map[string]bool{}
	s.tickets = map[string]xcodeTicket{}
	protected := d.protectedChecker()
	report.EligibleBytes = 0
	for i, t := range tickets {
		s.visible[t.item.Path] = true
		if t.item.Eligible && protected != nil && protected(t.item.Path) {
			report.Items[i].Eligible = false
			report.Items[i].Reason = "已加入永久保护"
			continue
		}
		if t.item.Eligible {
			id := rand.Text()
			t.item.ID = id
			s.tickets[id] = t
			report.Items[i].ID = id
			report.EligibleBytes += t.item.Bytes
			report.ReadOnly = false
		}
	}
	return report, nil
}

func confirmXcode(ctx context.Context, items []XcodeItem) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	for _, item := range items {
		lines = append(lines, fmt.Sprintf("%s · %s (%s)", item.Category, item.Name, item.Path))
		total += item.Bytes
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  parent,
		Title:   "DiskKite",
		Type:    mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个 Xcode 开发目录移到废纸篓？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n共 %.1f MiB。移到废纸篓后可恢复，清倒废纸篓后释放空间。请先退出 Xcode 和模拟器，下次构建或调试设备时会重新生成缓存。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到废纸篓"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) TrashXcode(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.xcode
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 100 {
		return out, errors.New("请勾选 1 至 100 个 Xcode 目录")
	}
	seen := map[string]bool{}
	var chosen []xcodeTicket
	var display []XcodeItem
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
			confirm = confirmXcode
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
	trash := s.trash
	if trash == nil {
		trash = mygo.Shell.TrashItem
	}
	protected := d.protectedChecker()
	out.Moved = []string{}
	out.Skipped = []string{}
	for _, ticket := range chosen {
		p := ticket.item.Path
		if ctx.Err() != nil || !contains(d.home, p) || scan.CheckPath(p) != nil || (protected != nil && protected(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		stamp, err := scan.Identify(p, true)
		if err != nil || stamp != ticket.stamp || (busy != nil && busy(p)) || hasGitDir(p) {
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
		d.recordLedger("xcode", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 项 Xcode 开发缓存", len(out.Moved)))
	}
	return out, nil
}
