package scan

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	preHashChunk     = 4096
	preHashThreshold = preHashChunk * 4
)

type Copy struct {
	ID          string `json:"id,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
	TrashOnly   bool   `json:"trashOnly,omitempty"`
	source      candidate
	Path        string `json:"path"`
	ModifiedAt  int64  `json:"modifiedAt"`
}

type DuplicateGroup struct {
	Digest [sha256.Size]byte `json:"-"`
	Size   int64             `json:"size"`
	Count  int               `json:"count"`
	Copies []Copy            `json:"copies"`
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
	rootIdx  int
	name     string
	id       identity
	size     int64
	modified time.Time
}

func (c candidate) matches(info fs.FileInfo) bool {
	return info.Mode().IsRegular() && !link(info) && info.Size() == c.size && info.ModTime().Equal(c.modified)
}

func (c candidate) hashWith(ctx context.Context, root *os.Root, readFn func(*os.File) ([sha256.Size]byte, bool)) ([sha256.Size]byte, bool) {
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
	sum, ok := readFn(f)
	if !ok || !check() {
		return [sha256.Size]byte{}, false
	}
	after, err := root.Lstat(c.name)
	if err != nil || !c.matches(after) {
		return [sha256.Size]byte{}, false
	}
	current, err := measure(root.Name(), filepath.ToSlash(c.name), after)
	if err != nil || current.identity != c.id {
		return [sha256.Size]byte{}, false
	}
	return sum, true
}

// Fast pre-hash of the first and last 4 KiB to filter out same-size files
// with different contents before reading entire large files.
func (c candidate) preDigest(ctx context.Context, root *os.Root, buf []byte) ([sha256.Size]byte, bool) {
	return c.hashWith(ctx, root, func(f *os.File) ([sha256.Size]byte, bool) {
		var sum [sha256.Size]byte
		if ctx.Err() != nil {
			return sum, false
		}
		h := sha256.New()
		head := buf[:preHashChunk]
		if _, err := io.ReadFull(f, head); err != nil {
			return sum, false
		}
		h.Write(head)
		if ctx.Err() != nil {
			return sum, false
		}
		if _, err := f.Seek(c.size-preHashChunk, io.SeekStart); err != nil {
			return sum, false
		}
		tail := buf[:preHashChunk]
		if _, err := io.ReadFull(f, tail); err != nil {
			return sum, false
		}
		h.Write(tail)
		h.Sum(sum[:0])
		return sum, true
	})
}

// Validate the opened handle before reading. A concurrent replacement must
// not cause us to read another file or wait for a FIFO writer.
func (c candidate) digest(ctx context.Context, root *os.Root, buf []byte) ([sha256.Size]byte, bool) {
	return c.hashWith(ctx, root, func(f *os.File) ([sha256.Size]byte, bool) {
		var sum [sha256.Size]byte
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
		h.Sum(sum[:0])
		return sum, true
	})
}

func normalizeDuplicateRoots(paths []string) ([]string, error) {
	var cleaned []string
	seen := map[string]bool{}
	for _, raw := range paths {
		p := filepath.Clean(strings.TrimSpace(raw))
		if p == "" || seen[p] {
			continue
		}
		if err := CheckPath(p); err != nil {
			return nil, err
		}
		seen[p] = true
		cleaned = append(cleaned, p)
	}
	if len(cleaned) == 0 {
		return nil, errors.New("请先选择查重目录")
	}
	// Preserve order for non-overlapping roots while skipping roots nested inside another selected root.
	byLen := append([]string(nil), cleaned...)
	sort.SliceStable(byLen, func(i, j int) bool { return len(byLen[i]) < len(byLen[j]) })
	kept := map[string]bool{}
	var active []string
	for _, p := range byLen {
		nested := false
		for _, parent := range active {
			rel, err := filepath.Rel(parent, p)
			if err == nil && filepath.IsLocal(rel) {
				nested = true
				break
			}
		}
		if !nested {
			active = append(active, p)
			kept[p] = true
		}
	}
	var ordered []string
	for _, p := range cleaned {
		if kept[p] {
			ordered = append(ordered, p)
		}
	}
	return ordered, nil
}

func Duplicates(ctx context.Context, path string, minimum int, patterns ...string) (DuplicateReport, error) {
	if minimum < 1 || minimum > 1<<30 {
		return DuplicateReport{}, errors.New("最低大小必须为 1 到 1073741824 MiB")
	}
	return DuplicatesMinBytes(ctx, []string{path}, int64(minimum)<<20, patterns...)
}

func DuplicatesMinBytes(ctx context.Context, paths []string, minBytes int64, patterns ...string) (DuplicateReport, error) {
	rules, err := CompileExclusions(patterns)
	if err != nil {
		return DuplicateReport{}, err
	}
	var empty DuplicateReport
	if minBytes < 1 || minBytes > 1<<50 {
		return empty, errors.New("最低大小必须为正整数")
	}
	scanRoots, err := normalizeDuplicateRoots(paths)
	if err != nil {
		return empty, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	sizes := map[int64][]candidate{}
	seenFiles := map[identity]struct{}{}
	sharedSeen := map[identity]struct{}{}
	r := DuplicateReport{Groups: []DuplicateGroup{}, ReadOnly: true}
	for rootIdx, path := range scanRoots {
		idx := rootIdx
		s := Session{Exclude: rules, seen: sharedSeen, onFile: func(rel string, info fs.FileInfo, m metadata) {
			if info.Size() < minBytes {
				return
			}
			if _, dup := seenFiles[m.identity]; dup {
				return
			}
			seenFiles[m.identity] = struct{}{}
			sizes[info.Size()] = append(sizes[info.Size()], candidate{idx, filepath.FromSlash(rel), m.identity, info.Size(), info.ModTime()})
		}}
		tree, err := s.Tree(ctx, path, nil)
		if err != nil {
			return empty, err
		}
		r.Warnings += tree.Warnings
	}
	roots := make([]*os.Root, len(scanRoots))
	for i, path := range scanRoots {
		if err := CheckPath(path); err != nil {
			for j := 0; j < i; j++ {
				_ = roots[j].Close()
			}
			return empty, err
		}
		root, err := os.OpenRoot(path)
		if err != nil {
			for j := 0; j < i; j++ {
				_ = roots[j].Close()
			}
			return empty, err
		}
		roots[i] = root
	}
	defer func() {
		for _, root := range roots {
			if root != nil {
				_ = root.Close()
			}
		}
	}()
	buf := make([]byte, 256<<10)
	preBuf := make([]byte, preHashChunk)
	for size, files := range sizes {
		if len(files) < 2 {
			continue
		}
		var buckets [][]candidate
		if size > preHashThreshold {
			preMap := map[[sha256.Size]byte][]candidate{}
			var preKeys [][sha256.Size]byte
			for _, file := range files {
				if err := ctx.Err(); err != nil {
					return empty, err
				}
				sum, ok := file.preDigest(ctx, roots[file.rootIdx], preBuf)
				if !ok {
					r.Warnings++
					continue
				}
				if _, exists := preMap[sum]; !exists {
					preKeys = append(preKeys, sum)
				}
				preMap[sum] = append(preMap[sum], file)
			}
			for _, k := range preKeys {
				if len(preMap[k]) >= 2 {
					buckets = append(buckets, preMap[k])
				}
			}
		} else {
			buckets = [][]candidate{files}
		}
		for _, bucket := range buckets {
			matches := map[[sha256.Size]byte]*DuplicateGroup{}
			for _, file := range bucket {
				if err := ctx.Err(); err != nil {
					return empty, err
				}
				sum, ok := file.digest(ctx, roots[file.rootIdx], buf)
				if !ok {
					r.Warnings++
					continue
				}
				g := matches[sum]
				if g == nil {
					g = &DuplicateGroup{Size: size, Digest: sum}
					matches[sum] = g
				}
				g.Count++
				if len(g.Copies) < 50 {
					g.Copies = append(g.Copies, Copy{Path: filepath.Join(scanRoots[file.rootIdx], file.name), ModifiedAt: file.modified.UnixMilli(), source: file})
				}
			}
			for _, g := range matches {
				if g.Count < 2 {
					continue
				}
				g.Copies[Preferred(g.Copies)].Recommended = true
				r.Groups = append(r.Groups, *g)
				r.ExtraBytes += g.extra()
			}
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

var copySuffix = regexp.MustCompile(`(?i)(\s*\([0-9]+\)|[ _-]+copy( [0-9]+)?|[ _-]*副本[0-9 ]*)$`)

// Prefer a name without a common copy suffix, then the latest modification,
// then the shortest path. Discovery order breaks exact ties.
func Preferred(copies []Copy) int {
	looksCopied := func(c Copy) bool {
		base := filepath.Base(c.Path)
		return copySuffix.MatchString(strings.TrimSuffix(base, filepath.Ext(base)))
	}
	best := 0
	for i, c := range copies {
		b := copies[best]
		switch {
		case looksCopied(c) != looksCopied(b):
			if !looksCopied(c) {
				best = i
			}
		case c.ModifiedAt != b.ModifiedAt:
			if c.ModifiedAt > b.ModifiedAt {
				best = i
			}
		case len(c.Path) < len(b.Path):
			best = i
		}
	}
	return best
}

func (c Copy) Matches(st Stamp) bool {
	return c.source.id == (identity{st.Volume, st.Inode}) && c.source.size == st.Size && c.source.modified.UnixNano() == st.Modified
}

// Verify a previously identified file through a pinned parent, including
// the opened handle and the current name after reading.
func VerifyDigest(ctx context.Context, path string, st Stamp, want [sha256.Size]byte) bool {
	if CheckPath(path) != nil {
		return false
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return false
	}
	defer root.Close()
	c := candidate{name: filepath.Base(path), id: identity{st.Volume, st.Inode}, size: st.Size, modified: time.Unix(0, st.Modified)}
	sum, ok := c.digest(ctx, root, make([]byte, 256<<10))
	return ok && sum == want
}
