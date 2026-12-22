package main

import (
	"strings"
	"testing"
)

func TestFormatCheckupMarkdown(t *testing.T) {
	r := CheckupReport{
		ReadOnly:        true,
		ScannedAt:       1797950000000,
		Volume:          Volume{Total: 1000 * 1e9, Available: 300 * 1e9},
		ActionableBytes: 5 * (1 << 30),
		HiddenBytes:     2 * (1 << 30),
		Categories: []CheckupCategory{
			{Key: "safe", Title: "开发工具缓存", Subtitle: "12 个文件", ActionableBytes: 5 * (1 << 30), TotalBytes: 6 * (1 << 30)},
			{Key: "hidden", Title: "APFS 隐形空间", Subtitle: "可清除 2 GiB", TotalBytes: 2 * (1 << 30), InfoOnly: true},
		},
	}
	md := formatCheckupMarkdown(r, false)
	if !strings.Contains(md, "5.00 GiB") || !strings.Contains(md, "开发工具缓存") || !strings.Contains(md, "APFS 隐形空间") {
		t.Fatal(md)
	}
	mdDec := formatCheckupMarkdown(r, true)
	if !strings.Contains(mdDec, "5.37 GB") {
		t.Fatal(mdDec)
	}
}
