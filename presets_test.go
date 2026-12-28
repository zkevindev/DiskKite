package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPresetsSaveAndDelete(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Disk{home: home}
	if mods := d.PresetModules(); len(mods) < 8 {
		t.Fatalf("expected preset modules from registry, got %d", len(mods))
	}
	list, err := d.Presets()
	if err != nil || len(list) != 3 {
		t.Fatalf("expected 3 built-in presets, got %d err=%v", len(list), err)
	}
	list, err = d.SavePreset("发版前整理", "清理安装包与缓存", []string{"installers", "archives"})
	if err != nil || len(list) != 4 {
		t.Fatalf("expected 4 presets after save, got %d err=%v", len(list), err)
	}
	customID := list[3].ID
	list, err = d.DeletePreset(customID)
	if err != nil || len(list) != 3 {
		t.Fatalf("expected 3 presets after delete, got %d err=%v", len(list), err)
	}
}

func TestPresetUnifiedReviewAndClean(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	downloads := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(downloads, 0755); err != nil {
		t.Fatal(err)
	}
	// Seed a leftover installer (.dmg >= 1 MiB) and an unpacked archive (.zip >= 1 MiB + sibling folder)
	dmgPath := filepath.Join(downloads, "DemoApp-1.0.dmg")
	if err := os.WriteFile(dmgPath, make([]byte, 2<<20), 0644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(downloads, "release-pack.zip")
	if err := os.WriteFile(zipPath, make([]byte, 6<<20), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(downloads, "release-pack"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(downloads, "release-pack", "readme.txt"), []byte("unpacked"), 0644); err != nil {
		t.Fatal(err)
	}

	d := &Disk{home: home}
	presets, err := d.SavePreset("测试方案", "安装包+压缩包", []string{"installers", "archives"})
	if err != nil {
		t.Fatal(err)
	}
	customID := presets[len(presets)-1].ID

	ctx := t.Context()
	review, err := d.ReviewPreset(ctx, customID)
	if err != nil {
		t.Fatal(err)
	}
	if review.TotalCount != 2 || len(review.Groups) != 2 {
		t.Fatalf("expected 2 items across 2 groups, got count=%d groups=%d (%+v)", review.TotalCount, len(review.Groups), review.Groups)
	}

	var ids []string
	for _, g := range review.Groups {
		for _, it := range g.Items {
			ids = append(ids, it.ID)
		}
	}

	// Reject unknown ticket
	if _, err := d.ExecutePresetClean(ctx, []string{"bogus-id"}); err == nil {
		t.Fatal("expected error for unknown ticket")
	}

	// Verify cancellation keeps tickets untouched until confirmed
	confirmCalls := 0
	allow := false
	d.presetReview.confirm = func(_ context.Context, name string, items []PresetReviewItem) (bool, error) {
		confirmCalls++
		if name != "测试方案" || len(items) != 2 {
			t.Fatalf("unexpected confirm args: name=%q len=%d", name, len(items))
		}
		return allow, nil
	}
	var trashed []string
	mockTrash := func(p string) error {
		trashed = append(trashed, p)
		return os.Remove(p)
	}
	d.installers.trash = mockTrash
	d.archives.trash = mockTrash

	res, err := d.ExecutePresetClean(ctx, ids)
	if err != nil || !res.Cancelled || len(trashed) != 0 {
		t.Fatalf("expected clean cancellation, got res=%+v err=%v trashed=%v", res, err, trashed)
	}

	// Confirm unified clean — must execute both modules with only 1 new confirm dialog
	allow = true
	res, err = d.ExecutePresetClean(ctx, ids)
	if err != nil || res.Cancelled {
		t.Fatalf("expected successful preset clean, got res=%+v err=%v", res, err)
	}
	if confirmCalls != 2 || len(res.Moved) != 2 || len(res.Skipped) != 0 || len(res.Modules) != 2 {
		t.Fatalf("unexpected clean result: confirms=%d res=%+v", confirmCalls, res)
	}

	// Replaying used tickets must fail
	if _, err := d.ExecutePresetClean(ctx, ids); err == nil {
		t.Fatal("expected stale ticket error on replay")
	}
}
