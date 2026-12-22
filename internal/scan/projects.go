package scan

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type ProjectItem struct {
	ID         string `json:"id,omitempty"`
	Project    string `json:"project"`
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Bytes      int64  `json:"bytes"`
	Files      int    `json:"files"`
	ModifiedAt int64  `json:"modifiedAt"`
	ProjectAt  int64  `json:"projectAt"`
	Eligible   bool   `json:"eligible"`
	Reason     string `json:"reason"`
	parent     identity
	output     identity
	stamp      string
}

type ProjectReport struct {
	ReadOnly      bool          `json:"readOnly"`
	Days          int           `json:"days"`
	Items         []ProjectItem `json:"items"`
	Bytes         int64         `json:"bytes"`
	EligibleBytes int64         `json:"eligibleBytes"`
	Warnings      int           `json:"warnings"`
}

func artifactName(name string) bool {
	switch name {
	case "node_modules", "target", "build", ".venv", "venv",
		".next", ".nuxt", ".turbo", ".vite", "dist",
		".pytest_cache", ".ruff_cache", ".mypy_cache",
		"Pods", ".build", ".dart_tool", "obj":
		return true
	}
	return false
}

func protectedProject(name string) bool {
	if strings.HasPrefix(name, ".") || strings.IndexFunc(name, unicode.IsControl) >= 0 || strings.ContainsAny(name, "‪‫‬‭‮⁦⁧⁨⁩") || !utf8.ValidString(name) {
		return true
	}
	switch strings.ToLower(name) {
	case "library", "appdata", "windows", "program files", "program files (x86)", "system volume information", "vendor":
		return true
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".app", ".bundle", ".framework", ".photoslibrary", ".xcodeproj", ".xcarchive", ".pkg", ".rtfd":
		return true
	}
	return false
}

// Do not execute package managers, Git hooks or project scripts. A conventional
// folder name alone never identifies a generated directory.
func projectKind(dir, name string) (string, bool) {
	has := func(rel string, directory bool) bool {
		file := filepath.Join(dir, rel)
		if CheckPath(file) != nil {
			return false
		}
		info, err := os.Lstat(file)
		return err == nil && owned(info) && ((directory && info.IsDir()) || (!directory && info.Mode().IsRegular()))
	}
	file := func(options ...string) bool {
		for _, rel := range options {
			if has(rel, false) {
				return true
			}
		}
		return false
	}
	hasExt := func(ext string) bool {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return false
		}
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ext) {
				return true
			}
		}
		return false
	}
	switch name {
	case "node_modules":
		return "Node.js", file("package.json") && file("package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb") && file("node_modules/.package-lock.json", "node_modules/.modules.yaml", "node_modules/.yarn-integrity")
	case ".next":
		return "Next.js", file("package.json") && (file(".next/BUILD_ID") || has(".next/cache", true) || has(".next/server", true))
	case ".nuxt":
		return "Nuxt", file("package.json") && (file(".nuxt/tsconfig.json") || file(".nuxt/nuxt.d.ts"))
	case ".turbo":
		return "Turborepo", file("package.json") && file("turbo.json") && has(".turbo/cache", true)
	case ".vite":
		return "Vite", file("package.json") && has(".vite/deps", true)
	case "dist":
		return "前端构建", file("package.json") && file("tsconfig.json", "vite.config.ts", "vite.config.js", "vite.config.mjs", "webpack.config.js", "rollup.config.js")
	case "target":
		if file("Cargo.toml") {
			return "Cargo", file("Cargo.lock") && file("target/.rustc_info.json")
		}
		return "Maven", file("pom.xml") && has("target/maven-status/maven-compiler-plugin", true)
	case "build":
		if file("CMakeLists.txt") {
			return "CMake", file("build/CMakeCache.txt") && has("build/CMakeFiles", true)
		}
		if file("pubspec.yaml") {
			return "Flutter", has(".dart_tool", true)
		}
		return "Gradle", file("build.gradle", "build.gradle.kts") && has("build/tmp", true) && (has("build/classes", true) || has("build/intermediates", true))
	case ".venv":
		return "Python", file("requirements.txt", "pyproject.toml", "Pipfile") && file(".venv/pyvenv.cfg") && (has(".venv/bin", true) || has(".venv/Scripts", true))
	case "venv":
		return "Python", file("requirements.txt", "pyproject.toml", "Pipfile") && file("venv/pyvenv.cfg") && (has("venv/bin", true) || has("venv/Scripts", true))
	case ".pytest_cache":
		return "pytest", file("pyproject.toml", "pytest.ini", "setup.cfg", "requirements.txt") && (file(".pytest_cache/README.md") || has(".pytest_cache/v", true))
	case ".ruff_cache":
		return "Ruff", file("pyproject.toml", "ruff.toml", ".ruff.toml") && file(".ruff_cache/CACHEDIR.TAG")
	case ".mypy_cache":
		return "mypy", file("pyproject.toml", "mypy.ini", "setup.cfg") && file(".mypy_cache/CACHEDIR.TAG")
	case "Pods":
		return "CocoaPods", file("Podfile") && file("Podfile.lock") && file("Pods/Manifest.lock")
	case ".build":
		return "SwiftPM", file("Package.swift") && (has(".build/debug", true) || has(".build/release", true) || file(".build/workspace-state.json"))
	case ".dart_tool":
		return "Flutter / Dart", file("pubspec.yaml") && file(".dart_tool/package_config.json")
	case "obj":
		return ".NET", (hasExt(".csproj") || hasExt(".fsproj")) && file("obj/project.assets.json")
	}
	return "", false
}

type projectWalk struct {
	ctx    context.Context
	root   string
	fs     fs.FS
	device uint64
	cutoff int64
	report ProjectReport
}

func Projects(ctx context.Context, root string, days int) (ProjectReport, error) {
	if days != 30 && days != 90 && days != 180 {
		return ProjectReport{}, errors.New("请选择 30、90 或 180 天")
	}
	if err := ctx.Err(); err != nil {
		return ProjectReport{}, err
	}
	if err := CheckPath(root); err != nil {
		return ProjectReport{}, err
	}
	for p := root; filepath.Dir(p) != p; p = filepath.Dir(p) {
		if protectedProject(filepath.Base(p)) || artifactName(strings.ToLower(filepath.Base(p))) {
			return ProjectReport{}, errors.New("请选择项目目录或其上级工作目录，跳过隐藏目录、应用包和产物目录")
		}
	}
	if filepath.Dir(root) == root {
		return ProjectReport{}, errors.New("请缩小范围，选择项目所在的目录")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	opened, err := os.OpenRoot(root)
	if err != nil {
		return ProjectReport{}, err
	}
	defer opened.Close()
	info, err := opened.Stat(".")
	if err != nil {
		return ProjectReport{}, err
	}
	m, err := measure(root, ".", info)
	if err != nil {
		return ProjectReport{}, err
	}
	w := projectWalk{ctx: ctx, root: root, fs: opened.FS(), device: m.device, cutoff: time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli(), report: ProjectReport{ReadOnly: true, Days: days, Items: []ProjectItem{}}}
	w.walk(".", info, m)
	if err := ctx.Err(); err != nil {
		return ProjectReport{}, err
	}
	sort.SliceStable(w.report.Items, func(i, j int) bool {
		a, b := w.report.Items[i], w.report.Items[j]
		if a.Eligible != b.Eligible {
			return a.Eligible
		}
		return a.Bytes > b.Bytes
	})
	return w.report, nil
}

// Return activity in the source tree. Each output tree is visited separately
// and pruned from project discovery so dependencies cannot become projects.
func (w *projectWalk) walk(rel string, info fs.FileInfo, dir metadata) int64 {
	latest := dir.modifiedAt
	entries, err := fs.ReadDir(w.fs, rel)
	if err != nil {
		w.report.Warnings++
		return latest
	}
	warnings := w.report.Warnings
	var outputs []string
	for _, entry := range entries {
		if w.ctx.Err() != nil {
			return latest
		}
		name := entry.Name()
		child := path.Join(rel, name)
		st, err := entry.Info()
		if err != nil {
			w.report.Warnings++
			continue
		}
		if link(st) {
			continue
		}
		if st.IsDir() && protectedProject(name) && !artifactName(name) {
			// Track activity in a repository without traversing its object store.
			if name == ".git" {
				for _, marker := range []string{"index", "HEAD", "logs/HEAD", "index.lock"} {
					file := filepath.Join(w.root, filepath.FromSlash(child), marker)
					if err := CheckPath(file); err != nil {
						if !os.IsNotExist(err) {
							w.report.Warnings++
						}
						continue
					}
					if git, err := os.Lstat(file); err == nil && git.Mode().IsRegular() {
						latest = max(latest, git.ModTime().UnixMilli())
						if marker == "index.lock" {
							w.report.Warnings++
						}
					}
				}
			}
			continue
		}
		m, err := measure(w.root, child, st)
		if err != nil || m.device != w.device {
			w.report.Warnings++
			continue
		}
		if st.IsDir() && artifactName(name) {
			outputs = append(outputs, name)
			continue
		}
		latest = max(latest, m.modifiedAt)
		if st.IsDir() {
			latest = max(latest, w.walk(child, st, m))
		}
	}
	project := filepath.Join(w.root, filepath.FromSlash(rel))
	complete := warnings == w.report.Warnings && owned(info)
	for _, name := range outputs {
		if w.ctx.Err() != nil {
			return latest
		}
		kind, known := projectKind(project, name)
		if !known {
			kind = "未确认"
		}
		item := ProjectItem{Project: project, Path: filepath.Join(project, name), Kind: kind, ProjectAt: latest, parent: dir.identity}
		err := item.inspect(w.ctx, nil)
		switch {
		case errors.Is(err, errProtectedOutput):
			item.Reason = "含受保护内容或链接"
		case err != nil:
			w.report.Warnings++
			item.Reason = "目录内容无法完整核实"
		case !complete:
			item.Reason = "项目权限或状态无法核实"
		case !known:
			item.Reason = "缺少项目清单或生成标记"
		case item.Files == 0 || item.Bytes <= 0:
			item.Reason = "没有可统计的文件"
		case latest <= 0 || latest > w.cutoff:
			item.Reason = "项目近期有改动"
		case item.ModifiedAt <= 0 || item.ModifiedAt > w.cutoff:
			item.Reason = "产物近期有改动"
		default:
			item.Eligible = true
			item.Reason = "可核对"
			w.report.EligibleBytes += item.Bytes
		}
		w.report.Items = append(w.report.Items, item)
		w.report.Bytes += item.Bytes
	}
	return latest
}

var errProtectedOutput = errors.New("产物包含受保护内容或链接")
var errProjectChanged = errors.New("项目已变化、正在使用或包含受保护内容")

func (item *ProjectItem) inspect(ctx context.Context, busy func(string) bool) error {
	if err := CheckPath(item.Path); err != nil {
		return err
	}
	root, err := os.OpenRoot(item.Path)
	if err != nil {
		return err
	}
	defer root.Close()
	h := sha256.New()
	unsafe := false
	seen := map[identity]bool{}
	err = fs.WalkDir(root.FS(), ".", func(rel string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%q %d %d %d\n", rel, info.Mode(), info.Size(), info.ModTime().UnixNano())
		if link(info) {
			// Package managers create executable links. Never follow them. Windows
			// junctions and links outside the conventional bin folders block moves.
			if runtime.GOOS == "windows" || !(filepath.Base(item.Path) == "node_modules" && path.Dir(rel) == ".bin" || (filepath.Base(item.Path) == ".venv" || filepath.Base(item.Path) == "venv") && path.Dir(rel) == "bin") {
				unsafe = true
			}
			item.ModifiedAt = max(item.ModifiedAt, info.ModTime().UnixMilli())
			return nil
		}
		m, err := measure(item.Path, rel, info)
		if err != nil || m.device != item.parent.device || m.inode == 0 {
			return errProjectChanged
		}
		if rel == "." {
			item.output = m.identity
		}
		fmt.Fprintf(h, "%d %d %d\n", m.inode, m.modifiedAt, m.allocated)
		item.ModifiedAt = max(item.ModifiedAt, m.modifiedAt)
		name := strings.ToLower(entry.Name())
		if !owned(info) || name == ".git" || name == ".diskkite-recovery" || name == ".env" || strings.HasPrefix(name, ".env.") || strings.HasSuffix(name, ".sqlite") || strings.HasSuffix(name, ".db") || strings.HasSuffix(name, ".app") {
			unsafe = true
		}
		if !info.IsDir() {
			if !info.Mode().IsRegular() || m.linked {
				unsafe = true
			}
			if busy != nil && busy(filepath.Join(item.Path, filepath.FromSlash(rel))) {
				return errProjectChanged
			}
			item.Files++
		}
		if m.linked {
			if seen[m.identity] {
				return nil
			}
			seen[m.identity] = true
		}
		item.Bytes += m.allocated
		return nil
	})
	if err != nil {
		return err
	}
	if unsafe {
		return errProtectedOutput
	}
	item.stamp = fmt.Sprintf("%x", h.Sum(nil))
	return nil
}

// Only an item issued by Projects can pass. Recheck root identity and every
// nested entry after the native confirmation, including busy files.
func (item ProjectItem) Recheck(ctx context.Context, busy func(string) bool) error {
	if !item.Eligible || item.stamp == "" || busy == nil {
		return errProjectChanged
	}
	dir, err := Identify(item.Project, true)
	if err != nil || dir.Inode != item.parent.inode || dir.Volume != item.parent.device {
		return errProjectChanged
	}
	current := ProjectItem{Path: item.Path, parent: item.parent}
	if err := current.inspect(ctx, busy); err != nil {
		return err
	}
	// The path may have been replaced while the open root was being walked.
	if current.stamp != item.stamp || CheckPath(item.Path) != nil {
		return errProjectChanged
	}
	output, err := Identify(item.Path, true)
	if err != nil || output.Inode != item.output.inode || output.Volume != item.output.device {
		return errProjectChanged
	}
	if kind, known := projectKind(item.Project, filepath.Base(item.Path)); !known || kind != item.Kind {
		return errProjectChanged
	}
	return ctx.Err()
}
