package main

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func idleContext(t *testing.T) context.Context {
	return context.WithValue(t.Context(), processProviderKey{}, func() runningApps { return runningApps{} })
}
func TestCachePolicyRunning(t *testing.T) {
	apps := processNames([]string{"/Applications/Cursor.app/Contents/Frameworks/Cursor Helper.app/Contents/MacOS/Cursor Helper", "/Applications/Gemini.app/Contents/PlugIns/Test.appex/Contents/MacOS/Test", "Code.exe", "npm install", "chrome.exe", "/Applications/Claude.app/Contents/MacOS/Claude"})
	for _, owner := range []string{"Cursor", "Cursor Agent", "Code", "npm", "Chrome", "Claude Desktop"} {
		if !apps.active(owner) {
			t.Error(owner)
		}
	}
	if apps.active("Gemini") || apps.active("pip") {
		t.Fatal(apps)
	}
	s := &inspection{apps: func() runningApps { return apps }, opened: func() (func(string) bool, error) { return func(string) bool { return false }, nil }}
	for _, tc := range []struct {
		owner, status, level string
		eligible             bool
	}{{"Cursor", quitStatus, keep, false}, {"Gemini", readyStatus, recommended, true}} {
		ok, why, a := true, "", CacheAdvice{}
		grade := s.assessCache(tc.owner, "x", &ok, &why, recommended, &a)
		if ok != tc.eligible || grade != tc.level || a.Status != tc.status {
			t.Fatal(grade, ok, a)
		}
	}
	s.apps = func() runningApps { return nil }
	ok, why, a := true, "", CacheAdvice{}
	if s.assessCache("Code", "x", &ok, &why, recommended, &a) != keep || ok || a.Status != unknownStatus {
		t.Fatal(a)
	}
}
func TestCachePolicyDeveloper(t *testing.T) {
	d := testDisk(t)
	var root string
	for _, item := range d.safeCaches() {
		if item.Kind == "pip" {
			root = item.Path
		}
	}
	devFile(t, root, "http-v2/a/b/c/d/e/abcde"+strings.Repeat("0", 51)+".body", 10)
	s := &inspection{apps: func() runningApps { return runningApps{} }, opened: func() (func(string) bool, error) { return func(string) bool { return false }, nil }}
	ctx := context.WithValue(t.Context(), inspectKey{}, s)
	for _, tc := range []struct {
		apps   runningApps
		status string
		n      int
	}{{runningApps{}, readyStatus, 1}, {runningApps{"pip3": true}, quitStatus, 0}, {nil, unknownStatus, 0}} {
		s.apps = func() runningApps { return tc.apps }
		r, e := d.DeveloperCaches(ctx)
		if e != nil || len(r.Groups) != 1 || r.Groups[0].Status != tc.status || r.Groups[0].Eligible[7].Count != tc.n {
			t.Fatal(r, e)
		}
		tickets, e := d.ReviewDeveloper(ctx, "pip", 7)
		if e != nil || tickets.Count != tc.n {
			t.Fatal(tickets, e)
		}
	}
	if developerGrade("pnpm") != review || developerGrade("bun") != review {
		t.Fatal("shared stores")
	}
	s.opened = func() (func(string) bool, error) { return nil, errors.New("unavailable") }
	r, e := d.DeveloperCaches(ctx)
	if e != nil || r.Groups[0].Level != keep {
		t.Fatal(r, e)
	}
}
func TestCachePolicyIDE(t *testing.T) {
	for _, tc := range []struct{ category, base, cost string }{{"Gradle Wrapper", "gradle-8.9-bin", downloadCost}, {"Code", "Cache", webCost}, {"Code", "CachedData", rebuildCost}, {"Electron", strings.Repeat("a", 64), downloadCost}, {"Android", "cache", rebuildCost}, {"Gradle Wrapper", "project", ""}, {"Electron", "custom", ""}, {"Code", "CachedExtensionVSIXs", ""}} {
		i := IDECacheItem{Category: tc.category, Path: filepath.Join("root", tc.base), Eligible: true, ModifiedAt: time.Now().UnixMilli()}
		e := ideEvidence{}
		if ideCost(&i) != tc.cost || e.grade(&i) != review {
			t.Fatal(i)
		}
		i.ModifiedAt = time.Now().Add(-8 * 24 * time.Hour).UnixMilli()
		if (e.grade(&i) == recommended) != (tc.cost != "") {
			t.Fatal(i)
		}
	}
}
func TestInstallerEvidence(t *testing.T) {
	demo := installedApp{name: "AppX", bundleID: "dev.sample.desktop", display: "Sample Desktop", shortName: "MySample", version: "12.3.0"}
	for _, name := range []string{"Sample-Desktop-12.2-arm64.dmg", "dev.sample.desktop_12.3.dmg", "AppX-v12.0.dmg", "MySample-12.3.dmg"} {
		app, v := matchInstaller(name, []installedApp{demo})
		if app != demo || v == "" {
			t.Fatal(name, app, v)
		}
	}
	ctx := context.WithValue(t.Context(), bundleIndexKey{}, func() []installedApp { return []installedApp{demo} })
	for name, want := range map[string]string{"dev.sample.desktop_12.3.dmg": recommended, "AppX.dmg": review, "AppX-13.0.dmg": review, "MySampleFake-11.3.dmg": review} {
		i := InstallerItem{Eligible: true, Name: name, Ext: "dmg"}
		if installerGrade(ctx, "", &i) != want {
			t.Fatal(name, i)
		}
	}
	if a, _ := matchInstaller("AppX-2.0.dmg", []installedApp{demo, {name: "Other", display: "AppX"}}); a.name != "" {
		t.Fatal(a)
	}
}
func TestPersonalArchiveEvidence(t *testing.T) {
	for _, names := range [][2]string{{"简历及证明材料", "data"}, {"bundle", "records/contract.pdf"}, {"bundle", "book.epub"}} {
		dir := filepath.Join(t.TempDir(), names[0])
		dir = filepath.Join(mustReal(t, filepath.Dir(dir)), names[0])
		writeGradeFixture(t, filepath.Join(dir, "copy"), "original")
		f, err := os.Create(dir + ".zip")
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		w, e := z.Create(names[1])
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte("original")); e != nil {
			t.Fatal(e)
		}
		if z.Close() != nil || f.Close() != nil {
			t.Fatal("zip")
		}
		tk := archiveTicket{folder: dir, item: ArchiveItem{Kind: "archive", Path: dir + ".zip", Eligible: true}}
		if archiveGrade(t.Context(), &tk) != review || !strings.Contains(tk.item.Reason, "个人") {
			t.Fatal(tk)
		}
		writeGradeFixture(t, filepath.Join(dir, "copy"), "changed")
		if archiveGrade(t.Context(), &tk) != keep || tk.item.Eligible {
			t.Fatal(tk)
		}
	}
}
func mustReal(t *testing.T, p string) string {
	t.Helper()
	v, e := filepath.EvalSymlinks(p)
	if e != nil {
		t.Fatal(e)
	}
	return v
}

func TestCachePolicyRecheckAfterConfirmation(t *testing.T) {
	d := testDisk(t)
	_, root := ideBaseDirs(d.home, runtime.GOOS)
	p := filepath.Join(root, "Code", "Cache")
	projectFiles(t, p, "resource")
	running := runningApps{}
	ctx := context.WithValue(t.Context(), processProviderKey{}, func() runningApps { return running })
	r, err := d.IDECaches(ctx)
	if err != nil || len(r.Items) != 1 || r.Items[0].ID == "" {
		t.Fatal(r, err)
	}
	d.ideCaches.confirm = func(context.Context, []IDECacheItem) (bool, error) { running["code"] = true; return true, nil }
	d.ideCaches.trash = func(string) error { t.Fatal("active app cache must not be moved"); return nil }
	result, e := d.TrashIDECaches(ctx, []string{r.Items[0].ID})
	if e != nil || len(result.Skipped) != 1 || len(result.Moved) != 0 {
		t.Fatal(e, result)
	}
	r, err = d.IDECaches(ctx)
	if err != nil || r.Items[0].ID != "" || r.Items[0].Status != quitStatus || r.EligibleBytes != 0 {
		t.Fatal(err, r)
	}
}
