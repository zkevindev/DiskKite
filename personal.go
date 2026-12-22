package main

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zkevindev/DiskKite/internal/scan"
)

// Never extend the write scope to arbitrary picker roots. Restrict moves to
// visible personal files, outside packages, hidden paths and managed data.
func personalLocation(rel string) bool {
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

func (d *Disk) personalFile(path string) (cacheTicket, error) {
	rel, err := filepath.Rel(d.home, path)
	if err != nil || !personalLocation(rel) {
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
	return cacheTicket{record: recoveryRecord{Relative: rel, File: st, Parent: parent},
		row: FileRow{Path: path, ModifiedAt: st.Modified / 1e6, Bytes: st.Allocated}}, nil
}
