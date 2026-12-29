package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type checkupDetails struct {
	warnings  []string
	developer DeveloperReport
	images    ContainerReport
	agents    AIModelReport
	xcode     XcodeReport
	residuals FileReport
	ide       IDECacheReport
	tools     ToolchainReport
	apps      AppCacheReport
	packages  InstallerReport
	archives  ArchiveReport
}

type nativeRow struct {
	keeper              string
	prune               bool
	title, detail, path string
	size                int64
	id                  string
	folder              bool
}

func (d *checkupDetails) rows(category, level, query string) []nativeRow {
	var list []nativeRow
	q := strings.ToLower(strings.TrimSpace(query))
	add := func(grade, title, reason, path string, b int64, id string) {
		if !(grade == level || level == "actionable" && (grade == recommended || grade == review)) || q != "" && !strings.Contains(strings.ToLower(title+" "+reason+" "+path), q) {
			return
		}
		if level == "actionable" {
			if grade == recommended {
				reason = "推荐清理 · " + reason
			} else {
				reason = "需人工确认 · " + reason
			}
		}
		if grade == keep {
			id = ""
		}
		list = append(list, nativeRow{title: title, detail: reason, path: path, size: b, id: id})
	}
	switch category {
	case "safe":
		for _, i := range d.developer.Groups {
			var n int64
			if old := i.Eligible[7]; old != nil && old.Bytes > 0 {
				n = old.Bytes
				add(review, i.Name, fmt.Sprintf("%d 个至少 7 天未修改的候选文件 · %s", old.Count, i.Impact), "", n, "")
			}
			if i.Recognized.Bytes > n {
				add(keep, i.Name, "近期更新、占用中或不可操作的文件", "", i.Recognized.Bytes-n, "")
			}
		}
	case "docker":
		for _, i := range d.images.Items {
			add(i.Level, i.Name, i.Reason, i.Engine+" · "+i.Detail, i.Bytes, i.ID)
		}
	case "aimodels":
		for _, i := range d.agents.Items {
			add(i.Level, i.Provider+" · "+i.Name, i.Reason, i.Path, i.ExclusiveBytes, i.ID)
		}
	case "xcode":
		for _, i := range d.xcode.Items {
			add(i.Level, i.Name, i.Reason, i.Path, i.Bytes, i.ID)
		}
	case "residuals":
		for _, i := range d.residuals.Items {
			add(review, filepath.Base(i.Path), "未匹配到应用，请核实是否仍有用途", i.Path, i.Bytes, i.ID)
		}
	case "idecaches":
		for _, i := range d.ide.Items {
			add(i.Level, i.Name, i.Reason, i.Path, i.Bytes, i.ID)
		}
	case "toolchains":
		for _, i := range d.tools.Items {
			add(i.Level, i.Runtime+" · "+i.Version, i.Reason, i.Path, i.Bytes, i.ID)
		}
	case "appcaches":
		for _, i := range d.apps.Items {
			if i.Action != "trash" {
				i.ID = ""
			}
			add(i.Level, i.App+" · "+i.Name, i.Reason, i.Path, i.Bytes, i.ID)
		}
	case "installers":
		for _, i := range d.packages.Items {
			add(i.Level, i.Name, i.Reason, i.Path, i.Bytes, i.ID)
		}
	case "archives":
		for _, i := range d.archives.Items {
			add(i.Level, i.Name, i.Reason, i.Path, i.Bytes, i.ID)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].size > list[j].size })
	return list
}
