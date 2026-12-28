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
	"os"
	"path/filepath"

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
