//go:build !classic

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeSelection(t *testing.T) {
	rows := []nativeRow{{id: "A", size: 1}, {id: "A", size: 1}, {size: 5}, {id: "B", size: 7}}
	ids, size := selectedNative(rows, map[string]bool{"A": true, "": true, "B": true, "filtered": true}, 3)
	if len(ids) != 1 || ids[0] != "A" || size != 1 {
		t.Fatal(ids, size)
	}
	detail := checkupDetails{ide: IDECacheReport{Items: []IDECacheItem{{ID: "protected", Level: keep}}}}
	locked := detail.rows("idecaches", keep, "")
	if len(locked) != 1 || locked[0].id != "" {
		t.Fatal(locked)
	}
}

func TestNativeCacheRoundTrip(t *testing.T) {
	d := testDisk(t)
	path := sampleCache(t, d)
	ctx := t.Context()
	current := func(page int) []string {
		t.Helper()
		rows, _, err := d.nativeFiles(ctx, page, "")
		if err != nil || len(rows) != 1 || rows[0].id == "" {
			t.Fatal(rows, err)
		}
		return []string{rows[0].id}
	}
	stale, ids := current(cachePage), current(cachePage)
	if _, _, err := applyNative(ctx, d, "store", stale); err == nil {
		t.Fatal("expired ticket")
	}
	confirm := d.files.confirm
	d.files.confirm = nil
	if _, _, err := applyNative(ctx, d, "store", ids); err == nil {
		t.Fatal("missing native window")
	}
	d.files.confirm = func(context.Context, string, []FileRow) (bool, error) { return false, nil }
	if _, cancelled, err := applyNative(ctx, d, "store", ids); err != nil || !cancelled {
		t.Fatal(cancelled, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	d.files.confirm = confirm
	if _, cancelled, err := applyNative(ctx, d, "store", ids); err != nil || cancelled {
		t.Fatal(cancelled, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, cancelled, err := applyNative(ctx, d, "restore", current(recoveryPage)); err != nil || cancelled {
		t.Fatal(cancelled, err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Size() != 16384 {
		t.Fatal(fi, err)
	}
}

func TestNativePortConfirmation(t *testing.T) {
	d := testDisk(t)
	ctx := t.Context()
	p := portOwner{pid: 777001, start: 123, path: filepath.Join(d.home, "node"), own: true}
	row := PortRow{Protocol: "TCP", Address: "127.0.0.1", Port: 8080, PID: p.pid, owner: p}
	d.ports.scan = func(context.Context) ([]PortRow, error) { return []PortRow{row}, nil }
	stopped := 0
	d.ports.stop = func(portOwner) error { stopped++; return nil }
	allow := false
	d.ports.confirm = func(context.Context, []PortRow) (bool, error) { return allow, nil }
	r, err := d.ListeningPorts(ctx)
	if err != nil || len(r.Items) != 1 || r.Items[0].ID == "" {
		t.Fatal(r, err)
	}
	ids := []string{r.Items[0].ID}
	if _, cancelled, err := applyNative(ctx, d, "end", ids); err != nil || !cancelled || stopped != 0 {
		t.Fatal(cancelled, err, stopped)
	}
	allow = true
	if _, cancelled, err := applyNative(ctx, d, "end", ids); err != nil || cancelled || stopped != 1 {
		t.Fatal(cancelled, err, stopped)
	}
}

func TestNativeDuplicates(t *testing.T) {
	d, _ := copiesFixture(t)
	report, err := d.DuplicateFiles(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	rows := duplicateRows(report)
	checked := map[string]bool{"": true}
	for _, r := range rows {
		checked[r.id] = true
	}
	picks := copyPicks(rows, checked, len(rows))
	if len(picks) != 3 {
		t.Fatal(picks)
	}
	for _, pick := range picks {
		if checked[pick.Keep] || pick.Keep == "" {
			t.Fatal(pick)
		}
	}
	d.files.confirm = func(context.Context, string, []FileRow) (bool, error) { return false, nil }
	if out, err := d.StoreDuplicates(t.Context(), picks); err != nil || !out.Cancelled {
		t.Fatal(out, err)
	}
}
func TestNativeGitConfirmation(t *testing.T) {
	d, _, linked, _ := gitFixture(t)
	rows, _, err := d.nativeFiles(t.Context(), worktreePage, "")
	if err != nil || len(rows) != 2 || rows[0].id == "" || rows[1].id != "" {
		t.Fatal(err, rows)
	}
	d.worktrees.confirm = func(context.Context, Worktree) (bool, error) { return false, nil }
	if _, cancelled, err := applyNative(t.Context(), d, "tree", []string{rows[0].id}); err != nil || !cancelled {
		t.Fatal(err)
	}
	if _, err := os.Stat(linked); err != nil {
		t.Fatal(err)
	}
}
