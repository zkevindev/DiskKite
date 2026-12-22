package scan

import (
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type Copy struct {
	Path       string `json:"path"`
	ModifiedAt int64  `json:"modifiedAt"`
}

type DuplicateGroup struct {
	Size   int64  `json:"size"`
	Count  int    `json:"count"`
	Copies []Copy `json:"copies"`
}

func (g DuplicateGroup) extra() int64 { return g.Size * int64(g.Count-1) }

type DuplicateReport struct {
	Groups     []DuplicateGroup `json:"groups"`
	Count      int              `json:"count"`
	ExtraBytes int64            `json:"extraBytes"`
	Warnings   int              `json:"warnings"`
	ReadOnly   bool             `json:"readOnly"`
}

type candidate struct {
	name     string
	id       identity
	size     int64
	modified time.Time
}

func (c candidate) matches(info fs.FileInfo) bool {
	return info.Mode().IsRegular() && !link(info) && info.Size() == c.size && info.ModTime().Equal(c.modified)
}

// Validate the opened handle before reading. A concurrent replacement must
// not cause us to read another file or wait for a FIFO writer.
func (c candidate) digest(ctx context.Context, root *os.Root, buf []byte) ([sha256.Size]byte, bool) {
	var sum [sha256.Size]byte
	before, err := root.Lstat(c.name)
	if err != nil || !c.matches(before) {
		return sum, false
	}
	f, err := openCandidate(root, c.name)
	if err != nil {
		return sum, false
	}
	defer f.Close()
	check := func() bool {
		info, err := f.Stat()
		if err != nil || !c.matches(info) {
			return false
		}
		id, err := fileIdentity(f, info)
		return err == nil && id == c.id
	}
	if !check() {
		return sum, false
	}
	h := sha256.New()
	for left := c.size; left > 0; {
		if ctx.Err() != nil {
			return sum, false
		}
		n, err := f.Read(buf[:min(int64(len(buf)), left)])
		if err != nil || n == 0 {
			return sum, false
		}
		h.Write(buf[:n])
		left -= int64(n)
	}
	if !check() {
		return sum, false
	}
	after, err := root.Lstat(c.name)
	if err != nil || !c.matches(after) {
		return sum, false
	}
	current, err := measure(root.Name(), filepath.ToSlash(c.name), after)
	if err != nil || current.identity != c.id {
		return sum, false
	}
	h.Sum(sum[:0])
	return sum, true
}

func Duplicates(ctx context.Context, path string, minimum int) (DuplicateReport, error) {
	var empty DuplicateReport
	if minimum < 1 || minimum > 1<<30 {
		return empty, errors.New("最低大小必须为 1 到 1073741824 MiB")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	sizes := map[int64][]candidate{}
	s := Session{onFile: func(rel string, info fs.FileInfo, m metadata) {
		if info.Size() >= int64(minimum)<<20 {
			sizes[info.Size()] = append(sizes[info.Size()], candidate{filepath.FromSlash(rel), m.identity, info.Size(), info.ModTime()})
		}
	}}
	tree, err := s.Tree(ctx, path, nil)
	if err != nil {
		return empty, err
	}
	if err := CheckPath(path); err != nil {
		return empty, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return empty, err
	}
	defer root.Close()
	r := DuplicateReport{Groups: []DuplicateGroup{}, ReadOnly: true, Warnings: tree.Warnings}
	buf := make([]byte, 256<<10)
	for size, files := range sizes {
		if len(files) < 2 {
			continue
		}
		matches := map[[sha256.Size]byte]*DuplicateGroup{}
		for _, file := range files {
			if err := ctx.Err(); err != nil {
				return empty, err
			}
			sum, ok := file.digest(ctx, root, buf)
			if !ok {
				r.Warnings++
				continue
			}
			g := matches[sum]
			if g == nil {
				g = &DuplicateGroup{Size: size}
				matches[sum] = g
			}
			g.Count++
			if len(g.Copies) < 50 {
				g.Copies = append(g.Copies, Copy{filepath.Join(path, file.name), file.modified.UnixMilli()})
			}
		}
		for _, g := range matches {
			if g.Count < 2 {
				continue
			}
			r.Groups = append(r.Groups, *g)
			r.ExtraBytes += g.extra()
		}
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	sort.Slice(r.Groups, func(i, j int) bool {
		a, b := r.Groups[i], r.Groups[j]
		if a.extra() == b.extra() {
			return a.Copies[0].Path < b.Copies[0].Path
		}
		return a.extra() > b.extra()
	})
	r.Count = len(r.Groups)
	r.Groups = r.Groups[:min(r.Count, 200)]
	return r, nil
}
