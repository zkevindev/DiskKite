package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/zkevindev/DiskKite/internal/scan"
)

func copiesFixture(t *testing.T) (*Disk, map[string]scan.Copy) {
	t.Helper()
	d := testDisk(t)
	root := filepath.Join(d.home, "Downloads")
	d.duplicateChoice.path = root
	d.largeChoice.path = root
	for name, kind := range map[string]byte{"a.txt": 1, "a (1).txt": 1, "a copy.txt": 1, "nested/b.txt": 2, "b 副本.txt": 2, ".hidden/x": 1, "repo/x": 1, "app.app/data": 1} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, bytes.Repeat([]byte{kind}, 1<<20), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "repo", ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := d.DuplicateFiles(t.Context(), 1)
	if err != nil || r.ReadOnly || r.Count != 2 {
		t.Fatal(r, err)
	}
	files := map[string]scan.Copy{}
	for _, g := range r.Groups {
		for _, c := range g.Copies {
			rel, _ := filepath.Rel(root, c.Path)
			files[filepath.ToSlash(rel)] = c
		}
	}
	for _, name := range []string{".hidden/x", "repo/x", "app.app/data"} {
		if files[name].Path == "" || files[name].ID != "" {
			t.Fatal("protected copy", name)
		}
	}
	if !files["a.txt"].Recommended || !files["nested/b.txt"].Recommended || len(d.files.copies) != 5 {
		t.Fatal(files)
	}
	return d, files
}

func TestKeepAndRecoverCopies(t *testing.T) {
	d, f := copiesFixture(t)
	keep := f["a copy.txt"]
	picks := []CopySelection{{f["a.txt"].ID, keep.ID}, {f["a (1).txt"].ID, keep.ID}, {f["b 副本.txt"].ID, f["nested/b.txt"].ID}}
	if _, err := d.ApplyFiles(t.Context(), "store", []string{keep.ID}); err == nil {
		t.Fatal("duplicate used as cache")
	}
	for _, bad := range [][]CopySelection{nil, {{keep.ID, keep.ID}}, {picks[0], picks[0]}, {{keep.ID, f["nested/b.txt"].ID}}, {picks[0], {keep.ID, f["a.txt"].ID}}, {{"../a", keep.ID}}} {
		if _, err := d.StoreDuplicates(t.Context(), bad); err == nil {
			t.Fatal("accepted invalid selection", bad)
		}
	}
	d.files.confirm = func(context.Context, string, []FileRow) (bool, error) { return false, nil }
	if r, err := d.StoreDuplicates(t.Context(), picks); err != nil || !r.Cancelled {
		t.Fatal(r, err)
	}
	if _, err := os.Lstat(d.recoveryRoot()); !os.IsNotExist(err) {
		t.Fatal("cancel created a batch")
	}
	d.files.confirm = func(_ context.Context, action string, rows []FileRow) (bool, error) {
		return action == "duplicate" && len(rows) == 3, nil
	}
	if r, err := d.StoreDuplicates(t.Context(), picks); err != nil || r.Completed != 3 {
		t.Fatal(r, err)
	}
	if _, err := d.StoreDuplicates(t.Context(), picks); err == nil {
		t.Fatal("ticket reused")
	}
	for _, c := range []scan.Copy{keep, f["nested/b.txt"]} {
		if _, err := os.Stat(c.Path); err != nil {
			t.Fatal("keeper is missing", err)
		}
	}
	fresh := testDisk(t)
	fresh.home = d.home
	r, err := fresh.ReviewFiles(t.Context(), true)
	if err != nil || r.Count != 3 {
		t.Fatal(r, err)
	}
	var ids []string
	for _, row := range r.Items {
		if row.Kind != "重复文件" {
			t.Fatal(row)
		}
		if _, err := os.Stat(row.Path); !os.IsNotExist(err) {
			t.Fatal(row)
		}
		ids = append(ids, row.ID)
	}
	if out, err := fresh.ApplyFiles(t.Context(), "restore", ids); err != nil || out.Completed != 3 {
		t.Fatal(out, err)
	}
	for _, row := range r.Items {
		if _, err := os.Stat(row.Path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestChangedKeeperWithOriginalTimestamp(t *testing.T) {
	d, f := copiesFixture(t)
	keep := f["a.txt"]
	source := f["a copy.txt"]
	d.files.confirm = func(context.Context, string, []FileRow) (bool, error) {
		info, err := os.Stat(keep.Path)
		if err != nil {
			return false, err
		}
		if err := os.WriteFile(keep.Path, bytes.Repeat([]byte{7}, 1<<20), 0600); err != nil {
			return false, err
		}
		return true, os.Chtimes(keep.Path, info.ModTime(), info.ModTime())
	}
	r, err := d.StoreDuplicates(t.Context(), []CopySelection{{source.ID, keep.ID}})
	if err != nil || r.Skipped != 1 || r.Completed != 0 {
		t.Fatal(r, err)
	}
	if _, err := os.Stat(source.Path); err != nil {
		t.Fatal("lost source", err)
	}
}

func TestExclusionsSharedAndPersistent(t *testing.T) {
	d, f := copiesFixture(t)
	if _, err := d.SaveExclusions([]string{"nested", "*.TXT", "*.txt", "repo", "app.app", ".hidden"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.StoreDuplicates(t.Context(), []CopySelection{{f["a.txt"].ID, f["a copy.txt"].ID}}); err == nil {
		t.Fatal("ticket survived rule change")
	}
	fresh := &Disk{home: d.home}
	if rules, err := fresh.Exclusions(); err != nil || len(rules) != 5 {
		t.Fatal(rules, err)
	}
	for _, bad := range []string{"../x", "/root", "foo//bar", "[", "**", "D:/data"} {
		if _, err := d.SaveExclusions([]string{bad}); err == nil {
			t.Fatal("invalid rule", bad)
		}
	}
	if r, err := d.LargeFiles(t.Context(), -1, 1); err != nil || r.Count != 0 {
		t.Fatal(r, err)
	}
	if r, err := d.DuplicateFiles(t.Context(), 1); err != nil || r.Count != 0 {
		t.Fatal(r, err)
	}
	if _, err := d.SaveExclusions([]string{"nested/b.txt"}); err != nil {
		t.Fatal(err)
	}
	if r, err := d.DuplicateFiles(t.Context(), 1); err != nil || r.Count != 1 {
		t.Fatal(r, err)
	}
	if _, err := d.SaveExclusions(nil); err != nil {
		t.Fatal(err)
	}
	if r, err := d.DuplicateFiles(t.Context(), 1); err != nil || r.Count != 2 {
		t.Fatal(r, err)
	}
}

func TestDuplicateLocation(t *testing.T) {
	for _, rel := range []string{"../Downloads/z", "Library/Data/foo", "Documents/.secret", "Downloads/Tool.app/a", "Desktop/setup.exe", "Pictures/a.photoslibrary/1", "Documents", "Downloads/a\nb"} {
		if personalLocation(filepath.FromSlash(rel)) {
			t.Fatal("allowed", rel)
		}
	}
	if !personalLocation(filepath.Join("Documents", "合同", "文档.pdf")) {
		t.Fatal("ordinary document blocked")
	}
}

func TestOutsidePersonalRootsIsReadOnly(t *testing.T) {
	d, f := copiesFixture(t)
	prev := CopySelection{f["a.txt"].ID, f["a copy.txt"].ID}
	path := filepath.Join(d.home, "Other")
	if err := os.Rename(d.duplicateChoice.path, path); err != nil {
		t.Fatal(err)
	}
	d.duplicateChoice.path = path
	r, err := d.DuplicateFiles(t.Context(), 1)
	if err != nil || !r.ReadOnly || r.Count != 2 || len(d.files.copies) != 0 {
		t.Fatal(r, err)
	}
	if _, err := d.StoreDuplicates(t.Context(), []CopySelection{prev}); err == nil {
		t.Fatal("stale ticket survived scan")
	}
}

func TestDuplicateMultiFolderAndQuickFolders(t *testing.T) {
	d := testDisk(t)
	dl := filepath.Join(d.home, "Downloads")
	dt := filepath.Join(d.home, "Desktop")
	for _, dir := range []string{dl, dt} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	payload := bytes.Repeat([]byte{9}, 200<<10)
	if err := os.WriteFile(filepath.Join(dl, "report.pdf"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dt, "report 副本.pdf"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	quick := d.DuplicateQuickFolders()
	if len(quick) < 2 {
		t.Fatalf("expected quick folders, got %+v", quick)
	}
	if _, err := d.SetDuplicateFolder(dl); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddDuplicateFolderPath(dt); err != nil {
		t.Fatal(err)
	}
	if got := d.DuplicateFolders(); len(got) != 2 {
		t.Fatalf("expected 2 folders, got %v", got)
	}
	if !d.isAllowedPath(filepath.Join(dt, "report 副本.pdf")) {
		t.Fatal("extra duplicate root path should be allowed for Reveal")
	}
	r, err := d.DuplicateFilesNative(t.Context(), 100<<10)
	if err != nil || r.Count != 1 || r.ReadOnly || len(r.Groups[0].Copies) != 2 {
		t.Fatalf("unexpected cross-folder report: %+v, err=%v", r, err)
	}
	d.RemoveDuplicateFolder(dl)
	if got := d.DuplicateFolders(); len(got) != 1 || got[0] != dt {
		t.Fatalf("removing primary should promote extra, got %v", got)
	}
}

func TestTrashDuplicatesPersonalAndCustomRoot(t *testing.T) {
	d := testDisk(t)
	custom := filepath.Join(d.home, "ExternalArchive")
	if err := os.MkdirAll(filepath.Join(custom, "repo", ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(custom, ".hidden"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(custom, "Tool.app"), 0700); err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{5}, 150<<10)
	for _, rel := range []string{"photo.jpg", "photo (1).jpg", "repo/photo.jpg", ".hidden/photo.jpg", "Tool.app/photo.jpg"} {
		if err := os.WriteFile(filepath.Join(custom, rel), payload, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.SetDuplicateFolder(custom); err != nil {
		t.Fatal(err)
	}
	r, err := d.DuplicateFilesNative(t.Context(), 100<<10)
	if err != nil || r.ReadOnly || r.Count != 1 {
		t.Fatalf("expected actionable custom-folder duplicates, got %+v, err=%v", r, err)
	}
	byRel := map[string]scan.Copy{}
	for _, c := range r.Groups[0].Copies {
		rel, _ := filepath.Rel(custom, c.Path)
		byRel[filepath.ToSlash(rel)] = c
	}
	// Protected paths inside custom folder must remain read-only.
	for _, locked := range []string{"repo/photo.jpg", ".hidden/photo.jpg", "Tool.app/photo.jpg"} {
		if byRel[locked].ID != "" {
			t.Fatalf("expected %s to stay locked, got %+v", locked, byRel[locked])
		}
	}
	keep := byRel["photo.jpg"]
	dup := byRel["photo (1).jpg"]
	if !keep.Recommended || !keep.TrashOnly || dup.ID == "" || !dup.TrashOnly {
		t.Fatalf("unexpected custom copy flags: keep=%+v dup=%+v", keep, dup)
	}
	// StoreDuplicates (DiskKite recovery zone) must reject TrashOnly custom-folder tickets.
	if _, err := d.StoreDuplicates(t.Context(), []CopySelection{{dup.ID, keep.ID}}); err == nil {
		t.Fatal("StoreDuplicates accepted non-recoverable custom folder copy")
	}
	// Cancelled TrashDuplicates must leave files untouched.
	var trashed []string
	d.files.recycle = func(path string) error {
		trashed = append(trashed, path)
		return os.Remove(path)
	}
	d.files.confirm = func(_ context.Context, action string, rows []FileRow) (bool, error) {
		return false, nil
	}
	if out, err := d.TrashDuplicates(t.Context(), []CopySelection{{dup.ID, keep.ID}}); err != nil || !out.Cancelled || len(trashed) != 0 {
		t.Fatalf("cancel failed: %+v %v %v", out, err, trashed)
	}
	// Confirmed TrashDuplicates moves only the selected duplicate and invalidates tickets.
	d.files.confirm = func(_ context.Context, action string, rows []FileRow) (bool, error) {
		return action == "duplicate-trash" && len(rows) == 1, nil
	}
	out, err := d.TrashDuplicates(t.Context(), []CopySelection{{dup.ID, keep.ID}})
	if err != nil || out.Cancelled || out.Completed != 1 || out.Skipped != 0 {
		t.Fatalf("TrashDuplicates failed: %+v %v", out, err)
	}
	if len(trashed) != 1 || trashed[0] != dup.Path {
		t.Fatalf("unexpected trashed paths: %v", trashed)
	}
	if _, err := os.Stat(keep.Path); err != nil {
		t.Fatalf("keeper missing: %v", err)
	}
	if _, err := d.TrashDuplicates(t.Context(), []CopySelection{{dup.ID, keep.ID}}); err == nil {
		t.Fatal("reused expired ticket after TrashDuplicates")
	}
}
