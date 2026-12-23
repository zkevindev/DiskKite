package main

import (
	"path/filepath"
	"testing"
)

func TestPresetsSaveAndDelete(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Disk{home: home}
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
