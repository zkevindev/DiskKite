package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

func formatReportBytes(b int64, decimal bool) string {
	if b <= 0 {
		return "0 B"
	}
	base := float64(1024)
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	if decimal {
		base = 1000
		units = []string{"B", "KB", "MB", "GB", "TB"}
	}
	val := float64(b)
	idx := 0
	for val >= base && idx < len(units)-1 {
		val /= base
		idx++
	}
	if idx == 0 {
		return fmt.Sprintf("%d B", b)
	}
	if val < 10 {
		return fmt.Sprintf("%.2f %s", val, units[idx])
	}
	return fmt.Sprintf("%.1f %s", val, units[idx])
}

func formatCheckupMarkdown(r CheckupReport, decimal bool) string {
	var b strings.Builder
	ts := time.UnixMilli(r.ScannedAt).Format("2006-01-02 15:04:05")
	fmt.Fprintf(&b, "# DiskKite 空间体检报告\n\n")
	fmt.Fprintf(&b, "- 生成时间：%s\n", ts)
	fmt.Fprintf(&b, "- 版本：v%s\n", appVersion)
	fmt.Fprintf(&b, "- 内置卷可用：%s / 总容量 %s\n", formatReportBytes(r.Volume.Available, decimal), formatReportBytes(r.Volume.Total, decimal))
	fmt.Fprintf(&b, "- 可核对释放合计：**%s**\n", formatReportBytes(r.ActionableBytes, decimal))
	fmt.Fprintf(&b, "- 隐形与待清空合计：**%s**\n\n", formatReportBytes(r.HiddenBytes, decimal))
	fmt.Fprintf(&b, "- 推荐清理 **%s** · 需人工确认 **%s** · 建议保留 **%s**（保留项不计入可核对释放）\n\n", formatReportBytes(r.RecommendedBytes, decimal), formatReportBytes(r.ReviewBytes, decimal), formatReportBytes(r.KeepBytes, decimal))
	fmt.Fprintf(&b, "## 分类汇总（脱敏，不含本机文件路径）\n\n")
	fmt.Fprintf(&b, "| 分类 | 类型 | 可核对 / 待释放 | 总占用 | 说明 |\n")
	fmt.Fprintf(&b, "| --- | --- | --- | --- | --- |\n")
	for _, c := range r.Categories {
		kind := "可核对清理"
		size := c.ActionableBytes
		if c.InfoOnly {
			kind = "诊断 / 暂存"
			size = c.TotalBytes
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
			c.Title, kind, formatReportBytes(size, decimal), formatReportBytes(c.TotalBytes, decimal), c.Subtitle)
		for _, recent := range c.RecentCaches {
			fmt.Fprintf(&b, "| %s | 近 7 天更新 | — | %s | 未计入可核对释放 |\n", recent.Name, formatReportBytes(recent.Bytes, decimal))
		}
	}
	fmt.Fprintf(&b, "\n> 本报告为只读摘要，不含文件名或本机目录路径，可直接分享或存档。\n")
	return b.String()
}

func (d *Disk) ExportCheckupReport(ctx context.Context, format string) (string, error) {
	if format != "markdown" && format != "json" {
		return "", errors.New("仅支持导出 markdown 或 json 格式")
	}
	report, err := d.SpaceCheckup(ctx)
	if err != nil {
		return "", err
	}
	settings, _ := d.Settings()
	decimal := settings.Unit == "decimal"

	ext := "md"
	var payload []byte
	if format == "json" {
		ext = "json"
		payload, err = json.MarshalIndent(report, "", "  ")
		if err != nil {
			return "", err
		}
	} else {
		payload = []byte(formatCheckupMarkdown(report, decimal))
	}

	defaultName := fmt.Sprintf("DiskKite-checkup-%s.%s", time.Now().Format("2006-01-02"), ext)
	dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      confirmationWindow(ctx),
		Title:       "导出空间体检报告",
		DefaultPath: filepath.Join(d.home, "Desktop", defaultName),
	})
	if err != nil || dest == "" {
		return "", err
	}
	dest = filepath.Clean(dest)
	if err := os.WriteFile(dest, payload, 0600); err != nil {
		return "", err
	}
	return dest, nil
}
