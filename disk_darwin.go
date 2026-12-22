package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/zkevindev/DiskKite/internal/scan"
	"golang.org/x/sys/unix"
)

const dataVolume = "/System/Volumes/Data"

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

func modifiedAt(st *unix.Stat_t) int64 {
	return time.Unix(st.Mtim.Sec, st.Mtim.Nsec).UnixMilli()
}

func locations(home string) []Location {
	return []Location{
		{"临时目录", "/private/tmp"},
		{"用户缓存", filepath.Join(home, "Library/Caches")},
		{"应用支持", filepath.Join(home, "Library/Application Support")},
		{"应用容器", filepath.Join(home, "Library/Containers")},
		{"共享容器", filepath.Join(home, "Library/Group Containers")},
		{"下载目录", filepath.Join(home, "Downloads")},
		{"Go 依赖", filepath.Join(home, "go/pkg/mod")},
		{"应用程序", "/Applications"},
		{"个人目录", home},
		{"整个内置数据卷", dataVolume},
		{"用户日志", filepath.Join(home, "Library/Logs")},
	}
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

func analyze(ctx context.Context, loc Location, device int32) (Breakdown, error) {
	if err := localDirectory(loc.Path, device); err != nil {
		return Breakdown{}, err
	}
	tree, err := scan.Tree(ctx, loc.Path, nil)
	if err != nil {
		return Breakdown{}, err
	}
	return rows(loc.Path, tree), nil
}
