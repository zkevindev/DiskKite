package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zkevindev/DiskKite/internal/scan"
)

type copyTicket struct {
	file   cacheTicket
	digest [sha256.Size]byte
	group  int
}

type CopySelection struct {
	ID   string `json:"id"`
	Keep string `json:"keep"`
}

func (d *Disk) ChooseDuplicateFolder() (Location, error) {
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	loc, err := d.duplicateChoice.pickDirectory("选择查重目录")
	if loc.Path != "" {
		d.files.copies = nil
	}
	return loc, err
}

// Never extend the write scope to arbitrary picker roots. Restrict moves to
// visible personal files, outside packages, hidden paths and managed data.
func duplicateLocation(rel string) bool {
	if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || !utf8.ValidString(rel) || strings.IndexFunc(rel, unicode.IsControl) >= 0 {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 || len(parts[len(parts)-1]) > 251 {
		return false
	}
	switch parts[0] {
	case "Desktop", "Documents", "Downloads", "Pictures", "Music", "Movies", "Videos":
	default:
		return false
	}
	for _, part := range parts[1:] {
		if strings.HasPrefix(part, ".") || strings.Contains(part, ":") {
			return false
		}
		switch strings.ToLower(filepath.Ext(part)) {
		case ".app", ".bundle", ".framework", ".photoslibrary", ".photolibrary", ".musiclibrary", ".logicx", ".pages", ".key", ".numbers", ".rtfd", ".xcodeproj", ".pkg", ".exe", ".dll", ".msi", ".bat", ".cmd", ".lnk":
			return false
		}
	}
	return true
}

func (d *Disk) copyFile(path string) (cacheTicket, error) {
	rel, err := filepath.Rel(d.home, path)
	if err != nil || !duplicateLocation(rel) {
		return cacheTicket{}, staleFiles
	}
	parent, err := d.checkedDir(filepath.Dir(path))
	if err != nil {
		return cacheTicket{}, staleFiles
	}
	st, err := scan.Identify(path, false)
	if err != nil || parent.Volume != st.Volume {
		return cacheTicket{}, staleFiles
	}
	return cacheTicket{record: recoveryRecord{Relative: rel, File: st, Parent: parent, Duplicate: true},
		row: FileRow{Path: path, Kind: "重复文件", ModifiedAt: st.Modified / 1e6, Bytes: st.Allocated}}, nil
}

func (d *Disk) DuplicateFiles(ctx context.Context, minimum int) (scan.DuplicateReport, error) {
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	s.copies = nil
	s.generation++
	path := d.duplicateChoice.current()
	if path == "" {
		return scan.DuplicateReport{}, errors.New("请先选择查重目录")
	}
	rules, err := d.Exclusions()
	if err != nil {
		return scan.DuplicateReport{}, err
	}
	r, err := scan.Duplicates(ctx, path, minimum, rules...)
	if err != nil {
		return scan.DuplicateReport{}, err
	}
	tickets := map[string]copyTicket{}
	for i, g := range r.Groups {
		// A truncated group has no complete review surface.
		if g.Count != len(g.Copies) {
			continue
		}
		var eligible []scan.Copy
		type match struct {
			index  int
			ticket cacheTicket
		}
		var matches []match
		for j, c := range g.Copies {
			if err := ctx.Err(); err != nil {
				return scan.DuplicateReport{}, err
			}
			t, err := d.copyFile(c.Path)
			if err != nil || !c.Matches(t.record.File) {
				continue
			}
			eligible = append(eligible, c)
			matches = append(matches, match{j, t})
		}
		if len(eligible) < 2 {
			continue
		}
		preferred := matches[scan.Preferred(eligible)].index
		for j := range g.Copies {
			g.Copies[j].Recommended = j == preferred
		}
		for _, m := range matches {
			c := &g.Copies[m.index]
			t := m.ticket
			c.ID = fmt.Sprintf("copy-%d-%d", s.generation, len(tickets))
			tickets[c.ID] = copyTicket{t, g.Digest, i}
			r.ReadOnly = false
		}
	}
	if err := ctx.Err(); err != nil {
		return scan.DuplicateReport{}, err
	}
	s.copies = tickets
	return r, nil
}

// The webview supplies only ephemeral IDs. Require one consistent, distinct
// keeper per group and reject the whole selection before confirmation if stale.
func (d *Disk) StoreDuplicates(ctx context.Context, picks []CopySelection) (FileOutcome, error) {
	s := &d.files
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(picks) == 0 || len(picks) > maxFiles {
		return FileOutcome{}, staleFiles
	}
	seen := map[string]bool{}
	chosen := map[int]string{}
	var files []cacheTicket
	var keepers []copyTicket
	for _, pick := range picks {
		a, ok := s.copies[pick.ID]
		b, found := s.copies[pick.Keep]
		if !ok || !found || seen[pick.ID] || pick.ID == pick.Keep || a.group != b.group || a.digest != b.digest || a.file.record.File.Inode == b.file.record.File.Inode {
			return FileOutcome{}, staleFiles
		}
		if prev, ok := chosen[a.group]; ok && prev != pick.Keep {
			return FileOutcome{}, staleFiles
		}
		seen[pick.ID] = true
		chosen[a.group] = pick.Keep
		files = append(files, a.file)
		keepers = append(keepers, b)
	}
	return d.applyBatch(ctx, "duplicate", files, keepers)
}

func (d *Disk) verifyPair(ctx context.Context, source cacheTicket, keeper copyTicket, busy func(string) bool) bool {
	check := func(t cacheTicket) bool {
		current, err := d.copyFile(t.row.Path)
		return err == nil && current.record == t.record
	}
	for _, t := range []cacheTicket{source, keeper.file} {
		if !check(t) || busy(t.row.Path) || !scan.VerifyDigest(ctx, t.row.Path, t.record.File, keeper.digest) {
			return false
		}
	}
	return ctx.Err() == nil && check(source) && check(keeper.file)
}
