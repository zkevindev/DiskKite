package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGrowthCompareAndRestart(t *testing.T) {
	d, root := projectFixture(t)
	ctx := t.Context()
	if _, err := d.CompareGrowth(ctx, "folders"); !errors.Is(err, noBaseline) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d.home, ".diskkite")); !os.IsNotExist(err) {
		t.Fatal("read created storage")
	}
	projectFiles(t, root, "A/a", "B/b", "One/old", "private-name", "Still/unchanged", ".diskkite/ignored")
	d.growthChoice.path = root
	b, err := d.RecordGrowth(ctx, "folders", nil, 0)
	if err != nil || len(b.Entries) != 5 {
		t.Fatal(b, err)
	}
	file := filepath.Join(d.home, ".diskkite", "growth-folders.json")
	data, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(data), "private-name") || strings.Contains(string(data), "ignored") {
		t.Fatal(string(data), err)
	}
	if err := os.Remove(filepath.Join(root, "B", "b")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "One"), filepath.Join(root, "Two")); err != nil {
		t.Fatal(err)
	}
	projectFiles(t, root, "A/added")
	fresh := &Disk{home: d.home}
	r, err := fresh.CompareGrowth(ctx, "folders")
	if err != nil || !r.ReadOnly || r.At != b.At {
		t.Fatal(r, err)
	}
	states := map[string]string{"A": "up", "B": "down", "One": "missing", "Two": "new", "Still": "same"}
	var sum int64
	for _, item := range r.Items {
		if expected, ok := states[item.Name]; ok {
			if expected != item.State {
				t.Fatal(item)
			}
			delete(states, item.Name)
		}
		if item.Delta != item.Bytes-item.Before || fresh.growthPaths[item.Path] != (item.State != "missing") {
			t.Fatal(item)
		}
		sum += item.Delta
	}
	if len(states) != 0 || sum != r.Bytes-r.Before {
		t.Fatal(states, r)
	}
	if _, err = d.RecordGrowth(ctx, "folders", nil, 0); !errors.Is(err, changedBaseline) {
		t.Fatal(err)
	}
	if err = d.ClearGrowth("folders", b.At+1); !errors.Is(err, changedBaseline) {
		t.Fatal(err)
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err = d.RecordGrowth(cancelled, "folders", nil, b.At); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(file); err != nil || string(after) != string(data) {
		t.Fatal("baseline modified by compare or cancelled save", err)
	}
	if err = d.ClearGrowth("folders", b.At); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(file); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, "private-name")); err != nil {
		t.Fatal(err)
	}
}

func TestGrowthProjectScopeAndReplacement(t *testing.T) {
	d, root := projectFixture(t)
	ctx := t.Context()
	projectNode(t, root)
	d.growthChoice.path = root
	b, err := d.RecordGrowth(ctx, "projects", nil, 0)
	if err != nil || len(b.Entries) != 1 {
		t.Fatal(b, err)
	}
	projectFiles(t, root, "src/more", "node_modules/pkg/extra", "other/build/output")
	r, err := d.CompareGrowth(ctx, "projects")
	if err != nil || len(r.Items) != 2 || r.Bytes <= r.Before || r.Items[0].Delta <= 0 || r.Items[1].Delta <= 0 {
		t.Fatal(r, err)
	}
	b, err = d.RecordGrowth(ctx, "projects", nil, b.At)
	if err != nil {
		t.Fatal(err)
	}
	r, err = d.CompareGrowth(ctx, "projects")
	if err != nil || r.Before != r.Bytes || r.At != b.At {
		t.Fatal(r, err)
	}
	if err = os.Rename(root, root+"-old"); err != nil {
		t.Fatal(err)
	}
	projectNode(t, root)
	if _, err = d.CompareGrowth(ctx, "projects"); err == nil {
		t.Fatal("accepted replacement")
	}
}

func TestGrowthBoundaries(t *testing.T) {
	d, root := projectFixture(t)
	ctx := t.Context()
	if _, err := d.GrowthBase("../space"); err == nil {
		t.Fatal("arbitrary path")
	}
	if _, err := d.RecordGrowth(ctx, "folders", nil, 0); err == nil {
		t.Fatal("missing picker")
	}
	if _, err := d.RecordGrowth(ctx, "apps", []string{root}, 0); err == nil {
		t.Fatal("uncatalogued app")
	}
	if _, err := d.RecordGrowth(ctx, "apps", make([]string, 13), 0); err == nil {
		t.Fatal("too many apps")
	}
	projectFiles(t, root, "dir/file")
	d.growthChoice.path = root
	projectFiles(t, d.home, ".diskkite/growth-folders.json")
	if _, err := d.RecordGrowth(ctx, "folders", nil, 0); err == nil {
		t.Fatal("overwrote malformed data")
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(root, filepath.Join(d.home, ".diskkite", "growth-projects.json")); err != nil {
			t.Fatal(err)
		}
		if _, err := d.RecordGrowth(ctx, "projects", nil, 0); err == nil {
			t.Fatal("wrote through link")
		}
	}
}
