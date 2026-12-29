package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

type containerState struct {
	mu      sync.Mutex
	tickets map[string]containerTicket
	confirm func(context.Context, []ContainerItem) (bool, error)
}

type containerTicket struct {
	item   ContainerItem
	socket string
	refID  string
	pins   []projectPin
}

type ContainerEngine struct {
	Name   string `json:"name"`
	Socket string `json:"socket"`
}

type ContainerItem struct {
	Level      string   `json:"level"`
	Tags       []string `json:"tags,omitempty"`
	ID         string   `json:"id,omitempty"`
	Engine     string   `json:"engine"`
	Kind       string   `json:"kind"` // "build-cache", "container", "image"
	Name       string   `json:"name"`
	Detail     string   `json:"detail"`
	Bytes      int64    `json:"bytes"`
	ModifiedAt int64    `json:"modifiedAt"`
	Eligible   bool     `json:"eligible"`
	Reason     string   `json:"reason"`
}

type ContainerReport struct {
	SharedBytes   int64             `json:"sharedBytes,omitempty"`
	CheckupBytes  int64             `json:"checkupBytes"`
	ReadOnly      bool              `json:"readOnly"`
	Engines       []ContainerEngine `json:"engines"`
	Items         []ContainerItem   `json:"items"`
	Bytes         int64             `json:"bytes"`
	EligibleBytes int64             `json:"eligibleBytes"`
	Warnings      int               `json:"warnings"`
}

type ContainerOutcome struct {
	Cancelled bool      `json:"cancelled"`
	Results   []Outcome `json:"results"`
	Reclaimed int64     `json:"reclaimed"`
}

func (d *Disk) Containers(ctx context.Context) (ContainerReport, error) {
	s := &d.containers
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	report, tickets, err := scanContainers(d.inspectionContext(ctx), d.home)
	if err != nil {
		return ContainerReport{}, err
	}
	s.tickets = map[string]containerTicket{}
	for i, t := range tickets {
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

func previewDialogLines(lines []string, limit int) string {
	if len(lines) <= limit {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[:limit], "\n") + fmt.Sprintf("\n… 以及另外 %d 项", len(lines)-limit)
}

func confirmContainers(ctx context.Context, items []ContainerItem) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	for _, item := range items {
		kindName := map[string]string{"build-cache": "构建缓存", "container": "已停止容器", "image": "未使用镜像"}[item.Kind]
		lines = append(lines, fmt.Sprintf("[%s] %s · %s", item.Engine, kindName, item.Name))
		total += item.Bytes
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  parent,
		Title:   "DiskKite",
		Type:    mygo.MessageWarning,
		Message: fmt.Sprintf("由容器引擎直接清理 %d 项资源？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n预计可回收 %.1f MiB。操作由本机容器引擎直接执行，不经过回收站。运行中的容器与数据卷保持不变，虚拟磁盘释放可能有延迟。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "确认清理"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) CleanContainers(ctx context.Context, ids []string) (ContainerOutcome, error) {
	s := &d.containers
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ContainerOutcome
	if len(ids) == 0 || len(ids) > 200 {
		return out, errors.New("请勾选 1 至 200 项容器资源")
	}
	seen := map[string]bool{}
	var chosen []containerTicket
	var display []ContainerItem
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.item)
	}
	confirm := s.confirm
	if confirm == nil {
		confirm = confirmContainers
	}
	ok, err := confirm(ctx, display)
	if err != nil {
		return out, err
	}
	if !ok {
		return ContainerOutcome{Cancelled: true}, nil
	}
	s.tickets = nil
	if !d.moving.CompareAndSwap(false, true) {
		return out, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	out.Results = make([]Outcome, 0, len(chosen))
	var pins []projectPin
	for _, t := range chosen {
		if t.item.Kind == "image" {
			pins, _ = projectPins(ctx, d.home, d.projects.root.current())
			break
		}
	}
	for _, ticket := range chosen {
		if ctx.Err() != nil {
			out.Results = append(out.Results, Outcome{Name: ticket.item.Name, Detail: "操作已中断", Incomplete: true})
			continue
		}
		ticket.pins = pins
		reclaimed, detail, incomplete := executeContainerClean(ctx, ticket)
		out.Reclaimed += reclaimed
		out.Results = append(out.Results, Outcome{Name: ticket.item.Engine + " · " + ticket.item.Name, Detail: detail, Incomplete: incomplete})
	}
	if out.Reclaimed > 0 || len(out.Results) > 0 {
		d.recordLedger("docker", "docker", len(out.Results), out.Reclaimed, fmt.Sprintf("清理 %d 项容器/镜像/缓存", len(out.Results)))
	}
	return out, nil
}
