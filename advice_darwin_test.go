package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func oldSample(t *testing.T, path string) {
	t.Helper()
	put(t, path, "test file")
	stamp := time.Now().Add(-32 * 24 * time.Hour)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
}

func analyzeHome(t *testing.T, d *Disk, relative string) map[string]Advice {
	t.Helper()
	for i, loc := range d.Locations() {
		if loc.Path != d.home {
			continue
		}
		result, err := d.Analyze(t.Context(), i, relative)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]Advice{}
		for _, item := range result.Items {
			got[item.Name] = item.Advice
		}
		return got
	}
	t.Fatal("missing home")
	return nil
}

func sampleTrash(t *testing.T) *Disk {
	t.Helper()
	d := sandbox(t)
	d.confirmTrash = func(context.Context, []trashFile) (bool, error) { return true, nil }
	d.trash = func(batch string) error {
		if !beneath(batch, d.home) {
			t.Fatal("outside test home")
		}
		return os.Rename(batch, filepath.Join(d.temp, filepath.Base(batch)))
	}
	return d
}

func TestAnalysisOnlyMovesChosenFiles(t *testing.T) {
	d := sampleTrash(t)
	rel := wechatRoot + "/Data/Documents"
	docs := filepath.Join(d.home, rel)
	for _, path := range []string{"xwechat_files/account/cache/mm_20260101.xlog", "app_data/log/mm_20260101.xlog", "app_data/log/mm_20260102.xlog", "app_data/log/old.mmap", "app_data/config/main.db", "log/LiteAV_C_20260101.clog", "cacheDir/UUID", "TPReportPluginCache/cacheInfo", "mmkv/file", "Caches/photo.jpg"} {
		oldSample(t, filepath.Join(docs, path))
	}
	put(t, filepath.Join(docs, "app_data/log/mm_20260103.xlog"), "recent")
	rows := analyzeHome(t, d, rel)
	if rows["app_data"].State != "partial" || rows["app_data"].Count != 2 || rows["log"].Count != 1 {
		t.Fatal(rows)
	}
	for name, r := range rows {
		if name != "app_data" && name != "log" && r.ID != "" {
			t.Fatal(name, r)
		}
	}
	id := rows["app_data"].ID
	files, err := d.PreviewTrash([]string{id})
	if err != nil || len(files) != 2 || rows["app_data"].Bytes != files[0].Bytes+files[1].Bytes {
		t.Fatal(err, files)
	}
	if _, err := d.PreviewTrash([]string{id, id}); err == nil {
		t.Fatal("duplicate selection")
	}
	for _, ids := range [][]string{nil, {docs}, {id}, {files[0].ID, files[0].ID}, {files[0].ID, "injected"}} {
		if _, err := d.TrashSelected(t.Context(), ids); err == nil {
			t.Fatal("accepted", ids)
		}
	}
	approve := false
	d.confirmTrash = func(_ context.Context, selected []trashFile) (bool, error) {
		if len(selected) != 1 || selected[0].Path != files[1].Path {
			t.Fatal(selected)
		}
		return approve, nil
	}
	chosen := []string{files[1].ID}
	if receipt, err := d.TrashSelected(t.Context(), chosen); err != nil || !receipt.Cancelled || lastCleanup(d.home) != 0 {
		t.Fatal(receipt, err)
	}
	if _, err := os.Stat(files[1].Path); err != nil {
		t.Fatal(err)
	}
	approve = true
	receipt, err := d.TrashSelected(t.Context(), chosen)
	if err != nil || receipt.Moved != 1 || receipt.Skipped != 0 || receipt.Bytes != files[1].Bytes || lastCleanup(d.home) == 0 {
		t.Fatal(receipt, err)
	}
	if _, err := os.Stat(files[1].Path); !os.IsNotExist(err) {
		t.Fatal("file still present")
	}
	for _, path := range []string{files[0].Path, filepath.Join(docs, "app_data/config/main.db"), filepath.Join(d.temp, receipt.Folder, rel, "app_data/log", filepath.Base(files[1].Path))} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.TrashSelected(t.Context(), chosen); err == nil {
		t.Fatal("stale selection")
	}
}

func TestReviewRechecksAndRollsBack(t *testing.T) {
	d := sampleTrash(t)
	dir := filepath.Join(d.home, "Library/Logs/Example")
	samples := []string{"opened.log", "changed.log", "one.log", "two.log"}
	for _, name := range samples {
		oldSample(t, filepath.Join(dir, name))
	}
	getIDs := func() []string {
		rows := analyzeHome(t, d, "Library/Logs")
		files, err := d.PreviewTrash([]string{rows["Example"].ID})
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, f := range files {
			ids = append(ids, f.ID)
		}
		return ids
	}
	stale := getIDs()
	ids := getIDs()
	if _, err := d.TrashSelected(t.Context(), stale); err == nil {
		t.Fatal("stale selection")
	}
	active, err := os.Open(filepath.Join(dir, samples[0]))
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close()
	put(t, filepath.Join(dir, samples[1]), "replacement")
	oldSample(t, filepath.Join(dir, "new.log"))
	d.trash = func(string) error { return errors.New("simulated trash failure") }
	if _, err := d.TrashSelected(t.Context(), ids); err == nil {
		t.Fatal("expected simulated failure")
	}
	for _, name := range samples {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if lastCleanup(d.home) != 0 {
		t.Fatal("failure marked successful")
	}
	rows := analyzeHome(t, d, "Library/Logs/Example")
	if rows[samples[0]].State != "busy" || rows[samples[1]].ID != "" {
		t.Fatal(rows)
	}
	ids = getIDs()
	other := dir + ".saved"
	if err := os.Rename(dir, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, dir); err != nil {
		t.Fatal(err)
	}
	receipt, err := d.TrashSelected(t.Context(), ids)
	if err != nil || receipt.Skipped != len(ids) || receipt.Moved > 0 {
		t.Fatal(receipt, err)
	}
}

func TestOnlyRecognizedSafeCaches(t *testing.T) {
	d := sampleTrash(t)
	rel := wecomRoot + "/Data/Documents/cefcache"
	base := filepath.Join(d.home, rel)
	entry := "0123456789abcdef_0"
	for _, path := range []string{"Default/Cache/Cache_Data/" + entry, "Code Cache/js/" + entry, "Default/Service Worker/CacheStorage/" + entry, "Default/Cache/Cache_Data/index", "Other/.git/config", "Other/Cache/Cache_Data/" + entry, "Accounts/Cache/Cache_Data/" + entry, "Local Storage/Cache/Cache_Data/" + entry} {
		oldSample(t, filepath.Join(base, path))
	}
	if err := os.Link(filepath.Join(base, "Accounts/Cache/Cache_Data", entry), filepath.Join(base, "shared")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "Code Cache"), filepath.Join(base, "Backup")); err != nil {
		t.Fatal(err)
	}
	rows := analyzeHome(t, d, rel)
	if rows["Default"].Count != 1 || rows["Code Cache"].Count != 1 {
		t.Fatal(rows)
	}
	for name, row := range rows {
		if name != "Default" && name != "Code Cache" && row.ID != "" {
			t.Fatal(name, row)
		}
	}
	other := filepath.Join(d.home, "Documents/Library/Logs")
	oldSample(t, filepath.Join(other, "user.log"))
	if analyzeHome(t, d, "Documents/Library/Logs")["user.log"].ID != "" {
		t.Fatal("matched lookalike")
	}
	oldSample(t, filepath.Join(d.home, "Library/Caches/Homebrew/downloads", strings.Repeat("a", 64)+"--sample.zip"))
	if analyzeHome(t, d, "Library/Caches")["Homebrew"].Count != 1 {
		t.Fatal("missed old brew archive")
	}
}

func TestTypeReviewUsesOnlyCurrentEligibleFiles(t *testing.T) {
	d := sampleTrash(t)
	root := filepath.Join(d.home, "Library/Logs")
	for i := range 12 {
		put(t, filepath.Join(root, "Recent", string(rune('a'+i))+".log"), strings.Repeat("x", 65536))
	}
	for _, name := range []string{"A/old.log", "B/other.LOG", "A/old.log.gz", "A/settings.db"} {
		oldSample(t, filepath.Join(root, name))
	}
	var index int
	for i, loc := range d.Locations() {
		if loc.Path == root {
			index = i
			break
		}
	}
	b, err := d.Analyze(t.Context(), index, "")
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]FileType{}
	for _, group := range b.FileTypes {
		types[group.Kind] = group
	}
	logs := types["logs"]
	if logs.Count != 14 || logs.Advice == nil || logs.Advice.Count != 2 || logs.Advice.State != "partial" || types["databases"].Advice != nil {
		t.Fatal(types)
	}
	for _, f := range logs.Largest {
		if filepath.Dir(f.Path) != filepath.Join(root, "Recent") {
			t.Fatal(f)
		}
	}
	archive := types["archives"].Advice
	if archive == nil || archive.State != "ready" || archive.Count != 1 {
		t.Fatal(archive)
	}
	id := logs.Advice.ID
	files, err := d.PreviewTrash([]string{id})
	if err != nil || len(files) != 2 || files[0].Bytes+files[1].Bytes != logs.Advice.Bytes {
		t.Fatal(err, files)
	}
	var rowID string
	for _, item := range b.Items {
		if item.Name == "A" {
			rowID = item.Advice.ID
		}
	}
	if rowID == "" {
		t.Fatal("missing row")
	}
	for _, ids := range [][]string{{id, id}, {id, rowID}, {rowID, id}, {id, "logs"}, {files[0].ID}} {
		if _, err := d.PreviewTrash(ids); !errors.Is(err, errSelection) {
			t.Fatal(ids, err)
		}
	}
	if all, err := d.PreviewTrash([]string{id, archive.ID}); err != nil || len(all) != 3 {
		t.Fatal(err, all)
	}
	if _, err := d.TrashSelected(t.Context(), []string{id}); !errors.Is(err, errSelection) {
		t.Fatal(err)
	}
	for _, f := range files {
		if fileKind(f.Path) != "logs" || filepath.Base(filepath.Dir(f.Path)) == "Recent" {
			t.Fatal(f)
		}
	}
	result, err := d.TrashSelected(t.Context(), []string{files[0].ID})
	if err != nil || result.Moved != 1 {
		t.Fatal(err, result)
	}
	for _, path := range []string{files[1].Path, filepath.Join(root, "A/old.log.gz"), filepath.Join(root, "A/settings.db"), filepath.Join(root, "Recent/a.log")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.PreviewTrash([]string{id}); !errors.Is(err, errSelection) {
		t.Fatal(err)
	}
	b, err = d.Analyze(t.Context(), index, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range b.FileTypes {
		if g.Kind == "logs" {
			id = g.Advice.ID
		}
	}
	d.choice.path = root
	chosen, err := d.AnalyzeChosen(t.Context(), "")
	if err != nil || !chosen.ReadOnly {
		t.Fatal(err)
	}
	for _, g := range chosen.FileTypes {
		if g.Advice != nil {
			t.Fatal(g)
		}
	}
	if _, err := d.PreviewTrash([]string{id}); !errors.Is(err, errSelection) {
		t.Fatal(err)
	}
}
