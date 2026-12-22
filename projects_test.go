package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zkevindev/DiskKite/internal/scan"
)

func projectFixture(t *testing.T) (*Disk, string) {
	t.Helper()
	// Windows normally places t.TempDir under AppData, which the scanner
	// deliberately excludes. Use the checkout for this test's temporary home.
	if runtime.GOOS == "windows" {
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("TMP", cwd)
		t.Setenv("TEMP", cwd)
	}
	d := testDisk(t)
	root := filepath.Join(d.home, "Work")
	d.projects.root.path = root
	d.projects.confirm = func(context.Context, []scan.ProjectItem) (bool, error) { return true, nil }
	d.projects.trash = func(path string) error { t.Fatal("unexpected move", path); return nil }
	return d, root
}

func projectFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(strings.Repeat("fixture", 1024)), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func ageProject(t *testing.T, dir string, days int) {
	t.Helper()
	old := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(path, old, old)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func projectNode(t *testing.T, dir string) {
	projectFiles(t, dir, "package.json", "package-lock.json", "src/app.js", "node_modules/.package-lock.json", "node_modules/pkg/lib.js")
	ageProject(t, dir, 60)
}

func TestProjectClassification(t *testing.T) {
	d, root := projectFixture(t)
	projectNode(t, filepath.Join(root, "web"))
	projectFiles(t, filepath.Join(root, "native"), "Cargo.toml", "Cargo.lock", "target/.rustc_info.json", "target/debug/example")
	projectFiles(t, filepath.Join(root, "jvm"), "pom.xml", "target/maven-status/maven-compiler-plugin/compile/list")
	projectFiles(t, filepath.Join(root, "py"), "requirements.txt", ".venv/pyvenv.cfg", ".venv/bin/activate")
	projectFiles(t, filepath.Join(root, "cpp"), "CMakeLists.txt", "build/CMakeCache.txt", "build/CMakeFiles/log")
	projectFiles(t, filepath.Join(root, "android"), "build.gradle.kts", "build/tmp/out", "build/classes/Demo.class")
	projectFiles(t, filepath.Join(root, "other"), "build/memo.txt")
	projectFiles(t, root, "web/node_modules/pkg/node_modules/subpackage/file", "web/node_modules/pkg/package.json")
	ageProject(t, root, 120)
	r, err := d.ProjectFolders(t.Context(), 90)
	if err != nil || len(r.Items) != 7 || r.ReadOnly || r.Warnings > 0 {
		t.Fatal(r, err)
	}
	found := map[string]bool{}
	for _, item := range r.Items {
		if item.Eligible != (item.ID != "") || item.Bytes < 1 || item.Files < 1 || item.ProjectAt == 0 || item.ModifiedAt == 0 {
			t.Fatal(item)
		}
		if item.Eligible {
			found[item.Kind] = true
		}
	}
	for _, kind := range []string{"Node.js", "Gradle", "CMake", "Maven", "Cargo", "Python"} {
		if !found[kind] {
			t.Fatal(kind, r)
		}
	}
	ro, err := scan.Projects(t.Context(), root, 30)
	raw, _ := json.Marshal(ro)
	if err != nil || !ro.ReadOnly || strings.Contains(string(raw), `"id"`) || ro.EligibleBytes != r.EligibleBytes {
		t.Fatal(ro, err)
	}
	r, err = d.ProjectFolders(t.Context(), 180)
	if err != nil || r.EligibleBytes != 0 || !r.ReadOnly {
		t.Fatal(r, err)
	}
	if _, err = d.ProjectFolders(t.Context(), 0); err == nil {
		t.Fatal("accepted unsupported threshold")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = d.ProjectFolders(ctx, 30); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestProjectSafety(t *testing.T) {
	d, root := projectFixture(t)
	for _, name := range []string{"active", "rebuilt", "git", "nested", "secret", "missing", "linked"} {
		projectNode(t, filepath.Join(root, name))
	}
	projectFiles(t, root, "active/src/app.js", "rebuilt/node_modules/pkg/lib.js", "git/.git/logs/HEAD", "nested/node_modules/pkg/.git/config", "secret/node_modules/.env")
	if err := os.Remove(filepath.Join(root, "missing", "package-lock.json")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(root, filepath.Join(root, "linked", "node_modules", "link")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(root, filepath.Join(root, "shortcut")); err != nil {
			t.Fatal(err)
		}
	} else {
		projectFiles(t, root, "linked/node_modules/store.db")
	}
	for _, name := range []string{"nested", "secret", "missing"} {
		ageProject(t, filepath.Join(root, name), 60)
	}
	r, err := d.ProjectFolders(t.Context(), 30)
	if err != nil || len(r.Items) != 7 || r.EligibleBytes != 0 || !r.ReadOnly {
		t.Fatal(r, err)
	}
	for _, item := range r.Items {
		if item.ID != "" || item.Reason == "" {
			t.Fatal(item)
		}
	}
}

func TestProjectSelectionAndRecheck(t *testing.T) {
	d, root := projectFixture(t)
	ctx := t.Context()
	projectNode(t, root)
	get := func() string {
		r, err := d.ProjectFolders(ctx, 30)
		if err != nil || len(r.Items) != 1 || r.Items[0].ID == "" {
			t.Fatal(r, err)
		}
		return r.Items[0].ID
	}
	old, id := get(), get()
	for _, ids := range [][]string{nil, {old}, {id, id}, {root}, {id, "bogus"}} {
		if _, err := d.TrashProjects(ctx, ids); err == nil {
			t.Fatal(ids)
		}
	}
	d.projects.confirm = func(context.Context, []scan.ProjectItem) (bool, error) { return false, nil }
	if out, err := d.TrashProjects(ctx, []string{id}); err != nil || !out.Cancelled {
		t.Fatal(out, err)
	}
	d.projects.confirm = func(context.Context, []scan.ProjectItem) (bool, error) {
		projectFiles(t, root, "node_modules/pkg/new")
		ageProject(t, root, 60)
		return true, nil
	}
	if out, err := d.TrashProjects(ctx, []string{id}); err != nil || len(out.Skipped) != 1 {
		t.Fatal(out, err)
	}
	d.projects.confirm = func(context.Context, []scan.ProjectItem) (bool, error) {
		projectFiles(t, root, "src/app.js")
		return true, nil
	}
	if out, err := d.TrashProjects(ctx, []string{get()}); err != nil || len(out.Skipped) != 1 {
		t.Fatal(out, err)
	}
	ageProject(t, root, 60)
	d.projects.confirm = func(context.Context, []scan.ProjectItem) (bool, error) { return true, nil }
	d.projects.trash = func(p string) error {
		if p != filepath.Join(root, "node_modules") {
			t.Fatal(p)
		}
		return os.Rename(p, filepath.Join(d.home, "moved"))
	}
	id = get()
	out, err := d.TrashProjects(ctx, []string{id})
	if err != nil || len(out.Moved) != 1 || out.Bytes < 1 {
		t.Fatal(out, err)
	}
	if _, err := d.TrashProjects(ctx, []string{id}); err == nil {
		t.Fatal("reused approval")
	}
	if _, err := os.Stat(filepath.Join(root, "src", "app.js")); err != nil {
		t.Fatal(err)
	}
}

func TestProjectBusyAndTrashFailure(t *testing.T) {
	d, root := projectFixture(t)
	projectNode(t, root)
	projectFiles(t, root, ".git/HEAD", ".git/index")
	ageProject(t, root, 60)
	ctx := t.Context()
	r, err := d.ProjectFolders(ctx, 30)
	if err != nil || len(r.Items) != 1 || r.ReadOnly {
		t.Fatal(r, err)
	}
	item := r.Items[0]
	if err := item.Recheck(ctx, func(path string) bool { return filepath.Base(path) == "lib.js" }); err == nil {
		t.Fatal("open file accepted")
	}
	d.projects.trash = func(string) error { return errors.New("trash unavailable") }
	out, err := d.TrashProjects(ctx, []string{item.ID})
	if err != nil || len(out.Skipped) != 1 || out.Bytes != 0 || len(out.Moved) != 0 {
		t.Fatal(out, err)
	}
	if _, err = os.Stat(filepath.Join(item.Path, "pkg", "lib.js")); err != nil {
		t.Fatal(err)
	}
}

func TestProjectProtectedScope(t *testing.T) {
	_, root := projectFixture(t)
	for _, name := range []string{"AppData", "Library", ".git", "node_modules", "Demo.app"} {
		dir := filepath.Join(root, name, "nested")
		projectNode(t, dir)
		if _, err := scan.Projects(t.Context(), dir, 30); err == nil {
			t.Fatal("accepted protected scope", dir)
		}
	}
}

func TestModernProjectArtifacts(t *testing.T) {
	d, root := projectFixture(t)
	projectFiles(t, filepath.Join(root, "nextapp"), "package.json", ".next/BUILD_ID", ".next/cache/chunk.bin")
	projectFiles(t, filepath.Join(root, "turboapp"), "package.json", "turbo.json", ".turbo/cache/abc.tar.zst")
	projectFiles(t, filepath.Join(root, "iosapp"), "Podfile", "Podfile.lock", "Pods/Manifest.lock", "Pods/Lib/a.swift")
	projectFiles(t, filepath.Join(root, "swiftpkg"), "Package.swift", ".build/workspace-state.json", ".build/debug/app")
	projectFiles(t, filepath.Join(root, "flutterapp"), "pubspec.yaml", ".dart_tool/package_config.json", "build/app.dill")
	projectFiles(t, filepath.Join(root, "pytools"), "pyproject.toml", ".ruff_cache/CACHEDIR.TAG", ".ruff_cache/0/data", "venv/pyvenv.cfg", "venv/bin/python")
	ageProject(t, root, 60)

	r, err := d.ProjectFolders(t.Context(), 30)
	if err != nil || r.ReadOnly {
		t.Fatal(r, err)
	}
	kinds := map[string]bool{}
	for _, item := range r.Items {
		if item.Eligible {
			kinds[item.Kind] = true
		}
	}
	for _, want := range []string{"Next.js", "Turborepo", "CocoaPods", "SwiftPM", "Flutter / Dart", "Flutter", "Ruff", "Python"} {
		if !kinds[want] {
			t.Fatal("missing modern artifact kind", want, r.Items)
		}
	}
}
