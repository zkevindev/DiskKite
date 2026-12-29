package main

import (
	"context"
	"errors"
	"io/fs"
	"sync"
)

// Only aggregate fixed labels. Filesystem errors may contain private paths.
type ScanIssue struct {
	Category string `json:"category"`
	Kind     string `json:"kind"`
	Message  string `json:"message"`
	Count    int    `json:"count"`
}
type issueContextKey struct{}
type scanIssues struct {
	mu   sync.Mutex
	rows []ScanIssue
}

func recordIssue(ctx context.Context, key, kind, message string, n int) {
	log, _ := ctx.Value(issueContextKey{}).(*scanIssues)
	if log == nil || n <= 0 {
		return
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	for i, item := range log.rows {
		if item.Category == key && item.Kind == kind && item.Message == message {
			log.rows[i].Count += n
			return
		}
	}
	log.rows = append(log.rows, ScanIssue{key, kind, message, n})
}

func cacheIssue(ctx context.Context, group, app string, err error) {
	kind, msg := "read", "无法完整读取应用缓存，请核对目录状态后重新扫描。"
	if errors.Is(err, fs.ErrPermission) {
		kind, msg = "permission", "系统拒绝读取应用缓存，请检查应用的文件访问权限。"
		if group == "browser" && app == "Safari" {
			msg = "系统拒绝读取 Safari 缓存，已跳过该目录。"
		}
	} else if group == "logs" {
		kind, msg = "access", "日志目录的类型、权限或归属未通过检查，已跳过。"
	}
	recordIssue(ctx, "appcaches", kind, msg, 1)
}

// Reconcile detailed reasons with scanner totals, including failed workers
// that returned no category and older scanners with only a warning count.
func (log *scanIssues) appendTo(r *CheckupReport, key string, n int, ok bool) {
	for _, row := range log.rows {
		if row.Category != key {
			continue
		}
		if row.Kind != "protected" {
			row.Count = min(n, row.Count)
			n -= row.Count
		}
		if row.Count > 0 {
			r.Issues = append(r.Issues, row)
		}
	}
	if n > 0 {
		msg := "部分项目无法核实，结果可能不完整。请检查访问权限或稍后重试。"
		if !ok {
			msg = "此分类扫描失败，未计入本次体检。请稍后重试。"
		}
		r.Issues = append(r.Issues, ScanIssue{key, "read", msg, n})
	}
}
