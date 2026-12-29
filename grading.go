package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// A grade is advice, never a capability. Protected rows are removed before
// ticket generation, including in a preset scan.
const (
	recommended = "recommended"
	review      = "review"
	keep        = "keep"
)

type inspectKey struct{}
type inspection struct {
	opened    func() (func(string) bool, error)
	project   string
	protected func(string) bool
}

func newInspection(ctx context.Context) *inspection {
	if s, ok := ctx.Value(inspectKey{}).(*inspection); ok {
		return s
	}
	return &inspection{opened: sync.OnceValues(func() (func(string) bool, error) { return scanBusy(ctx) })}
}
func (d *Disk) inspectionContext(ctx context.Context) context.Context {
	if _, ok := ctx.Value(inspectKey{}).(*inspection); ok {
		return ctx
	}
	state := newInspection(ctx)
	// Snapshot open files before concurrent scanners open archives and
	// cache directories. Cleanup always takes a new snapshot after confirmation.
	_, _ = state.opened()
	state.project = d.projects.root.current()
	state.protected = d.protectedChecker()
	return context.WithValue(ctx, inspectKey{}, state)
}
func (s *inspection) assess(path string, eligible *bool, reason *string, grade string) string {
	if !*eligible {
		return keep
	}
	if s.protected != nil && s.protected(path) {
		*eligible = false
		*reason = "已加入永久保护"
		return keep
	}
	busy, err := s.opened()
	switch {
	case err != nil || busy == nil:
		*reason = "占用状态未核实 · " + *reason
		return review
	case busy(path):
		*eligible = false
		*reason = "文件正在使用，退出应用后再扫描"
		return keep
	}
	return grade
}
func agentGrade(ctx context.Context, home string, item *AIModelItem) string {
	if !item.Eligible {
		return keep
	}
	base := filepath.Base(item.Path)
	if item.Provider == "Cursor Agent" && filepath.Base(filepath.Dir(item.Path)) == "versions" {
		versions := filepath.Join(home, ".local/share/cursor-agent/versions")
		target, err := filepath.EvalSymlinks(filepath.Join(home, ".local/bin/cursor-agent"))
		if err != nil || !contains(versions, target) {
			item.Reason = "无法确认当前 CLI 指向，请核对版本"
			return review
		}
		if contains(item.Path, target) {
			item.Eligible = false
			item.Reason = "当前 CLI 正在引用此版本"
			return keep
		}
		if st, e := os.Stat(target); e == nil && st.Mode().IsRegular() && st.Mode()&0111 != 0 && filepath.Dir(filepath.Dir(target)) == versions && filepath.Base(filepath.Dir(target)) > base {
			item.Reason = "CLI 已指向 " + filepath.Base(filepath.Dir(target)) + " · 无需回退时可移除"
			return recommended
		}
	}
	if strings.HasSuffix(base, "-updater") {
		return updaterGrade(ctx, item)
	}
	if base == "workspaceStorage" || base == "file-history" || base == "codex-runtimes" || base == "shell_snapshots" {
		item.Eligible = false
		item.Reason = "运行环境或恢复数据，保留以免影响使用"
		return keep
	}
	return review
}
