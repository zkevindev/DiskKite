package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAppVersionGrades(t *testing.T) {
	now := time.Now()
	for _, name := range []string{"Demo Preview", "Demo Beta", "Demo Nightly", "Demo Alpha", "Demo-Insiders", "Demo 预览版"} {
		if appChannel(name, "", "", "") == "" || appFamily(name) != appFamily("Demo") {
			t.Errorf("channel: %s", name)
		}
	}
	if appChannel("Previewer", "dev.example.demo", "1.0", "") != "" || appChannel("Demo", "com.example.demo.beta", "", "") != "beta" {
		t.Fatal("channel boundary")
	}
	k := AppVersion{Source: "installed", Path: "/Applications/Example.app", Version: "2.10", Team: "TEAM", Fingerprint: "abcd", BundleID: "org.example.demo"}
	old := k
	old.Source = "download"
	old.Path = "/Downloads/Example.app"
	old.Version = "2.9"
	old.Fingerprint = "efgh"
	old.ModifiedAt = now.Add(-10 * 24 * time.Hour).UnixMilli()
	for _, tc := range []struct {
		name, want, reason string
		edit               func(*AppVersion)
	}{
		{"old", recommended, "旧副本", func(*AppVersion) {}},
		{"identical", recommended, "指纹一致", func(v *AppVersion) { v.Version = k.Version; v.Fingerprint = k.Fingerprint }},
		{"ambiguous", keep, "指纹不同", func(v *AppVersion) { v.Version = k.Version }},
		{"newer", keep, "版本新", func(v *AppVersion) { v.Version = "2.11" }},
		{"in use", keep, "占用", func(v *AppVersion) { v.Running = true }},
		{"recent", keep, "七天", func(v *AppVersion) { v.LastUsedAt = now.UnixMilli() }},
		{"team", keep, "签名团队", func(v *AppVersion) { v.Team = "OTHER" }},
		{"cloud", keep, "iCloud", func(v *AppVersion) { v.Source = "icloud" }},
		{"rollback", keep, "恢复点", func(v *AppVersion) { v.Source = "rollback" }},
		{"previous", review, "回滚", func(v *AppVersion) { v.Source = "backup" }},
		{"staged", keep, "旧版更新", func(v *AppVersion) { v.Source = "update" }},
		{"pending", keep, "待更新", func(v *AppVersion) { v.Source = "update"; v.Version = "3" }},
		{"staged identical", keep, "同指纹", func(v *AppVersion) { v.Source = "update"; v.Version = k.Version; v.Fingerprint = k.Fingerprint }},
		{"beta", review, "测试通道", func(v *AppVersion) { v.Channel = "beta" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := old
			tc.edit(&a)
			gradeVersion(&a, &k, now)
			if a.Level != tc.want || !strings.Contains(a.Reason, tc.reason) || a.Keeper != k.Path {
				t.Fatal(a)
			}
		})
	}
	k.Channel = "beta"
	k.Running = true
	gradeVersion(&old, &k, now)
	if old.Level != keep {
		t.Fatal("running beta must not replace stable")
	}
	gradeVersion(&k, nil, now)
	if k.Level != keep {
		t.Fatal("standalone beta")
	}
}

func fixtureVersion(t *testing.T, app, id, version string) {
	t.Helper()
	put(t, filepath.Join(app, "Contents/Info.plist"), fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>%s</string>
<key>CFBundleName</key><string>Demo</string><key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>%s</string><key>CFBundleVersion</key><integer>42</integer>
<key>CFBundleExecutable</key><string>demo</string><key>Data</key><data>AQ==</data></dict></plist>`, id, version))
	data, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(app, "Contents/MacOS/demo")
	put(t, exe, string(data))
	if err := os.Chmod(exe, 0700); err != nil {
		t.Fatal(err)
	}
	if out, e := exec.Command("/usr/bin/codesign", "-f", "-s", "-", "--timestamp=none", app).CombinedOutput(); e != nil {
		t.Fatalf("%v: %s", e, out)
	}
}

func TestAppVersionSelectiveRemoval(t *testing.T) {
	d := sandbox(t)
	d.versions.systemRoot = filepath.Join(d.temp, "Applications")
	root := filepath.Join(d.home, "Applications")
	stable := filepath.Join(root, "Demo.app")
	preview := filepath.Join(root, ".Demo.previous")
	prefs := filepath.Join(d.home, "Library/Preferences/org.example.demo.plist")
	put(t, prefs, "personal settings")
	fixtureVersion(t, stable, "org.example.demo", "2")
	fixtureVersion(t, preview, "org.example.demo", "1")
	if e := os.Symlink(preview, filepath.Join(root, "Link.app")); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	calls := 0
	d.trash = func(p string) error {
		if p != preview {
			t.Fatalf("unexpected path: %s", p)
		}
		calls++
		return os.Rename(p, filepath.Join(d.temp, "trash"))
	}
	scan := func(interactive bool) AppVersion {
		t.Helper()
		r, e := d.appVersions(ctx, interactive)
		if e != nil || r.Scanned != 2 || len(r.Items) != 2 {
			t.Fatalf("%v %+v", e, r)
		}
		for _, v := range r.Items {
			if v.Path == preview {
				if v.Build != "42" || v.Keeper != stable || (v.ID != "") != (interactive && v.Eligible) {
					t.Fatal(v)
				}
				return v
			}
		}
		t.Fatal(r)
		return AppVersion{}
	}
	if v := scan(false); !v.Eligible || v.ID != "" {
		t.Fatal(v)
	}
	file, err := os.Open(filepath.Join(preview, "Contents/Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	held := scan(true)
	file.Close()
	if !held.Running || held.ID != "" || held.Level != keep {
		t.Fatal(held)
	}
	if _, e := d.AddProtectedPath(preview); e != nil {
		t.Fatal(e)
	}
	if v := scan(true); v.Level != keep || v.ID != "" {
		t.Fatal(v)
	}
	if _, e := d.RemoveProtectedPath(preview); e != nil {
		t.Fatal(e)
	}
	v := scan(true)
	if v.ID == "" || v.Level != review {
		t.Fatal(v)
	}
	for _, bad := range [][]string{{preview}, {v.ID, v.ID}, {v.ID, "fake"}} {
		if _, err := d.removeVersions(ctx, bad); err == nil {
			t.Fatal("invalid selection")
		}
	}
	d.versions.confirm = func(context.Context, []AppVersion) (bool, error) { return false, nil }
	if r, e := d.removeVersions(ctx, []string{v.ID}); e != nil || !r.Cancelled {
		t.Fatal(r, e)
	}
	d.versions.confirm = func(context.Context, []AppVersion) (bool, error) {
		put(t, filepath.Join(stable, ".DS_Store"), "change")
		return true, nil
	}
	if _, e := d.removeVersions(ctx, []string{v.ID}); e == nil || calls != 0 {
		t.Fatal("keeper changed")
	}
	v = scan(true)
	d.versions.confirm = func(context.Context, []AppVersion) (bool, error) { return true, nil }
	if r, e := d.removeVersions(ctx, []string{v.ID}); e != nil || len(r.Moved) != 1 || calls != 1 {
		t.Fatal(r, e, v)
	}
	if _, e := d.removeVersions(ctx, []string{v.ID}); e == nil {
		t.Fatal("replayed ID")
	}
	if _, e := os.Stat(stable); e != nil {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(prefs); e != nil || string(b) != "personal settings" {
		t.Fatal("preferences changed")
	}
}
