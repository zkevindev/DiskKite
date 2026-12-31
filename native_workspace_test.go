//go:build !classic

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNativeSettingsAndShortcuts(t *testing.T) {
	a := nativeDashboard{disk: testDisk(t), page: settingsPage, limit: 60, loaded: true}
	a.syncConfig(defaultSettings())
	defer a.syncConfig(defaultSettings())
	win := ui.NewTester(a.view, 840, 580)
	click := func(label string) {
		t.Helper()
		if err := win.Click(label); err != nil {
			t.Fatal(label, err, win.Texts())
		}
		win.Frame()
	}
	click("English")
	if !win.HasText("Preferences") {
		t.Fatal(win.Texts())
	}
	click("GB")
	click("Dark")
	cfg, err := a.disk.Settings()
	if err != nil || cfg.Language != "en" || cfg.Theme != "dark" || cfg.Unit != "decimal" || !strings.HasSuffix(nativeSize(1e9), " GB") {
		t.Fatal(cfg, err)
	}
	win.Key(ui.Cmd, ui.KeyK)
	win.Frame()
	if !a.palette {
		t.Fatal("command palette")
	}
	win.Key(0, ui.KeyEscape)
	win.Frame()
	if a.palette {
		t.Fatal("escape")
	}
}
func TestNativeReadOnlyAndPermissions(t *testing.T) {
	d := testDisk(t)
	d.choice.path = d.home
	if err := os.WriteFile(filepath.Join(d.home, "file.txt"), []byte("demo"), 0600); err != nil {
		t.Fatal(err)
	}
	o := scanOptions{source: sourceChoice{mode: chosenMode, path: d.home}}
	p, err := d.loadPage(t.Context(), spacePage, "", o)
	if err != nil || !p.analysis.ReadOnly || len(p.rows) != 1 || p.rows[0].id != "" {
		t.Fatal(p, err)
	}
	if _, err := d.loadPage(t.Context(), spacePage, "..", o); err == nil {
		t.Fatal("escaped chosen root")
	}
	for _, action := range []string{"tools", "manifest", "uninstall", "preset", "evict"} {
		if _, _, err := applyNative(t.Context(), d, action, []string{"invalid"}); err == nil {
			t.Fatal(action)
		}
	}
}
func TestNativeFiltersAndDestinations(t *testing.T) {
	a := nativeDashboard{page: checkupPage, category: "appcaches", limit: 60, grade: 3}
	a.details.apps.Items = []AppCacheItem{
		{Name: "browser", Action: "trash", Group: "browser", ID: "t", Level: review},
		{Name: "cloud", Action: "evict", Group: "icloud", ID: "e", Level: review},
		{Name: "locked", Action: "readonly", Group: "icloud", ID: "l", Level: review},
	}
	a.onlyEligible = true
	for _, cloud := range []bool{false, true} {
		want, action := "t", "appcaches"
		if cloud {
			a.groupFilter = "icloud"
			want, action = "e", "evict"
		}
		rows := a.filtered(a.details.categoryRows("appcaches", "actionable", "", cloud))
		if len(rows) != 1 || rows[0].id != want || a.action() != action {
			t.Fatal(rows, a.action())
		}
	}
	a.resetFilter()
	a.page = spacePage
	if a.action() != "preview" {
		t.Fatal("missing manifest stage")
	}
	a.manifest = []nativeRow{{id: "f"}}
	if a.action() != "manifest" {
		t.Fatal("wrong destination")
	}
	a.reviewMode = "uninstall"
	if a.action() != "uninstall" {
		t.Fatal("wrong uninstall destination")
	}
}
func TestNativeSwitchDuplicateKeeper(t *testing.T) {
	d, f := copiesFixture(t)
	r, err := d.DuplicateFiles(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	a := nativeDashboard{limit: 60, entries: duplicateRows(r), selected: map[string]bool{"old": true}}
	a.extra.copies = r
	a.keepCopy(f["a copy.txt"].ID)
	if len(a.selected) != 1 {
		t.Fatal("stale ID changed the current scan")
	}
	var next, previous string
	for _, g := range r.Groups {
		for _, copy := range g.Copies {
			switch filepath.Base(copy.Path) {
			case "a copy.txt":
				next = copy.ID
			case "a.txt":
				previous = copy.ID
			}
		}
	}
	if next == "" || previous == "" {
		t.Fatal("missing copies")
	}
	a.keepCopy(next)
	if len(a.selected) > 0 {
		t.Fatal("stale checks")
	}

	picks := copyPicks(a.entries, map[string]bool{previous: true, next: true}, 60)
	if len(picks) != 1 || picks[0].ID != previous || picks[0].Keep != next {
		t.Fatal(picks)
	}
}
func TestNativeHistoryAndPresets(t *testing.T) {
	d := testDisk(t)
	if _, err := d.SavePreset("demo", "local", []string{"archives"}); err != nil {
		t.Fatal(err)
	}
	p, err := d.loadPage(t.Context(), presetPage, "", scanOptions{})
	if err != nil || len(p.presets) == 0 || p.presets[len(p.presets)-1].Name != "demo" {
		t.Fatal(p.presets, err)
	}
	for i := 0; i < 3; i++ {
		if _, err := d.loadPage(t.Context(), historyPage, "", scanOptions{historyTab: i}); err != nil {
			t.Fatal(i, err)
		}
	}
}
func TestNativeSelectionOnFilterChange(t *testing.T) {
	a := nativeDashboard{disk: testDisk(t), page: recoveryPage, limit: 60, entries: []nativeRow{{id: "one", title: "one", size: 150}, {id: "two", title: "two", size: 250}, {title: "locked", size: 80}}}
	w := ui.NewTester(a.view, 840, 580)
	if err := w.Click("全选本页"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if len(a.selected) != 2 {
		t.Fatal(a.selected)
	}
	if err := w.Click("仅可选"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if len(a.selected) != 0 || w.HasText("locked") {
		t.Fatal(a.selected, w.Texts())
	}
}

func TestNativeChartAndRecoveryFilters(t *testing.T) {
	var rows []nativeRow
	for i := 0; i <= 10; i++ {
		rows = append(rows, nativeRow{size: int64(i)})
	}
	parts, total := chartSegments(rows)
	if len(parts) != 8 || total != 55 || !parts[7].other || parts[7].row.size != 6 {
		t.Fatal(parts, total)
	}
	a := nativeDashboard{page: recoveryPage}
	a.extra.recovery = &RecoveryStats{Cutoff: 50}
	a.recoveryBatch = "b"
	a.agedOnly = true
	rows = []nativeRow{{id: "1", match: "b", stored: 51}, {id: "2", match: "b", stored: 50}, {id: "3", match: "c", stored: 49}}
	if got := a.filtered(rows); len(got) != 1 || got[0].id != "2" {
		t.Fatal(got)
	}
}

func TestNativeDuplicateGroupedUIAndBatchActions(t *testing.T) {
	d, _ := copiesFixture(t)
	if err := os.MkdirAll(filepath.Join(d.home, "Desktop"), 0700); err != nil {
		t.Fatal(err)
	}
	// 1. Empty state displays quick scan buttons.
	d.duplicateChoice.path = ""
	emptyDash := nativeDashboard{disk: d, page: duplicatePage, limit: 60}
	wEmpty := ui.NewTester(emptyDash.view, 1060, 720)
	for _, label := range []string{"选择要查重的目录", "全部个人目录", "下载目录", "桌面"} {
		if !wEmpty.HasText(label) {
			t.Fatalf("missing empty-state label %q in %v", label, wEmpty.Texts())
		}
	}

	// 2. Active grouped view supports batch select, per-group toggle, type filter, inline keeper switch, and 3 destinations.
	if _, err := d.SetDuplicateFolder(filepath.Join(d.home, "Downloads")); err != nil {
		t.Fatal(err)
	}
	report, err := d.DuplicateFilesNative(t.Context(), 100<<10)
	if err != nil || report.Count != 2 {
		t.Fatal(report, err)
	}
	a := nativeDashboard{disk: d, page: duplicatePage, limit: 60, dupGroupLimit: 40, loaded: true}
	a.extra.copies = report
	a.entries = duplicateRows(report)
	w := ui.NewTester(a.view, 1060, 720)
	for _, label := range []string{"重复组数", "多余副本", "可释放空间", "勾选全部推荐副本", "添加对比目录…"} {
		if !w.HasText(label) {
			t.Fatalf("missing grouped-view text %q in %v", label, w.Texts())
		}
	}
	// Batch select all recommended copies (3 copies across 2 groups).
	if err := w.Click("勾选全部推荐副本"); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if len(a.selected) != 3 {
		t.Fatalf("expected 3 selected copies, got %v", a.selected)
	}
	if !w.HasText("核对移入回收区…") || !w.HasText("移到系统回收站…") {
		t.Fatalf("expected both recovery and trash buttons: %v", w.Texts())
	}
	// Switch type filter to Images -> clears selection and hides .txt groups.
	if err := w.Click("图片"); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if len(a.selected) != 0 || !w.HasText("暂无匹配的重复文件") {
		t.Fatalf("type filter did not filter/clear selection: sel=%v texts=%v", a.selected, w.Texts())
	}
	// Switch back to All and toggle group 1 copies.
	if err := w.Click("全部"); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if err := w.Click("勾选本组副本 1"); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if len(a.selected) != 2 {
		t.Fatalf("expected 2 copies selected in group 1, got %v", a.selected)
	}
	// Inline "设为保留" switches keeper inside group and clears selection.
	if err := w.Click("设为保留 a copy.txt"); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if len(a.selected) != 0 {
		t.Fatalf("inline keeper switch must clear selection, got %v", a.selected)
	}

	// 3. TrashOnly custom-folder copies hide recovery button and promote System Trash.
	custom := filepath.Join(d.home, "CustomMedia")
	if err := os.MkdirAll(custom, 0700); err != nil {
		t.Fatal(err)
	}
	blob := make([]byte, 150<<10)
	blob[0] = 7
	for _, name := range []string{"clip.mp4", "clip (1).mp4"} {
		if err := os.WriteFile(filepath.Join(custom, name), blob, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.SetDuplicateFolder(custom); err != nil {
		t.Fatal(err)
	}
	customReport, err := d.DuplicateFilesNative(t.Context(), 100<<10)
	if err != nil || customReport.Count != 1 {
		t.Fatal(customReport, err)
	}
	a2 := nativeDashboard{disk: d, page: duplicatePage, limit: 60, dupGroupLimit: 40, loaded: true}
	a2.extra.copies = customReport
	a2.entries = duplicateRows(customReport)
	w2 := ui.NewTester(a2.view, 1060, 720)
	if err := w2.Click("勾选全部推荐副本"); err != nil {
		t.Fatal(err, w2.Texts())
	}
	w2.Frame()
	if w2.HasText("核对移入回收区…") || !w2.HasText("移到系统回收站…") || !w2.HasText("仅回收站") {
		t.Fatalf("expected trash-only action bar for custom folder: %v", w2.Texts())
	}
}
