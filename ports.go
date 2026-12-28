package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/egoist/mygo"
)

type PortRow struct {
	ID            string `json:"id,omitempty"`
	Protocol      string `json:"protocol"`
	Address       string `json:"address"`
	Port          int    `json:"port"`
	PID           int    `json:"pid"`
	Process       string `json:"process"`
	Path          string `json:"path,omitempty"`
	StartedAt     int64  `json:"startedAt"`
	UptimeSeconds int64  `json:"uptimeSeconds"`
	Protected     bool   `json:"protected"`
	owner         portOwner
}

type PortReport struct {
	ReadOnly bool      `json:"readOnly"`
	Items    []PortRow `json:"items"`
}

type portOwner struct {
	pid   int
	path  string
	start int64 // Unix nanoseconds, retained at full resolution for identity checks
	own   bool
}

type portState struct {
	mu      sync.Mutex
	tickets map[string][]PortRow
	confirm func(context.Context, []PortRow) (bool, error)
	scan    func(context.Context) ([]PortRow, error)
	stop    func(portOwner) error
}

var errPortChanged = errors.New("监听端口或进程身份已变化，请刷新后重试")
var errPortRead = errors.New("无法完整读取本机端口，请检查系统权限")

func (o portOwner) allowed() bool {
	if !o.own || o.pid <= 1 || o.pid == os.Getpid() || o.pid == os.Getppid() || o.start <= 0 || !filepath.IsAbs(o.path) || strings.IndexFunc(o.path, unicode.IsControl) >= 0 {
		return false
	}
	switch strings.ToLower(filepath.Base(o.path)) {
	case "diskkite", "diskkite.exe", "launchd", "systemd", "loginwindow", "finder", "dock", "windowserver", "explorer.exe", "winlogon.exe", "csrss.exe", "lsass.exe", "svchost.exe", "services.exe":
		return false
	}
	return true
}

func (r PortRow) uptime(now int64) int64 {
	if r.StartedAt <= 0 {
		return 0
	}
	return max(0, now-r.StartedAt) / 1000
}

func (r PortRow) timing(now int64) (string, string) {
	if r.StartedAt <= 0 {
		return "—", "—"
	}
	seconds := r.uptime(now)
	duration := fmt.Sprintf("%02d:%02d:%02d", seconds/3600%24, seconds/60%60, seconds%60)
	if seconds >= 86400 {
		duration = fmt.Sprintf("%dd %s", seconds/86400, duration)
	}
	return time.UnixMilli(r.StartedAt).Format("2006-01-02 15:04:05"), duration
}

func (r PortRow) endpoint() string {
	return fmt.Sprintf("%s %s", r.Protocol, net.JoinHostPort(r.Address, strconv.Itoa(r.Port)))
}

// Never accept a PID or command line from the web view. Bind the confirmation
// to the complete visible set of listeners of a single process.
func (s *portState) snapshot(ctx context.Context) ([]PortRow, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	scan := s.scan
	if scan == nil {
		scan = localPorts
	}
	items, err := scan(ctx)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		if a.Protocol != b.Protocol {
			return a.Protocol < b.Protocol
		}
		if a.Address != b.Address {
			return a.Address < b.Address
		}
		return a.PID < b.PID
	})
	for i := range items {
		r := &items[i]
		r.ID = ""
		r.UptimeSeconds = 0
		r.StartedAt = max(0, r.owner.start/int64(time.Millisecond))
		r.Path = r.owner.path
		if r.Path != "" {
			r.Process = filepath.Base(r.Path)
		}
		r.Process = strings.Map(func(c rune) rune {
			if unicode.IsControl(c) {
				return -1
			}
			return c
		}, r.Process)
		if r.Process == "" {
			r.Process = "—"
		}
		r.Protected = r.PID != r.owner.pid || !r.owner.allowed()
	}
	if items == nil {
		items = []PortRow{}
	}
	return slices.Compact(items), nil
}

func (s *portState) report(ctx context.Context, interactive bool) (PortReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	rows, err := s.snapshot(ctx)
	if err != nil {
		return PortReport{}, err
	}
	rows = slices.Clone(rows)
	if interactive {
		s.tickets = map[string][]PortRow{}
		ids := map[int]string{}
		for i, r := range rows {
			if r.Protected {
				continue
			}
			if ids[r.PID] == "" {
				ids[r.PID] = rand.Text()
			}
			id := ids[r.PID]
			s.tickets[id] = append(s.tickets[id], r)
			rows[i].ID = id
		}
	}
	// Only the returned view ages. Keep ticket comparisons independent of wall time.
	now := time.Now().UnixMilli()
	for i := range rows {
		rows[i].UptimeSeconds = rows[i].uptime(now)
	}
	return PortReport{ReadOnly: len(s.tickets) == 0, Items: rows}, nil
}

func (d *Disk) ListeningPorts(ctx context.Context) (PortReport, error) {
	return d.ports.report(ctx, true)
}

func (d *Disk) confirmPort(ctx context.Context, rows []PortRow) (bool, error) {
	win := mygo.CallerWindow(ctx)
	if win == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	r := rows[0]
	var endpoints []string
	for _, item := range rows {
		endpoints = append(endpoints, item.endpoint())
	}
	settings, _ := d.Settings()
	en := settings.Language == "en"
	label, cancel, warning := "结束进程", "取消", "将发送 SIGTERM 请求退出。该进程的所有连接和任务都会受影响，请先保存工作。"
	if en {
		label, cancel, warning = "End Process", "Cancel", "Send SIGTERM to request exit. All connections and tasks of this process are affected. Save your work first."
	}
	if runtime.GOOS == "windows" {
		warning = "Windows 将强制结束整个进程。所有连接和任务都会中断，未保存的内容会丢失。"
		if en {
			warning = "Windows will forcibly terminate the entire process. All connections and tasks will stop. Unsaved work will be lost."
		}
	}
	started, elapsed := r.timing(time.Now().UnixMilli())
	timing := "启动时间 " + started + " · 已运行 " + elapsed
	if en {
		timing = "Started " + started + " · Uptime " + elapsed
	}
	return showPortConfirmation(mygo.MessageOptions{Parent: win, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("%s · %s (PID %d)", label, r.Process, r.PID), Detail: r.Path + "\n" + timing + "\n\n" + strings.Join(endpoints, "\n") + "\n\n" + warning,
		Buttons: []string{cancel, label}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1}})
}

func (d *Disk) EndListener(ctx context.Context, id string) (bool, error) {
	s := &d.ports
	s.mu.Lock()
	defer s.mu.Unlock()
	wanted := s.tickets[id]
	if len(wanted) == 0 {
		return false, errPortChanged
	}
	confirm := s.confirm
	if confirm == nil {
		confirm = d.confirmPort
	}
	ok, err := confirm(ctx, slices.Clone(wanted))
	if err != nil || !ok {
		return false, err
	}
	s.tickets = nil
	rows, err := s.snapshot(ctx)
	if err != nil {
		return false, err
	}
	var current []PortRow
	for _, r := range rows {
		if r.PID == wanted[0].PID {
			current = append(current, r)
		}
	}
	if !slices.Equal(wanted, current) || !wanted[0].owner.allowed() {
		return false, errPortChanged
	}
	if err = ctx.Err(); err != nil {
		return false, err
	}
	stop := s.stop
	if stop == nil {
		stop = stopPortOwner
	}
	if err = stop(wanted[0].owner); err != nil {
		return false, err
	}
	return true, nil
}
