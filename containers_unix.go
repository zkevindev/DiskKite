//go:build darwin || linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func discoverContainerEngines(home string) []ContainerEngine {
	type cand struct {
		name, path string
		allowGroup bool
	}
	candidates := []cand{
		{"OrbStack", filepath.Join(home, ".orbstack/run/docker.sock"), false},
		{"Docker Desktop", filepath.Join(home, ".docker/run/docker.sock"), false},
		{"Colima", filepath.Join(home, ".colima/default/docker.sock"), false},
		{"Rancher Desktop", filepath.Join(home, ".rd/docker.sock"), false},
	}
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(xdg) {
		candidates = append(candidates, cand{"Podman", filepath.Join(xdg, "podman/podman.sock"), false})
	}
	candidates = append(candidates, cand{"Docker", "/var/run/docker.sock", true})

	uid := uint32(os.Getuid())
	seen := map[string]bool{}
	engines := []ContainerEngine{}
	for _, c := range candidates {
		resolved, err := filepath.EvalSymlinks(c.path)
		if err != nil || seen[resolved] {
			continue
		}
		var st unix.Stat_t
		if unix.Lstat(resolved, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFSOCK {
			continue
		}
		if st.Uid != uid {
			if !c.allowGroup || unix.Access(resolved, unix.R_OK|unix.W_OK) != nil {
				continue
			}
		}
		seen[resolved] = true
		engines = append(engines, ContainerEngine{Name: c.name, Socket: resolved})
	}
	return engines
}

func dockerSocketRequest(ctx context.Context, socket, method, endpoint string, result any) error {
	resolved, err := filepath.EvalSymlinks(socket)
	var st unix.Stat_t
	if err != nil || resolved != socket || unix.Lstat(socket, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFSOCK {
		return errors.New("容器引擎未运行或本地套接字不可用")
	}
	if st.Uid != uint32(os.Getuid()) && unix.Access(socket, unix.R_OK|unix.W_OK) != nil {
		return errors.New("无权访问容器引擎套接字")
	}
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://localhost/"+endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return fmt.Errorf("引擎连接失败 (%w)", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("引擎返回 %s", resp.Status)
	}
	if result == nil || resp.StatusCode == http.StatusNoContent {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(result)
}

type dockerDFResponse struct {
	Images []struct {
		ID         string   `json:"Id"`
		RepoTags   []string `json:"RepoTags"`
		Created    int64    `json:"Created"`
		Size       int64    `json:"Size"`
		SharedSize int64    `json:"SharedSize"`
		Containers int64    `json:"Containers"`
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
	return scanContainerEngines(ctx, discoverContainerEngines(home))
}

func scanContainerEngines(ctx context.Context, engines []ContainerEngine) (ContainerReport, []containerTicket, error) {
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

		// Track image IDs referenced by any container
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

		// 3. Images
		for _, img := range df.Images {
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
			reason := "未使用镜像 · 可移除"
			if dangling && eligible {
				reason = "悬空镜像 · 可移除"
			}
			if referenced {
				reason = "容器引用中（受保护）"
			}
			detail := shortID
			if img.SharedSize > 0 {
				detail += fmt.Sprintf(" · 含共享层 %.1f MiB", float64(img.SharedSize)/(1<<20))
			}
			tickets = append(tickets, containerTicket{
				item: ContainerItem{
					Engine:     eng.Name,
					Kind:       "image",
					Name:       name,
					Detail:     detail,
					Bytes:      max(img.Size, 0),
					ModifiedAt: img.Created * 1000,
					Eligible:   eligible,
					Reason:     reason,
				},
				socket: eng.Socket,
				refID:  img.ID,
			})
		}
	}

	sort.SliceStable(tickets, func(i, j int) bool {
		if tickets[i].item.Eligible != tickets[j].item.Eligible {
			return tickets[i].item.Eligible
		}
		return tickets[i].item.Bytes > tickets[j].item.Bytes
	})
	for _, t := range tickets {
		report.Items = append(report.Items, t.item)
		report.Bytes += t.item.Bytes
		if t.item.Eligible {
			report.EligibleBytes += t.item.Bytes
		}
	}
	return report, tickets, nil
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
		if err := dockerSocketRequest(reqCtx, ticket.socket, "DELETE", "images/"+url.PathEscape(ticket.refID)+"?force=false&noprune=false", nil); err != nil {
			return 0, err.Error(), true
		}
		return ticket.item.Bytes, "已移除未使用镜像", false
	}
	return 0, "未知资源类型", true
}
