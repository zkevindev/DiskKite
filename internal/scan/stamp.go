package scan

import (
	"errors"
	"os"
	"path/filepath"
)

// Stamp identifies one ordinary file across same-volume renames. Directory
// timestamps change on every move, so compare directory identities only.
type Stamp struct {
	Volume, Inode             uint64
	Modified, Size, Allocated int64
}

func Identify(path string, directory bool) (Stamp, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Stamp{}, err
	}
	if link(info) || directory != info.IsDir() || !owned(info) || (!directory && (!info.Mode().IsRegular() || info.Mode().Perm()&0111 != 0)) {
		return Stamp{}, errors.New("文件类型或权限不符合条件")
	}
	m, err := measure(filepath.Dir(path), filepath.Base(path), info)
	if err != nil {
		return Stamp{}, err
	}
	s := Stamp{Volume: m.device, Inode: m.inode}
	if !directory {
		if m.linked || m.allocated <= 0 || m.inode == 0 {
			return Stamp{}, errors.New("文件标识或链接状态异常")
		}
		s.Size, s.Modified, s.Allocated = info.Size(), info.ModTime().UnixNano(), m.allocated
	}
	return s, nil
}
