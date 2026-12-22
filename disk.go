package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const dataVolume = "/System/Volumes/Data"

type Volume struct {
	Total     int64 `json:"total"`
	Available int64 `json:"available"`
	Data      int64 `json:"data"`
}

func readVolume() (Volume, error) {
	// df accounts for sibling volumes sharing the APFS container.
	raw, err := exec.Command("/bin/df", "-k", dataVolume).Output()
	if err != nil {
		return Volume{}, err
	}
	_, row, _ := strings.Cut(string(raw), "\n")
	var fs string
	var total, used, available int64
	if _, err := fmt.Sscan(row, &fs, &total, &used, &available); err != nil || total <= 0 || used < 0 || available < 0 {
		return Volume{}, errors.New("无法读取内置数据卷容量")
	}
	return Volume{Total: total * 1024, Data: used * 1024, Available: available * 1024}, nil
}

type Location struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type Directory struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	Folder     bool   `json:"folder"`
	ModifiedAt int64  `json:"modifiedAt"`
	Category   string `json:"category,omitempty"`
	Advice     Advice `json:"advice"`
}

func modifiedAt(st *unix.Stat_t) int64 {
	return time.Unix(st.Mtim.Sec, st.Mtim.Nsec).UnixMilli()
}

type Breakdown struct {
	App      *AppUsage   `json:"app,omitempty"`
	Items    []Directory `json:"items"`
	Bytes    int64       `json:"bytes"`
	Warnings int         `json:"warnings"`
}

func locations(home string) []Location {
	return []Location{
		{"临时目录", "/private/tmp"},
		{"用户缓存", filepath.Join(home, "Library/Caches")},
		{"应用支持", filepath.Join(home, "Library/Application Support")},
		{"应用容器", filepath.Join(home, "Library/Containers")},
		{"共享容器", filepath.Join(home, "Library/Group Containers")},
		{"Worktree Desk", filepath.Join(home, ".worktree-desk")},
		{"Codex", filepath.Join(home, ".codex")},
		{"Go 依赖", filepath.Join(home, "go/pkg/mod")},
		{"应用程序", "/Applications"},
		{"个人目录", home},
		{"整个内置数据卷", dataVolume},
		{"用户日志", filepath.Join(home, "Library/Logs")},
	}
}

// du deduplicates hard links within a traversal. APFS clones can still
// share blocks, so these totals are for exploration only.
func analyze(ctx context.Context, loc Location, device int32) (Breakdown, error) {
	result := Breakdown{Items: []Directory{}}
	if err := localDirectory(loc.Path, device); err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/du", "-x", "-k", "-d", "1", loc.Path)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	result.Warnings = bytes.Count(stderr.Bytes(), []byte{'\n'})
	found := false
	for line := range strings.SplitSeq(stdout.String(), "\n") {
		raw, path, ok := strings.Cut(line, "\t")
		kb, parseErr := strconv.ParseInt(raw, 10, 64)
		if !ok || parseErr != nil || kb < 0 {
			continue
		}
		if path == loc.Path {
			result.Bytes, found = kb*1024, true
			continue
		}
		if filepath.Dir(path) != loc.Path || filepath.Clean(path) != path {
			continue
		}
		var st unix.Stat_t
		if unix.Lstat(path, &st) != nil || st.Dev != device || st.Mode&unix.S_IFMT != unix.S_IFDIR {
			continue
		}
		result.Items = append(result.Items, Directory{
			Name: filepath.Base(path), Path: path, Bytes: kb * 1024, Folder: true, ModifiedAt: modifiedAt(&st),
		})
	}
	if !found {
		if err == nil {
			err = errors.New("无法读取目录统计")
		}
		return result, fmt.Errorf("%s 扫描失败，检查访问权限后重试 (%w)", loc.Name, err)
	}
	// macOS du -d does not list regular files directly in the chosen folder.
	entries, err := os.ReadDir(loc.Path)
	if err != nil {
		return result, err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		path := filepath.Join(loc.Path, entry.Name())
		var stat unix.Stat_t
		if unix.Lstat(path, &stat) != nil || stat.Dev != device {
			result.Warnings++
			continue
		}
		if stat.Blocks > 0 {
			result.Items = append(result.Items, Directory{
				Name: entry.Name(), Path: path, Bytes: stat.Blocks * 512, ModifiedAt: modifiedAt(&stat),
			})
		}
	}
	sort.Slice(result.Items, func(i, j int) bool { return result.Items[i].Bytes > result.Items[j].Bytes })
	return result, nil
}

func localDirectory(path string, device int32) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	var stat unix.Stat_t
	if err := unix.Lstat(path, &stat); err != nil {
		return err
	}
	if resolved != path || stat.Dev != device || stat.Mode&unix.S_IFMT != unix.S_IFDIR {
		return fmt.Errorf("路径指向链接或其他卷，已跳过 %s", path)
	}
	return nil
}

func openPaths(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-F0n")
	var warnings bytes.Buffer
	command.Stderr = &warnings
	raw, err := command.Output()
	if err != nil || warnings.Len() != 0 {
		return nil, errors.New("无法完整检查文件占用，请稍后重新扫描")
	}
	var paths []string
	for field := range bytes.SplitSeq(raw, []byte{0}) {
		if !bytes.HasPrefix(field, []byte("n/")) {
			continue
		}
		path := strings.TrimPrefix(string(field[1:]), dataVolume)
		if strings.HasPrefix(path, "/tmp/") {
			path = "/private" + path
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func inUse(paths []string, root string) bool {
	prefix := root + "/"
	for _, path := range paths {
		if path == root || strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
