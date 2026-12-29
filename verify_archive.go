package main

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/zkevindev/DiskKite/internal/scan"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const maxVerifyBytes int64 = 1 << 30

var unverified = errors.New("verification incomplete")

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(b []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(b)
}
func fingerprint(ctx context.Context, r io.Reader, size int64) (string, error) {
	if size < 0 || size > maxVerifyBytes {
		return "", unverified
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(contextReader{ctx, r}, size+1))
	if e != nil || n != size {
		return "", unverified
	}
	return string(h.Sum(nil)), nil
}
func digestFile(ctx context.Context, path string) (string, error) {
	if scan.CheckPath(path) != nil {
		return "", unverified
	}
	s, e := os.Lstat(path)
	if e != nil || !s.Mode().IsRegular() {
		return "", unverified
	}
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !os.SameFile(s, info) {
		return "", unverified
	}
	sum, e := fingerprint(ctx, f, s.Size())
	if e != nil {
		return "", e
	}
	after, e := os.Lstat(path)
	if e != nil || !os.SameFile(s, after) || after.Size() != s.Size() || !after.ModTime().Equal(s.ModTime()) {
		return "", unverified
	}
	return sum, nil
}

// A verified duplicate can still be the user's preferred original copy.
var personalName = regexp.MustCompile(`(?i)简历|证件|身份证|护照|合同|发票|证明|病历|银行|工资|照片|相册|备份|资料|教材|课程|学习|教程|书籍|电子书|笔记|私钥|密码|resume|résumé|passport|invoice|contract|tax[ _.-]?return|medical|backup|private[ _.-]?key|password|(^|[ /_.-])cv([ /_.-]|$)|\.(pdf|docx?|xlsx?|pptx?|pages|numbers|key|epub|mobi|heic|png|jpe?g|dng|kdbx|p12|pem|wallet|sqlite|eml)$`)

func verifyArchive(ctx context.Context, path, dir string) (int, bool, error) {
	return compareArchive(ctx, path, dir, nil)
}

// Compare a multiset of regular file contents without extracting anything.
// Names can have different encodings. Multiplicity, sizes and SHA-256 must match.
func compareArchive(ctx context.Context, path, dir string, personal *bool) (int, bool, error) {
	_, suffix, ok := archiveStem(filepath.Base(path))
	if !ok || scan.CheckPath(path) != nil || scan.CheckPath(dir) != nil {
		return 0, false, unverified
	}
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > maxVerifyBytes {
		return 0, false, unverified
	}
	file, e := os.Open(path)
	if e != nil {
		return 0, false, e
	}
	defer file.Close()
	want := map[string]int{}
	sizes := map[int64]bool{}
	var total int64
	count := 0
	add := func(name string, size int64, r io.Reader) error {
		name = strings.TrimPrefix(strings.TrimSuffix(name, "/"), "./")
		if !fs.ValidPath(name) || strings.Contains(name, "\\") {
			return unverified
		}
		if strings.HasPrefix(name, "__MACOSX/") || filepath.Base(name) == ".DS_Store" {
			return nil
		}
		if size < 0 || size > maxVerifyBytes-total {
			return unverified
		}
		if personal != nil && personalName.MatchString(name) {
			*personal = true
		}
		hash, err := fingerprint(ctx, r, size)
		if err != nil {
			return err
		}
		total += size
		count++
		sizes[size] = true
		want[hash]++
		return nil
	}
	switch suffix {
	case ".zip":
		z, err := zip.NewReader(file, st.Size())
		if err != nil || len(z.File) > 10000 {
			return 0, false, unverified
		}
		for _, f := range z.File {
			if f.FileInfo().IsDir() {
				continue
			}
			if !f.Mode().IsRegular() || f.Flags&1 != 0 || f.UncompressedSize64 > uint64(maxVerifyBytes) {
				return 0, false, unverified
			}
			r, e := f.Open()
			if e != nil {
				return 0, false, e
			}
			e = add(f.Name, int64(f.UncompressedSize64), r)
			r.Close()
			if e != nil {
				return 0, false, e
			}
		}
	case ".tar.gz", ".tgz", ".tar.bz2":
		var stream io.Reader
		if suffix == ".tar.bz2" {
			stream = bzip2.NewReader(file)
		} else {
			gz, err := gzip.NewReader(file)
			if err != nil {
				return 0, false, err
			}
			defer gz.Close()
			stream = gz
		}
		bounded := &io.LimitedReader{R: contextReader{ctx, stream}, N: maxVerifyBytes + 16<<20}
		tr := tar.NewReader(bounded)
		for n := 0; ; n++ {
			hdr, e := tr.Next()
			if e == io.EOF {
				break
			}
			if e != nil || n >= 10000 {
				return 0, false, unverified
			}
			if hdr.Typeflag == tar.TypeDir {
				continue
			}
			if hdr.Typeflag != tar.TypeReg {
				return 0, false, unverified
			}
			if e = add(hdr.Name, hdr.Size, tr); e != nil {
				return 0, false, e
			}
		}
		if _, e = io.Copy(io.Discard, bounded); e != nil || bounded.N == 0 {
			return 0, false, unverified
		}
	default:
		return 0, false, unverified
	}
	if count == 0 || total == 0 {
		return 0, false, unverified
	}
	var read int64
	seen := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		seen++
		if seen > 15000 || d.Type()&os.ModeSymlink != 0 || d.Name() == ".git" {
			return unverified
		}
		if d.IsDir() {
			return nil
		}
		info, e := d.Info()
		if e != nil || !info.Mode().IsRegular() {
			return unverified
		}
		if personal != nil && personalName.MatchString(d.Name()) {
			*personal = true
		}
		if !sizes[info.Size()] {
			return nil
		}
		read += info.Size()
		if read > maxVerifyBytes {
			return unverified
		}
		h, e := digestFile(ctx, p)
		if e != nil {
			return e
		}
		if want[h] > 1 {
			want[h]--
		} else {
			delete(want, h)
		}
		return nil
	})
	return count, len(want) == 0, err
}
func archiveGrade(ctx context.Context, t *archiveTicket) string {
	i := &t.item
	if !i.Eligible || i.Kind != "archive" {
		return keep
	}
	personal := personalName.MatchString(filepath.Base(i.Path)) || filepath.Base(filepath.Dir(i.Path)) == "Documents"
	count, same, err := compareArchive(ctx, i.Path, t.folder, &personal)
	if err != nil {
		if t.verified {
			i.Eligible = false
			i.Reason = "已核实的解压内容无法再次确认"
			return keep
		}
		i.Reason = "仅匹配同名目录 · 内容未完整核实"
		return review
	}
	if !same {
		i.Eligible = false
		i.Reason = "解压目录缺少内容或文件已变化"
		return keep
	}
	t.verified = true
	if personal {
		i.Reason = "疑似个人资料或文档，内容虽匹配，仍请确认是否保留原始压缩包"
		return review
	}
	i.Reason = fmt.Sprintf("%d 个普通文件内容均匹配 SHA-256 · 目录结构与元数据未比较", count)
	return recommended
}
