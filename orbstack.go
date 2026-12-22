package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// Use only OrbStack's Unix socket. Ignore remote Docker contexts, proxies,
// registry settings and the environment of the shell that launched the app.
func engineRequest(ctx context.Context, socket, method, endpoint string, result any) error {
	path, err := filepath.EvalSymlinks(socket)
	var stat unix.Stat_t
	if err != nil || path != socket || unix.Lstat(socket, &stat) != nil ||
		stat.Mode&unix.S_IFMT != unix.S_IFSOCK || stat.Uid != uint32(os.Getuid()) {
		return errors.New("本机 OrbStack 未运行或套接字不可用")
	}
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://localhost/v1.51/"+endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return fmt.Errorf("OrbStack 连接失败 (%w)", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("OrbStack 返回 %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(result)
}

func buildCache(ctx context.Context, socket string) Item {
	item := Item{Kind: "docker", Name: "OrbStack 构建缓存", Path: socket,
		Impact: "由本机 Docker 引擎回收闲置的构建层。下次构建可能需要重新下载依赖。"}
	var response struct {
		BuildCache []struct {
			Size                  int64
			Shared, InUse         bool
			LastUsedAt, CreatedAt time.Time
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if err := engineRequest(ctx, socket, "GET", "system/df?type=build-cache", &response); err != nil {
		item.Blocked = err.Error()
		return item
	}
	for _, entry := range response.BuildCache {
		if !entry.Shared && !entry.InUse && entry.Size > 0 {
			item.Bytes += entry.Size
			item.Count++
			item.ModifiedAt = max(item.ModifiedAt, entry.LastUsedAt.UnixMilli(), entry.CreatedAt.UnixMilli())
		}
	}
	return item
}

func pruneBuildCache(ctx context.Context, socket string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var response struct{ SpaceReclaimed int64 }
	err := engineRequest(ctx, socket, "POST", "build/prune?all=false", &response)
	return response.SpaceReclaimed, err
}
