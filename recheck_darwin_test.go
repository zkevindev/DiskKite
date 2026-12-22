package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppSummaryAndLastMinuteChanges(t *testing.T) {
	d := sampleTrash(t)
	root := filepath.Join(d.home, "Library/Containers/org.example.test")
	logs := filepath.Join(root, "Data/Library/Logs")
	for _, name := range []string{"one.log", "two.log", "three.log", "Plugin.app/private.log", ".hidden/hidden.log"} {
		oldSample(t, filepath.Join(logs, name))
	}
	oldSample(t, filepath.Join(root, "Data/Documents/log/private.log"))
	summary, err := d.assess(t.Context(), d.beginReview(), Breakdown{App: &AppUsage{}, Items: []Directory{
		{Name: "应用容器", Path: root, Folder: true, Bytes: 6 * 4096},
	}})
	if err != nil {
		t.Fatal(err)
	}
	advice := summary.Items[0].Advice
	if advice.Count != 3 || advice.State != "partial" {
		t.Fatal(advice)
	}
	files, err := d.PreviewTrash([]string{advice.ID})
	if err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(files[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	put(t, files[1].Path, "edited")
	receipt, err := d.TrashSelected(t.Context(), []string{files[0].ID, files[1].ID, files[2].ID})
	if err != nil || receipt.Moved != 1 || receipt.Skipped != 2 {
		t.Fatal(receipt, err)
	}
	for _, file := range files[:2] {
		if _, err := os.Stat(file.Path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(files[2].Path); !os.IsNotExist(err) {
		t.Fatal("expected eligible sample to move")
	}
}
