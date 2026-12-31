package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

func cacheDetail(a CacheAdvice, reason string) string {
	var parts []string
	for _, v := range []string{a.label(), a.Impact, reason} {
		if v != "" {
			parts = append(parts, nt(v))
		}
	}
	return strings.Join(parts, " · ")
}

type checkupDetails struct {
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
	typeIndex           int
	groupIdx            int
	modified, stored    int64
	group               string
	match               string
	candidate           int64
	keeper              string
	prune               bool
	trashOnly           bool
	title, detail, path string
	size                int64
	id                  string
	folder              bool
}

func (d *checkupDetails) rows(category, level, query string) []nativeRow {
	return d.categoryRows(category, level, query, false)
}
func (d *checkupDetails) categoryRows(category, level, query string, cloud bool) []nativeRow {
	var list []nativeRow
	var modified int64
	var group string
	q := strings.ToLower(strings.TrimSpace(query))
	add := func(grade, title, reason, path string, b int64, id string) {
		if !(grade == level || level == "actionable" && (grade == recommended || grade == review)) || q != "" && !strings.Contains(strings.ToLower(title+" "+reason+" "+path), q) {
			return
		}
		reason = nt(reason)
		if level == "actionable" {
			if grade == recommended {
				reason = nt("推荐清理 · ") + reason
			} else {
				reason = nt("需人工确认 · ") + reason
			}
		}
		if grade == keep {
			id = ""
		}
		list = append(list, nativeRow{modified: modified, group: group, title: title, detail: reason, path: path, size: b, id: id})
	}
	switch category {
	case "safe":
		for _, i := range d.developer.Groups {
			var n int64
			if old := i.Eligible[7]; old != nil && old.Bytes > 0 {
				n = old.Bytes
				grade := i.Level
				if grade == "" {
					grade = review
				}
				add(grade, i.Name, cacheDetail(CacheAdvice{Status: i.Status, Impact: i.Impact}, fmt.Sprintf(nt("%d 个至少 7 天未修改的候选文件"), old.Count)), "", n, "")
			}
			if i.Recognized.Bytes > n {
				why := nt("近期更新、占用中或不可操作的文件")
				if i.Level == keep {
					why = cacheDetail(CacheAdvice{Status: i.Status, Impact: i.Impact}, why)
				}
				add(keep, i.Name, why, "", i.Recognized.Bytes-n, "")
			}
		}
	case "docker":
		if d.images.SharedBytes > 0 {
			add(keep, nt("共享及未归属镜像层"), nt("引擎总量扣除镜像独占层后的差额，仅统计一次，不单独清理。"), "", d.images.SharedBytes, "")
		}
		for _, i := range d.images.Items {
			modified = i.ModifiedAt
			add(i.Level, i.Name, i.Reason, i.Engine+" · "+i.Detail, i.Bytes, i.ID)
		}
	case "aimodels":
		for _, i := range d.agents.Items {
			modified = i.ModifiedAt
			group = i.Kind
			add(i.Level, i.Provider+" · "+i.Name, cacheDetail(i.CacheAdvice, i.Reason), i.Path, i.ExclusiveBytes, i.ID)
		}
	case "xcode":
		for _, i := range d.xcode.Items {
			modified = i.ModifiedAt
			add(i.Level, i.Name, i.Reason, i.Path, i.Bytes, i.ID)
		}
	case "residuals":
		for _, i := range d.residuals.Items {
			modified = i.ModifiedAt
			if i.Level == keep {
				add(keep, i.AppName+" · "+nt(i.Kind), i.Reason, i.Path, i.Bytes, "")
			} else {
				add(review, filepath.Base(i.Path), nt("未匹配到应用，请核实是否仍有用途"), i.Path, i.Bytes, i.ID)
			}
		}
	case "idecaches":
		for _, i := range d.ide.Items {
			modified = i.ModifiedAt
			add(i.Level, i.Name, cacheDetail(i.CacheAdvice, i.Reason), i.Path, i.Bytes, i.ID)
		}
	case "toolchains":
		for _, i := range d.tools.Items {
			modified = i.ModifiedAt
			add(i.Level, i.Runtime+" · "+i.Version, i.Reason, i.Path, i.Bytes, i.ID)
		}
	case "appcaches":
		for _, i := range d.apps.Items {
			modified = i.ModifiedAt
			group = i.Group
			if (!cloud && i.Action != "trash") || (cloud && i.Action != "evict") {
				i.ID = ""
			}
			add(i.Level, i.App+" · "+i.Name, cacheDetail(i.CacheAdvice, i.Reason), i.Path, i.Bytes, i.ID)
		}
	case "installers":
		for _, i := range d.packages.Items {
			modified = i.ModifiedAt
			add(i.Level, i.Name, i.Reason, i.Path, i.Bytes, i.ID)
		}
	case "archives":
		for _, i := range d.archives.Items {
			modified = i.ModifiedAt
			add(i.Level, i.Name, i.Reason, i.Path, i.Bytes, i.ID)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].size > list[j].size })
	return list
}
