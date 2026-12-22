package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAppCachesScanAndTrash(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, appSupport := ideBaseDirs(home, runtime.GOOS)
	slackCache := filepath.Join(appSupport, "Slack", "Cache")
	if err := os.MkdirAll(slackCache, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(slackCache, "data_0"), make([]byte, 8192), 0600); err != nil {
		t.Fatal(err)
	}

	d := &Disk{home: home}
	d.appCaches.confirm = func(context.Context, []AppCacheItem, string) (bool, error) { return true, nil }
	var trashed []string
	d.appCaches.trash = func(p string) error {
		trashed = append(trashed, p)
		return os.RemoveAll(p)
	}

	report, err := d.AppCaches(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var targetID string
	for _, item := range report.Items {
		if item.Path == slackCache {
			if !item.Eligible || item.Action != "trash" || item.ID == "" {
				t.Fatalf("expected slack cache eligible for trash: %+v", item)
			}
			targetID = item.ID
		}
	}
	if targetID == "" {
		t.Fatalf("slack cache missing from report: %+v", report.Items)
	}
	res, err := d.TrashAppCaches(context.Background(), []string{targetID})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0] != slackCache || len(trashed) != 1 {
		t.Fatalf("unexpected trash result: %+v", res)
	}
}
