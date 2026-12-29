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
	ID               string `json:"id,omitempty"`
	Protocol         string `json:"protocol"`
	Address          string `json:"address"`
	Port             int    `json:"port"`
	PID              int    `json:"pid"`
	Process          string `json:"process"`
	Path             string `json:"path,omitempty"`
	CWD              string `json:"cwd,omitempty"`
	Command          string `json:"command,omitempty"`
	StartedAt        int64  `json:"startedAt"`
	UptimeSeconds    int64  `json:"uptimeSeconds"`
	Protected        bool   `json:"protected"`
	ProtectionReason string `json:"protectionReason,omitempty"`
	PathSource       string `json:"pathSource,omitempty"`
	Residual         bool   `json:"residual,omitempty"`
	InTrash          bool   `json:"inTrash,omitempty"`
	AppName          string `json:"appName,omitempty"`
	owner            portOwner
}

type PortReport struct {
	ReadOnly bool      `json:"readOnly"`
	Items    []PortRow `json:"items"`
}

type portOwner struct {
	pid                 int
	path                string
	start               int64 // Unix nanoseconds, retained at full resolution for identity checks
	own                 bool
	reason, source, app string
	residual, inTrash   bool
	// Bind a fallback identity to the original executable and mapped file.
	original      string
	device, inode uint64
}

type portState struct {
	mu       sync.Mutex
	tickets  map[string][]PortRow
	visible  map[string]bool
	openable map[string]string
	confirm  func(context.Context, []PortRow) (bool, error)
	scan     func(context.Context) ([]PortRow, error)
	stop     func(portOwner) error
}

var errPortChanged = errors.New("监听端口或进程身份已变化，请刷新后重试")
var errPortRead = errors.New("无法完整读取本机端口，请检查系统权限")

func (o portOwner) allowed() bool { return o.protectionReason() == "" }

func (o portOwner) protectionReason() string {
	switch {
	case o.pid <= 0:
		return "无法确认进程编号"
	case o.pid == 1:
		return "系统核心进程"
	case o.pid == os.Getpid() || o.pid == os.Getppid():
		return "DiskKite 或其父进程"
	case o.reason != "":
		return o.reason
	case o.start <= 0:
		return "无法核实进程启动时间"
	case !filepath.IsAbs(o.path) || strings.IndexFunc(o.path, unicode.IsControl) >= 0:
		return "无法核实可执行文件路径"
	}
	switch strings.ToLower(filepath.Base(o.path)) {
	case "diskkite", "diskkite.exe", "launchd", "systemd", "loginwindow", "finder", "dock", "windowserver", "explorer.exe", "winlogon.exe", "lsass.exe", "csrss.exe", "svchost.exe", "services.exe":
		return "受保护的系统或应用进程"
	}
	if !o.own {
		return "无法核实当前用户的操作权限"
	}
	return ""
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

func samePortIdentity(a, b PortRow) bool {
	return a.Protocol == b.Protocol &&
		a.Address == b.Address &&
		a.Port == b.Port &&
		a.PID == b.PID &&
		a.owner == b.owner
}

func samePortSet(a, b []PortRow) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !samePortIdentity(a[i], b[i]) {
			return false
		}
	}
	return true
}

func isSecretFlagKey(key string) bool {
	k := strings.ToLower(strings.TrimLeft(key, "-"))
	if k == "" {
		return false
	}
	for _, word := range []string{"password", "passwd", "secret", "token", "apikey", "api-key", "api_key", "access-key", "access_key", "private-key", "private_key", "credential", "bearer", "auth-key", "auth_key", "authorization"} {
		if strings.Contains(k, word) {
			return true
		}
	}
	return false
}

func redactURLCredentials(tok string) string {
	idx := strings.Index(tok, "://")
	if idx < 0 {
		return tok
	}
	rest := tok[idx+3:]
	at := strings.IndexByte(rest, '@')
	if at <= 0 {
		return tok
	}
	slash := strings.IndexAny(rest, "/?#")
	if slash >= 0 && slash < at {
		return tok
	}
	return tok[:idx+3] + "***@" + rest[at+1:]
}

func sanitizePortCommand(raw, exePath string) string {
	cleaned := strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, raw)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return ""
	}
	// Replace exact executable prefix (including macOS .app paths with spaces) before splitting.
	var prefixBase string
	if exePath != "" && strings.HasPrefix(cleaned, exePath) {
		rest := cleaned[len(exePath):]
		if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
			if base := filepath.Base(exePath); base != "" && base != "." && base != string(filepath.Separator) {
				prefixBase = base
				cleaned = strings.TrimSpace(rest)
			}
		}
	}
	fields := strings.Fields(cleaned)
	if prefixBase != "" {
		fields = append([]string{prefixBase}, fields...)
	}
	if len(fields) == 0 {
		return ""
	}
	// Shorten leading absolute executable path to basename for readability.
	if prefixBase == "" && (filepath.IsAbs(fields[0]) || strings.HasPrefix(fields[0], "/")) {
		if base := filepath.Base(fields[0]); base != "" && base != "." && base != "/" && base != string(filepath.Separator) {
			fields[0] = base
		}
	}
	out := make([]string, 0, len(fields))
	redactNext := false
	for _, tok := range fields {
		if redactNext {
			redactNext = false
			if !strings.HasPrefix(tok, "-") {
				out = append(out, "***")
				continue
			}
		}
		if eq := strings.IndexByte(tok, '='); eq > 0 {
			key := tok[:eq]
			if isSecretFlagKey(key) {
				out = append(out, key+"=***")
				continue
			}
		} else if strings.HasPrefix(tok, "-") && isSecretFlagKey(tok) {
			out = append(out, tok)
			redactNext = true
			continue
		}
		out = append(out, redactURLCredentials(tok))
	}
	res := strings.Join(out, " ")
	runes := []rune(res)
	if len(runes) > 220 {
		return string(runes[:219]) + "…"
	}
	return res
}

func sanitizePortCWD(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.IndexFunc(raw, unicode.IsControl) >= 0 || !filepath.IsAbs(raw) {
		return ""
	}
	return filepath.Clean(raw)
}

func localPortURL(protocol, address string, port int) string {
	if protocol != "TCP" || port <= 0 || port > 65535 {
		return ""
	}
	switch port {
	case 22, 53, 1433, 1521, 3306, 5432, 5672, 6379, 9092, 11211, 27017:
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(address)) {
	case "127.0.0.1", "0.0.0.0", "::", "localhost":
		return fmt.Sprintf("http://localhost:%d", port)
	case "::1":
		return fmt.Sprintf("http://[::1]:%d", port)
	default:
		return ""
	}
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
		r.CWD = sanitizePortCWD(r.CWD)
		r.Command = sanitizePortCommand(r.Command, r.Path)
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
		r.ProtectionReason = r.owner.protectionReason()
		if r.PID != r.owner.pid {
			r.ProtectionReason = "进程编号与监听记录不一致"
		}
		r.Protected = r.ProtectionReason != ""
		r.PathSource, r.Residual, r.InTrash, r.AppName = r.owner.source, r.owner.residual, r.owner.inTrash, r.owner.app
	}
	if items == nil {
		items = []PortRow{}
	}
	return slices.CompactFunc(items, samePortIdentity), nil
}

func (s *portState) report(ctx context.Context, interactive bool) (PortReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	s.visible = nil
	s.openable = nil
	rows, err := s.snapshot(ctx)
	if err != nil {
		return PortReport{}, err
	}
	rows = slices.Clone(rows)
	if interactive {
		s.tickets = map[string][]PortRow{}
		s.visible = map[string]bool{}
		s.openable = map[string]string{}
		ids := map[int]string{}
		for i, r := range rows {
			if r.CWD != "" {
				s.visible[r.CWD] = true
			}
			if u := localPortURL(r.Protocol, r.Address, r.Port); u != "" {
				s.openable[r.Address+":"+strconv.Itoa(r.Port)] = u
			}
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
	r, err := d.ports.report(ctx, true)
	for _, p := range r.Items {
		if p.Residual && p.AppName != "" && !p.Protected {
			d.residuals.apps.Store(p.AppName, p.Path)
		}
	}
	return r, err
}

func (d *Disk) OpenLocalPort(port int, address string) error {
	d.ports.mu.Lock()
	u := d.ports.openable[address+":"+strconv.Itoa(port)]
	d.ports.mu.Unlock()
	if u == "" || (!strings.HasPrefix(u, "http://localhost:") && !strings.HasPrefix(u, "http://[::1]:")) {
		return errors.New("仅支持在浏览器中打开当前已扫描的本机 TCP 端口")
	}
	return mygo.Shell.OpenExternal(u)
}

func (d *Disk) confirmPort(ctx context.Context, rows []PortRow) (bool, error) {
	win := confirmationWindow(ctx)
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
	var detailLines []string
	if r.Residual {
		msg := "残留进程 · 结束进程不会删除应用数据"
		if en {
			msg = "Residual process · Ending it leaves app data intact"
		}
		detailLines = append(detailLines, msg)
	}
	detailLines = append(detailLines, r.Path)
	if r.CWD != "" {
		if en {
			detailLines = append(detailLines, "Folder: "+r.CWD)
		} else {
			detailLines = append(detailLines, "工作目录："+r.CWD)
		}
	}
	if r.Command != "" {
		if en {
			detailLines = append(detailLines, "Command: "+r.Command)
		} else {
			detailLines = append(detailLines, "启动命令："+r.Command)
		}
	}
	detailLines = append(detailLines, timing)
	return showPortConfirmation(mygo.MessageOptions{Parent: win, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("%s · %s (PID %d)", label, r.Process, r.PID), Detail: strings.Join(detailLines, "\n") + "\n\n" + strings.Join(endpoints, "\n") + "\n\n" + warning,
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
	if !samePortSet(wanted, current) || !wanted[0].owner.allowed() {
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
