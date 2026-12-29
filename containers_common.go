package main

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
)

type dockerDFResponse struct {
	LayersSize *int64 `json:"LayersSize"`
	ImageUsage struct {
		TotalSize   *int64 `json:"TotalSize"`
		Reclaimable *int64 `json:"Reclaimable"`
	} `json:"ImageUsage"`
	Images []struct {
		ID          string `json:"Id"`
		RepoDigests []string
		RepoTags    []string `json:"RepoTags"`
		Created     int64    `json:"Created"`
		Size        int64    `json:"Size"`
		SharedSize  *int64   `json:"SharedSize"`
		Containers  int64    `json:"Containers"`
	} `json:"Images"`
	Containers []struct {
		ID         string   `json:"Id"`
		Names      []string `json:"Names"`
		Image      string   `json:"Image"`
		ImageID    string   `json:"ImageID"`
		Created    int64    `json:"Created"`
		State      string   `json:"State"`
		Status     string   `json:"Status"`
		SizeRw     int64    `json:"SizeRw"`
		SizeRootFs int64    `json:"SizeRootFs"`
	} `json:"Containers"`
	BuildCache []struct {
		Size       int64     `json:"Size"`
		Shared     bool      `json:"Shared"`
		InUse      bool      `json:"InUse"`
		LastUsedAt time.Time `json:"LastUsedAt"`
		CreatedAt  time.Time `json:"CreatedAt"`
	} `json:"BuildCache"`
}

func scanContainers(ctx context.Context, home string) (ContainerReport, []containerTicket, error) {
	engines := discoverContainerEngines(home)
	if len(engines) == 0 {
		return scanContainerEngines(ctx, engines)
	}
	pins, w := referencePins(ctx, home)
	r, ts, e := scanWithReferences(ctx, engines, pins)
	r.Warnings += w
	return r, ts, e
}

func scanContainerEngines(ctx context.Context, engines []ContainerEngine) (ContainerReport, []containerTicket, error) {
	return scanWithReferences(ctx, engines, nil)
}

func validTags(tags []string) []string {
	var result []string
	for _, t := range tags {
		if t != "" && t != "<none>:<none>" {
			result = append(result, t)
		}
	}
	slices.Sort(result)
	return slices.Compact(result)
}

func imageProtection(tags, digests []string, pins []projectPin) string {
	for _, pin := range pins {
		if pin.tool != "image" {
			continue
		}
		for _, s := range tags {
			if pin.version == imageKey(s) {
				return "项目配置引用 " + s + "，已保护"
			}
		}
		for _, s := range digests {
			if pin.version == imageKey(s) {
				return "项目按摘要引用此镜像，已保护"
			}
		}
	}
	if len(tags) > 1 {
		return fmt.Sprintf("同一镜像有 %d 个标签，已保护", len(tags))
	}
	return ""
}

func scanWithReferences(ctx context.Context, engines []ContainerEngine, pins []projectPin) (ContainerReport, []containerTicket, error) {
	report := ContainerReport{ReadOnly: true, Engines: engines, Items: []ContainerItem{}}
	var tickets []containerTicket
	for _, eng := range engines {
		if err := ctx.Err(); err != nil {
			return ContainerReport{}, nil, err
		}
		reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		var df dockerDFResponse
		err := dockerSocketRequest(reqCtx, eng.Socket, "GET", "system/df", &df)
		cancel()
		if err != nil {
			report.Warnings++
			continue
		}

		// 1. Unused Build Cache
		var cacheBytes, cacheMod int64
		cacheCount := 0
		for _, bc := range df.BuildCache {
			if !bc.Shared && !bc.InUse && bc.Size > 0 {
				cacheBytes += bc.Size
				cacheCount++
				cacheMod = max(cacheMod, bc.LastUsedAt.UnixMilli(), bc.CreatedAt.UnixMilli())
			}
		}
		if cacheBytes > 0 {
			tickets = append(tickets, containerTicket{
				item: ContainerItem{
					Engine:     eng.Name,
					Kind:       "build-cache",
					Name:       fmt.Sprintf("闲置构建缓存 (%d 层)", cacheCount),
					Detail:     "仅回收未使用且非共享的构建层，不影响镜像与数据卷",
					Bytes:      cacheBytes,
					ModifiedAt: cacheMod,
					Eligible:   true,
					Reason:     "可回收",
				},
				socket: eng.Socket,
				refID:  "build-cache",
			})
		}

		// 2. Containers (running/paused/restarting stay protected)
		usedImages := map[string]bool{}
		for _, c := range df.Containers {
			if c.ImageID != "" {
				usedImages[c.ImageID] = true
			}
			cname := strings.TrimPrefix(c.ID, "sha256:")
			if len(cname) > 12 {
				cname = cname[:12]
			}
			if len(c.Names) > 0 {
				cname = strings.TrimPrefix(c.Names[0], "/")
			}
			state := strings.ToLower(c.State)
			active := state == "running" || state == "paused" || state == "restarting"
			eligible := !active
			reason := "已停止 · 可移除"
			if active {
				reason = "运行中（受保护）"
			}
			size := max(c.SizeRw, 0)
			tickets = append(tickets, containerTicket{
				item: ContainerItem{
					Engine:     eng.Name,
					Kind:       "container",
					Name:       cname,
					Detail:     c.Image + " · " + c.Status,
					Bytes:      size,
					ModifiedAt: c.Created * 1000,
					Eligible:   eligible,
					Reason:     reason,
				},
				socket: eng.Socket,
				refID:  c.ID,
			})
		}

		// 3. Images. Only exclusive layers are attributable to an individual
		// deletion. A daemon can also estimate space shared by several idle
		// images if ALL of them are deleted. Keep that estimate per engine.
		var exclusive, unused, allExclusive int64
		constrained := false
		seen := make(map[string]bool)
		aliases := make(map[string][]string)
		digests := make(map[string][]string)
		for _, img := range df.Images {
			aliases[img.ID] = append(aliases[img.ID], img.RepoTags...)
			digests[img.ID] = append(digests[img.ID], img.RepoDigests...)
			if img.Containers > 0 {
				usedImages[img.ID] = true
			}
		}
		for _, img := range df.Images {
			if img.ID == "" || seen[img.ID] {
				continue
			}
			seen[img.ID] = true
			img.RepoTags = aliases[img.ID]
			img.RepoDigests = digests[img.ID]
			name := ""
			dangling := true
			for _, tag := range img.RepoTags {
				if tag != "" && tag != "<none>:<none>" {
					name = tag
					dangling = false
					break
				}
			}
			shortID := strings.TrimPrefix(img.ID, "sha256:")
			if len(shortID) > 12 {
				shortID = shortID[:12]
			}
			if name == "" {
				name = "悬空镜像 " + shortID
			}
			referenced := img.Containers > 0 || usedImages[img.ID]
			eligible := !referenced
			tags := validTags(img.RepoTags)
			reason := "暂无容器引用 · 请核对是否需要离线使用"
			if len(img.RepoDigests) == 0 {
				reason = "无仓库摘要 · 请确认能重新构建"
			}
			if dangling && eligible {
				reason = "悬空镜像 · 可移除"
			}
			if protection := imageProtection(tags, img.RepoDigests, pins); eligible && protection != "" {
				reason = protection
				eligible = false
				constrained = true
			}
			if referenced {
				reason = "容器引用中（受保护）"
			}
			size := max(img.Size, 0)
			detail := fmt.Sprintf("%s · 镜像 %.1f MiB", shortID, float64(size)/(1<<20))
			var unique int64
			if img.SharedSize != nil && *img.SharedSize >= 0 && *img.SharedSize <= size {
				unique = size - *img.SharedSize
				detail += " · 仅计独占层"
			} else {
				detail += " · 共享层大小未知，单项按 0 估算"
			}
			if len(tags) > 1 {
				detail += " · " + strings.Join(tags, " / ")
			}
			allExclusive += unique
			if eligible {
				unused += size
				exclusive += unique
			}
			tickets = append(tickets, containerTicket{
				item: ContainerItem{
					Engine:     eng.Name,
					Kind:       "image",
					Tags:       tags,
					Name:       name,
					Detail:     detail,
					Bytes:      unique,
					ModifiedAt: img.Created * 1000,
					Eligible:   eligible,
					Reason:     reason,
				},
				socket: eng.Socket,
				refID:  img.ID,
			})
		}
		total, reclaimable := df.imageTotals(allExclusive, exclusive, unused)
		// Engine estimates assume all idle images will be removed, including protected ones.
		if constrained {
			reclaimable = min(reclaimable, exclusive)
		}
		// Keep the engine estimate for CLI consumers. Review only the
		// exclusive layers that can be attributed to individual rows.
		report.SharedBytes += max(0, total-allExclusive)
		report.CheckupBytes += min(reclaimable, exclusive)
		report.Bytes += total
		report.EligibleBytes += reclaimable
	}

	sort.SliceStable(tickets, func(i, j int) bool {
		if tickets[i].item.Eligible != tickets[j].item.Eligible {
			return tickets[i].item.Eligible
		}
		return tickets[i].item.Bytes > tickets[j].item.Bytes
	})
	for n := range tickets {
		t := &tickets[n]
		t.item.Level = review
		if !t.item.Eligible {
			t.item.Level = keep
		}
		report.Items = append(report.Items, t.item)
		if t.item.Kind == "image" {
			continue
		}
		report.Bytes += t.item.Bytes
		if t.item.Eligible {
			report.EligibleBytes += t.item.Bytes
			report.CheckupBytes += t.item.Bytes
		}
	}
	return report, tickets, nil
}

// Unknown or negative daemon values must not turn a logical image size
// into a promise of reclaimed space. Zero, however, is a valid estimate.
func (df *dockerDFResponse) imageTotals(exclusive, idleExclusive, idleLogical int64) (int64, int64) {
	total := exclusive
	known := false
	for _, v := range []*int64{df.ImageUsage.TotalSize, df.LayersSize} {
		if v != nil && *v >= 0 {
			total, known = *v, true
			break
		}
	}
	reclaimable := idleExclusive
	if v := df.ImageUsage.Reclaimable; v != nil && *v >= 0 {
		reclaimable = min(*v, idleLogical)
		if !known {
			total = max(total, reclaimable)
		}
	}
	return total, min(total, reclaimable)
}

func executeContainerClean(ctx context.Context, ticket containerTicket) (int64, string, bool) {
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	switch ticket.item.Kind {
	case "build-cache":
		var resp struct {
			SpaceReclaimed int64 `json:"SpaceReclaimed"`
		}
		if err := dockerSocketRequest(reqCtx, ticket.socket, "POST", "build/prune?all=false", &resp); err != nil {
			return 0, err.Error(), true
		}
		return resp.SpaceReclaimed, fmt.Sprintf("引擎已回收 %.1f MiB", float64(resp.SpaceReclaimed)/(1<<20)), false

	case "container":
		// Re-check container is still stopped before removing (never force, never delete volumes).
		var info struct {
			State struct {
				Running    bool `json:"Running"`
				Paused     bool `json:"Paused"`
				Restarting bool `json:"Restarting"`
			} `json:"State"`
		}
		if err := dockerSocketRequest(reqCtx, ticket.socket, "GET", "containers/"+url.PathEscape(ticket.refID)+"/json", &info); err != nil {
			return 0, "容器状态已变化，已跳过", true
		}
		if info.State.Running || info.State.Paused || info.State.Restarting {
			return 0, "容器已启动，已跳过保护", true
		}
		if err := dockerSocketRequest(reqCtx, ticket.socket, "DELETE", "containers/"+url.PathEscape(ticket.refID)+"?v=false&force=false", nil); err != nil {
			return 0, err.Error(), true
		}
		return ticket.item.Bytes, "已移除停止的容器（数据卷已保留）", false

	case "image":
		// Re-check image is not referenced by any container.
		var containers []struct {
			ImageID string `json:"ImageID"`
		}
		if err := dockerSocketRequest(reqCtx, ticket.socket, "GET", "containers/json?all=true", &containers); err != nil {
			return 0, "无法核对容器引用状态，已跳过", true
		}
		for _, c := range containers {
			if c.ImageID == ticket.refID {
				return 0, "镜像已被容器引用，已跳过保护", true
			}
		}
		var current struct {
			RepoTags, RepoDigests []string
			ID                    string
		}
		if err := dockerSocketRequest(reqCtx, ticket.socket, "GET", "images/"+url.PathEscape(ticket.refID)+"/json", &current); err != nil || current.ID != ticket.refID || !slices.Equal(validTags(current.RepoTags), ticket.item.Tags) || imageProtection(ticket.item.Tags, current.RepoDigests, ticket.pins) != "" {
			return 0, "镜像标签或项目引用已变化，已跳过", true
		}
		if err := dockerSocketRequest(reqCtx, ticket.socket, "DELETE", "images/"+url.PathEscape(ticket.refID)+"?force=false&noprune=false", nil); err != nil {
			return 0, err.Error(), true
		}
		return ticket.item.Bytes, "已移除未使用镜像", false
	}
	return 0, "未知资源类型", true
}
