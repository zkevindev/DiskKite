//go:build !classic

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestLinkedResidueReadOnly(t *testing.T) {
	d := testDisk(t)
	var st unix.Stat_t
	if err := unix.Stat(d.home, &st); err != nil {
		t.Fatal(err)
	}
	d.device = st.Dev
	put := func(rel string, content string) string {
		t.Helper()
		path := filepath.Join(d.home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	put("Applications/Fixture.app/Contents/Info.plist", `<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>org.test.fixture</string></dict></plist>`)
	put("Downloads/Fixture-1.2.dmg", "data")
	put(".fixture/fixture.log", "installed")
	put("Downloads/SongApp-1.0.0-macOS-arm64.dmg", "data")
	put("Music/SongApp/test.mp3", "private")
	put("Downloads/Unrelated-1.0.dmg", "data")
	put("Music/Unrelated/test.mp3", "private")
	put(".songapp/songapp.log", "log")
	put(".unverified/private.db", "data")
	d.residuals.apps.Store("Unverified", filepath.Join(d.home, ".Trash/Unverified.app/Contents/MacOS/Unverified"))
	put(".songapp/library.db", "contents")
	put("Library/Application Support/SongApp/config", "persistent")
	if err := os.Symlink(filepath.Join(d.home, ".songapp"), filepath.Join(d.home, ".alias")); err != nil {
		t.Fatal(err)
	}
	put("Downloads/Alias-1.2.pkg", "data")
	verify := func(want int) {
		t.Helper()
		r, err := d.ReviewResiduals(t.Context())
		if err != nil || r.Count != want || len(d.residuals.tickets) != 0 || !r.ReadOnly {
			t.Fatal(r, err)
		}
		detail := checkupDetails{residuals: r}
		if len(detail.rows("residuals", "actionable", "")) != 0 || len(detail.rows("residuals", keep, "SongApp")) != want {
			t.Fatal("related data must remain in Keep")
		}
		var total int64
		for _, row := range r.Items {
			if row.AppName != "SongApp" || row.Level != keep || row.ID != "" || row.Reason == "" {
				t.Fatal(row)
			}
			total += row.Bytes
		}
		if total != r.Bytes || total == 0 {
			t.Fatal(r)
		}
	}
	verify(2)
	o := portOwner{pid: 934501, own: true, start: 1, app: "SongApp", residual: true, path: filepath.Join(d.home, ".Trash/SongApp.app/Contents/MacOS/SongApp")}
	d.ports.scan = func(context.Context) ([]PortRow, error) { return []PortRow{{PID: o.pid, owner: o, Port: 8080}}, nil }
	if _, err := d.ListeningPorts(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(d.home, "Downloads/SongApp-1.0.0-macOS-arm64.dmg")); err != nil {
		t.Fatal(err)
	}
	verify(3)
	// A previously eligible, old bundle cache must become read-only too.
	cache := put("Library/Caches/org.test.songapp/old", "cache")
	old := time.Now().Add(-40 * 24 * time.Hour)
	for _, p := range []string{cache, filepath.Dir(cache)} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	r, err := d.ReviewResiduals(t.Context())
	if err != nil || len(d.residuals.tickets) != 1 {
		t.Fatal(r, err)
	}
	var ticket string
	for id := range d.residuals.tickets {
		ticket = id
	}
	put(".Trash/SongApp.app/Contents/Info.plist", `<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>org.test.songapp</string></dict></plist>`)
	d.residuals.confirm = func(context.Context, []FileRow) (bool, error) { return true, nil }
	d.residuals.trash = func(string) error { t.Fatal("related data was moved"); return nil }
	result, err := d.TrashResiduals(t.Context(), []string{ticket})
	if err != nil || len(result.Skipped) != 1 {
		t.Fatal(result, err)
	}
	verify(4)
}
