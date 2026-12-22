package main

import (
	"context"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/unix"
)

type Item struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Impact     string `json:"impact"`
	Bytes      int64  `json:"bytes"`
	Count      int    `json:"count"`
	Blocked    string `json:"blocked"`
	ModifiedAt int64  `json:"modifiedAt"`
}

type candidate struct {
	Item
	rootInode uint64
	files     []cacheFile
}

type cacheFile struct {
	dir, name string
	inode     uint64
	changed   unix.Timespec
}

const goMarker = "This directory holds cached build artifacts from the Go build system."

var (
	shard       = regexp.MustCompile(`^[0-9a-f]{2}$`)
	goArtifact  = regexp.MustCompile(`^[0-9a-f]{64}-[ad]$`)
	brewArchive = regexp.MustCompile(`^[0-9a-f]{64}--.+\.(tar\.(gz|xz|bz2|zst)|zip|dmg|pkg|bottle\.gz)$`)
	npmFile     = regexp.MustCompile(`^(content-v2/sha512/([0-9a-f]{2}/){2}[0-9a-f]{124}|index-v5/([0-9a-f]{2}/){2}[0-9a-f]{60})$`)
	npmDir      = regexp.MustCompile(`^(content-v2|content-v2/sha512|index-v5)(/[0-9a-f]{2}){0,2}$`)
)

func ownedDir(path string, dev int32) (uint64, error) {
	if err := localDirectory(path, dev); err != nil {
		return 0, err
	}
	var stat unix.Stat_t
	if err := unix.Lstat(path, &stat); err != nil {
		return 0, err
	}
	if stat.Uid != uint32(os.Getuid()) || stat.Mode&0002 != 0 {
		return 0, errors.New("目录所有者或权限异常")
	}
	if _, err := os.Lstat(filepath.Join(path, ".git")); !os.IsNotExist(err) {
		return 0, errors.New("检测到 Git 目录或无法检查工作树")
	}
	return stat.Ino, nil
}

func isGoCache(path string, dev int32) bool {
	// Check the marker without following a symlink or opening a pipe in /tmp.
	marker := filepath.Join(path, "README")
	var stat unix.Stat_t
	if unix.Lstat(marker, &stat) != nil || stat.Dev != dev || stat.Uid != uint32(os.Getuid()) ||
		stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Size > 4096 {
		return false
	}
	fd, err := unix.Open(marker, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NONBLOCK|unix.O_NOFOLLOW_ANY, 0)
	if err != nil {
		return false
	}
	file := os.NewFile(uintptr(fd), marker)
	defer file.Close()
	var prefix [len(goMarker)]byte
	_, err = io.ReadFull(file, prefix[:])
	return err == nil && string(prefix[:]) == goMarker
}

func cacheLocations(ctx context.Context, home, temp string, device int32) ([]Item, int) {
	const goImpact = "下次编译时重新生成，首次构建会更慢。"
	items := []Item{
		{Kind: "go", Name: "Go 构建缓存", Path: filepath.Join(home, "Library/Caches/go-build"), Impact: goImpact},
		{Kind: "brew", Name: "Homebrew 下载包", Path: filepath.Join(home, "Library/Caches/Homebrew/downloads"), Impact: "保留已安装的软件。重装时可能需要重新下载。"},
		{Kind: "npm", Name: "npm 包缓存", Path: filepath.Join(home, ".npm/_cacache"), Impact: "以后安装这些依赖时需要联网重新下载。"},
	}
	// Only look for Go markers one or two levels below the real temp root.
	// Never treat the containing experiment, source checkout or test data as cache.
	skipped := 0
	var discover func(string, int)
	discover = func(root string, depth int) {
		entries, err := os.ReadDir(root)
		if err != nil {
			skipped++
			return
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				return
			}
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			dir := filepath.Join(root, entry.Name())
			var st unix.Stat_t
			if unix.Lstat(dir, &st) != nil || st.Dev != device || st.Uid != uint32(os.Getuid()) || st.Mode&unix.S_IFMT != unix.S_IFDIR {
				skipped++
				continue
			}
			if isGoCache(dir, device) {
				items = append(items, Item{Kind: "temp", Name: "Go 临时构建缓存", Path: dir, Impact: goImpact})
				continue
			}
			if _, err := os.Lstat(filepath.Join(dir, ".git")); depth > 1 && os.IsNotExist(err) {
				discover(dir, depth-1)
			}
		}
	}
	if localDirectory(temp, device) == nil {
		discover(temp, 2)
	} else {
		skipped++
	}
	return items, skipped
}

// Only explicitly recognised files are candidates. Directory names alone
// never grant permission to recursively remove their contents.
func matches(kind, relative string, directory bool, mode uint16) bool {
	switch kind {
	case "brew":
		return !directory && !strings.Contains(relative, "/") && brewArchive.MatchString(relative)
	case "npm":
		if directory {
			return npmDir.MatchString(relative)
		}
		return npmFile.MatchString(relative)
	case "go", "temp":
		part, rest, found := strings.Cut(relative, "/")
		if !shard.MatchString(part) {
			return false
		}
		if !found {
			return directory
		}
		key, child, nested := strings.Cut(rest, "/")
		if !goArtifact.MatchString(key) || !strings.HasPrefix(key, part) {
			return false
		}
		if !nested {
			return !directory || strings.HasSuffix(key, "-d")
		}
		return !directory && strings.HasSuffix(key, "-d") && !strings.Contains(child, "/") &&
			!strings.HasPrefix(child, ".") && mode&0111 != 0
	}
	return false
}

func inspectCache(ctx context.Context, item Item, dev int32) (*candidate, error) {
	ino, err := ownedDir(item.Path, dev)
	if err != nil {
		return nil, err
	}
	if (item.Kind == "go" || item.Kind == "temp") && !isGoCache(item.Path, dev) {
		return nil, errors.New("未找到 Go 构建缓存标记")
	}
	plan := &candidate{Item: item, rootInode: ino}
	var walk func(string) error
	walk = func(relative string) error {
		dir := filepath.Join(item.Path, relative)
		fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW_ANY, 0)
		if err != nil {
			return err
		}
		f := os.NewFile(uintptr(fd), dir)
		defer f.Close()
		var parent unix.Stat_t
		if err := unix.Fstat(fd, &parent); err != nil {
			return err
		}
		if parent.Dev != dev || parent.Uid != uint32(os.Getuid()) || parent.Mode&0002 != 0 {
			return errors.New("目录权限或卷已变化")
		}
		entries, err := f.ReadDir(-1)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			name := entry.Name()
			if name == ".git" {
				return errors.New("缓存中存在 Git 工作树")
			}
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			path := filepath.Join(relative, name)
			var st unix.Stat_t
			if err := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
				if errors.Is(err, unix.ENOENT) {
					continue
				}
				return err
			}
			directory := st.Mode&unix.S_IFMT == unix.S_IFDIR
			if !matches(item.Kind, path, directory, st.Mode) {
				continue
			}
			if st.Dev != dev || st.Uid != uint32(os.Getuid()) {
				return errors.New("包含其他卷或其他用户的文件")
			}
			if directory {
				if err := walk(path); err != nil {
					return err
				}
			} else if st.Mode&unix.S_IFMT == unix.S_IFREG && st.Nlink == 1 && st.Blocks > 0 {
				// A cached executable is stored by its original name below a hash-d
				// directory. Only accept binaries with embedded Go build information.
				if (item.Kind == "go" || item.Kind == "temp") && strings.Contains(relative, "/") {
					if _, err := buildinfo.ReadFile(filepath.Join(dir, name)); err != nil {
						continue
					}
				}
				plan.files = append(plan.files, cacheFile{dir, name, st.Ino, st.Ctim})
				plan.Bytes += st.Blocks * 512
				plan.ModifiedAt = max(plan.ModifiedAt, modifiedAt(&st))
			}
		}
		return nil
	}
	if err := walk(""); err != nil {
		return nil, err
	}
	plan.Count = len(plan.files)
	return plan, nil
}

// Keep a descriptor for the current directory. Recheck the file against
// the scan, then unlink that one directory entry. No shell or recursive rm.
func removeCache(ctx context.Context, plan *candidate, dev int32) (int, error) {
	ino, err := ownedDir(plan.Path, dev)
	if err != nil {
		return 0, err
	}
	if ino != plan.rootInode {
		return 0, errors.New("目录已被替换，请重新扫描")
	}
	if (plan.Kind == "go" || plan.Kind == "temp") && !isGoCache(plan.Path, dev) {
		return 0, errors.New("Go 缓存标记已变化")
	}
	removed := 0
	var current string
	fd := -1
	defer func() {
		if fd >= 0 {
			unix.Close(fd)
		}
	}()
	for _, file := range plan.files {
		if ctx.Err() != nil {
			return removed, ctx.Err()
		}
		if current != file.dir {
			if fd >= 0 {
				unix.Close(fd)
			}
			fd, err = unix.Open(file.dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW_ANY, 0)
			if err != nil {
				return removed, err
			}
			var parent unix.Stat_t
			if err := unix.Fstat(fd, &parent); err != nil {
				return removed, err
			}
			if parent.Dev != dev || parent.Uid != uint32(os.Getuid()) || parent.Mode&0002 != 0 ||
				unix.Fstatat(fd, ".git", &parent, unix.AT_SYMLINK_NOFOLLOW) != unix.ENOENT {
				return removed, errors.New("目录类型或权限已变化")
			}
			current = file.dir
		}
		var st unix.Stat_t
		if err := unix.Fstatat(fd, file.name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			if err == unix.ENOENT {
				continue
			}
			return removed, err
		}
		if st.Dev != dev || st.Uid != uint32(os.Getuid()) || st.Ino != file.inode ||
			st.Ctim != file.changed || st.Nlink != 1 || st.Mode&unix.S_IFMT != unix.S_IFREG {
			continue
		}
		if err := unix.Unlinkat(fd, file.name, 0); err != nil {
			return removed, fmt.Errorf("移除缓存文件失败 (%w)", err)
		}
		removed++
	}
	return removed, nil
}
