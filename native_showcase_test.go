//go:build !classic

package main

import (
	"image/jpeg"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Render the shipped view with fixed sample data. No Disk, home directory or
// machine-specific report is needed to reproduce the public screenshot.
func TestNativeShowcase(t *testing.T) {
	path := os.Getenv("DISKKITE_SHOWCASE_JPEG")
	if path == "" {
		t.Skip("set DISKKITE_SHOWCASE_JPEG to export a screenshot")
	}
	a := nativeDashboard{grade: 3, limit: 60, theme: 1}
	if os.Getenv("DISKKITE_SHOWCASE_LANG") == "en" {
		previous := englishUI.Swap(true)
		defer englishUI.Store(previous)
	}
	r := &a.report
	r.Volume = Volume{Total: 512 << 30, Available: 153 << 30, Data: 310 << 30}
	r.ScannedAt = time.Date(2026, 1, 1, 10, 24, 0, 0, time.Local).UnixMilli()
	r.HiddenBytes = 6400 << 20
	add := func(key, title string, n int, rec, review, keep int64) {
		g := GradeTotals{RecommendedBytes: rec << 20, ReviewBytes: review << 20, KeepBytes: keep << 20}
		r.RecommendedBytes += g.RecommendedBytes
		r.ReviewBytes += g.ReviewBytes
		r.KeepBytes += g.KeepBytes
		r.ActionableBytes += g.RecommendedBytes + g.ReviewBytes
		r.Categories = append(r.Categories, CheckupCategory{Key: key, Title: title, Count: n, GradeTotals: g, ActionableBytes: (rec + review) << 20, TotalBytes: (rec + review + keep) << 20})
	}
	add("aimodels", "AI 模型与本地 Agent", 8, 0, 9728, 5120)
	add("docker", "容器与镜像", 12, 1280, 4608, 2048)
	add("idecaches", "IDE 与测试工具缓存", 16, 1792, 1152, 768)
	add("safe", "开发工具缓存", 382, 0, 2160, 1408)
	add("installers", "遗留安装包", 5, 896, 512, 640)
	add("archives", "已解压压缩包与镜像", 3, 0, 772, 128)
	img := ui.Render(a.view, 1120, 700, 1600.0/1120)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
