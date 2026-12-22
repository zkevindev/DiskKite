//go:build linux || windows

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zkevindev/DiskKite/internal/scan"
)

func TestUserApplicationReport(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	config, cache := filepath.Join(home, "config"), filepath.Join(home, "cache")
	for key, value := range map[string]string{
		"HOME": home, "USERPROFILE": home, "APPDATA": config, "LocalAppData": cache,
		"XDG_CONFIG_HOME": config, "XDG_CACHE_HOME": cache, "XDG_DATA_HOME": filepath.Join(home, "data"),
	} {
		t.Setenv(key, value)
	}
	a, b := filepath.Join(config, "Demo"), filepath.Join(cache, "Demo")
	for _, dir := range []string{a, b} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	first := filepath.Join(a, "profile")
	if err := os.WriteFile(first, []byte(strings.Repeat("data", 4096)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, filepath.Join(b, "link")); err != nil {
		t.Fatal(err)
	}
	d, err := newDisk()
	if err != nil {
		t.Fatal(err)
	}
	locations := d.Applications()
	if len(locations) != 1 || locations[0].Name != "Demo" || locations[0].Path != a {
		t.Fatal(locations)
	}
	base, err := d.RecordGrowth(t.Context(), "apps", []string{a}, 0)
	if err != nil || len(base.Entries) != 1 {
		t.Fatal(base, err)
	}
	compared, err := d.CompareGrowth(t.Context(), "apps")
	if err != nil || len(compared.Items) != 1 || compared.Items[0].State != "same" || compared.Before == 0 {
		t.Fatal(compared, err)
	}
	one, err := scan.Tree(t.Context(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	two, err := scan.Tree(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, selection := range []string{a, "Demo"} {
		report, err := appReport(t.Context(), d, selection)
		if err != nil || report.App == nil || !report.ReadOnly || len(report.Items) != 2 || report.Bytes <= 0 || report.Warnings != 0 {
			t.Fatal(report, err)
		}
		if report.Bytes != one.Bytes+two.Bytes-two.Items[0].Bytes || report.App.Cache+report.App.Data != report.Bytes {
			t.Fatal(report)
		}
		for _, item := range report.Items {
			if item.Advice.ID != "" || !item.Folder || item.ModifiedAt == 0 {
				t.Fatal(item)
			}
			found := false
			for i, root := range d.Locations() {
				if contains(root.Path, item.Path) {
					rel, _ := filepath.Rel(root.Path, item.Path)
					sub, err := d.Analyze(t.Context(), i, rel)
					if err != nil || !sub.ReadOnly || len(sub.Items) != 1 {
						t.Fatal(sub, err)
					}
					found = true
					break
				}
			}
			if !found {
				t.Fatal("no drill-down root", item)
			}
		}
	}
	if _, err := d.AnalyzeApp(t.Context(), home); err == nil {
		t.Fatal("arbitrary path accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.AnalyzeApp(ctx, a); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := os.Rename(a, a+"-changed"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AnalyzeApp(t.Context(), a); err == nil {
		t.Fatal("stale selection accepted")
	}
}
