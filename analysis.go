package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/rules"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type folderChoice struct {
	mu   sync.Mutex
	path string
}

func (c *folderChoice) current() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.path
}

func (d *Disk) Platform() string { return runtime.GOOS }

// Only the native picker or drag-and-drop can extend the read-only scope.
// It does not change the built-in locations used by the macOS review and removal code.
func (d *Disk) ChooseFolder() (Location, error) {
	return d.choice.pick()
}

func (d *Disk) SetChosenFolder(path string) (Location, error) {
	path = filepath.Clean(strings.TrimSpace(path))
	if !filepath.IsAbs(path) {
		return Location{}, errors.New("请提供绝对目录路径")
	}
	if err := scan.CheckPath(path); err != nil {
		return Location{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return Location{}, err
	}
	if !info.IsDir() {
		return Location{}, errors.New("目标不是目录")
	}
	d.choice.mu.Lock()
	d.choice.path = path
	d.choice.mu.Unlock()
	return Location{Name: filepath.Base(path) + " · 只读", Path: path}, nil
}

func (d *Disk) ChooseLargeFolder() (Location, error) {
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	loc, err := d.largeChoice.pickDirectory("选择大文件扫描目录")
	if loc.Path != "" {
		d.files.tickets = nil
	}
	return loc, err
}

func (c *folderChoice) pick() (Location, error) {
	loc, err := c.pickDirectory("选择只读分析目录")
	if loc.Path != "" {
		loc.Name += " · 只读"
	}
	return loc, err
}

func (c *folderChoice) pickDirectory(title string) (Location, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: mygo.FocusedWindow(), Title: title, Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return Location{}, err
	}
	path := filepath.Clean(paths[0])
	if err := scan.CheckPath(path); err != nil {
		return Location{}, err
	}
	c.mu.Lock()
	c.path = path
	c.mu.Unlock()
	return Location{Name: filepath.Base(path), Path: path}, nil
}

func resolve(root, relative string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", errors.New("请先选择目录")
	}
	if relative == "" {
		return root, nil
	}
	if !filepath.IsLocal(relative) || filepath.Clean(relative) != relative || relative == "." {
		return "", errors.New("请选择当前目录下的文件夹")
	}
	return filepath.Join(root, relative), nil
}

func contains(root, path string) bool {
	if root == "" {
		return false
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

func (d *Disk) AnalyzeChosen(ctx context.Context, relative string) (Breakdown, error) {
	path, err := resolve(d.choice.current(), relative)
	if err != nil {
		return Breakdown{}, err
	}
	d.resetReview()
	return readOnly(ctx, path, d.home)
}

func (d *Disk) isAllowedPath(path string) bool {
	growthMu.Lock()
	growthPath := d.growthPaths[path]
	growthMu.Unlock()
	d.worktrees.mu.Lock()
	worktreePath := d.worktrees.visible[path]
	d.worktrees.mu.Unlock()
	d.aiModels.mu.Lock()
	aiPath := d.aiModels.visible[path]
	d.aiModels.mu.Unlock()
	d.xcode.mu.Lock()
	xcodePath := d.xcode.visible[path]
	d.xcode.mu.Unlock()
	d.hidden.mu.Lock()
	hiddenPath := d.hidden.visible[path]
	d.hidden.mu.Unlock()
	d.residuals.mu.Lock()
	residualPath := d.residuals.visible[path]
	d.residuals.mu.Unlock()
	d.ideCaches.mu.Lock()
	idePath := d.ideCaches.visible[path]
	d.ideCaches.mu.Unlock()
	d.toolchains.mu.Lock()
	toolchainPath := d.toolchains.visible[path]
	d.toolchains.mu.Unlock()
	d.appCaches.mu.Lock()
	appCachePath := d.appCaches.visible[path]
	d.appCaches.mu.Unlock()
	d.installers.mu.Lock()
	installerPath := d.installers.visible[path]
	d.installers.mu.Unlock()
	d.archives.mu.Lock()
	archivePath := d.archives.visible[path]
	d.archives.mu.Unlock()
	d.sysHealth.mu.Lock()
	agentPath := d.sysHealth.visible[path]
	d.sysHealth.mu.Unlock()
	d.ports.mu.Lock()
	portPath := d.ports.visible[path]
	d.ports.mu.Unlock()
	allowed := growthPath || worktreePath || aiPath || xcodePath || hiddenPath || residualPath || idePath || toolchainPath || appCachePath || installerPath || archivePath || agentPath || portPath || d.volumeAllowed(path) || contains(d.projects.root.current(), path) || contains(d.choice.current(), path) || contains(d.largeChoice.current(), path) || contains(d.duplicateChoice.current(), path)
	if !allowed {
		for _, root := range d.DuplicateFolders() {
			if contains(root, path) {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		for _, loc := range d.Locations() {
			if contains(loc.Path, path) {
				allowed = true
				break
			}
		}
	}
	return allowed || d.cachePath(path)
}

func (d *Disk) Reveal(path string) error {
	if !d.isAllowedPath(path) || scan.CheckPath(path) != nil {
		return errors.New("该位置已变化或无法访问")
	}
	mygo.Shell.ShowItemInFolder(path)
	return nil
}

func rows(path string, tree scan.Result) Breakdown {
	b := Breakdown{Bytes: tree.Bytes, Warnings: tree.Warnings, Items: make([]Directory, 0, len(tree.Items))}
	for _, item := range tree.Items {
		b.Items = append(b.Items, Directory{Name: item.Name, Path: filepath.Join(path, item.Name),
			Folder: item.Folder, ModifiedAt: item.ModifiedAt, Bytes: item.Bytes})
	}
	return b
}

func developerCaches(home string) []Item {
	cache, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cache) {
		return nil
	}
	npm := filepath.Join(home, ".npm", "_cacache")
	if runtime.GOOS == "windows" {
		npm = filepath.Join(cache, "npm-cache", "_cacache")
	}
	return []Item{
		{Kind: "go", Name: "Go 构建缓存", Path: filepath.Join(cache, "go-build")},
		{Kind: "npm", Name: "npm 包缓存", Path: npm},
	}
}

func webCaches() []rules.Root {
	cache, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cache) {
		return nil
	}
	var dirs []string
	switch runtime.GOOS {
	case "windows":
		dirs = []string{"Google/Chrome/User Data", "Microsoft/Edge/User Data", "BraveSoftware/Brave-Browser/User Data", "Chromium/User Data"}
	case "linux":
		dirs = []string{"google-chrome", "microsoft-edge", "BraveSoftware/Brave-Browser", "chromium"}
	case "darwin":
		dirs = []string{"Google/Chrome", "Microsoft Edge", "BraveSoftware/Brave-Browser", "Chromium"}
	}
	var roots []rules.Root
	for _, dir := range dirs {
		roots = append(roots, rules.Root{Base: filepath.Join(cache, dir), Kind: "web", Depth: 6})
	}
	return roots
}

// Read-only suggestions never carry a review ID. Only the guarded macOS
// analysis can produce a ticket for the native confirmation dialog.
func readOnly(ctx context.Context, path, home string) (Breakdown, error) {
	return inspectReadOnly(ctx, path, home, new(scan.Session), false)
}

func inspectReadOnly(ctx context.Context, path, home string, session *scan.Session, summary bool) (Breakdown, error) {
	caches := developerCaches(home)
	browsers := webCaches()
	hints := make(map[string]Advice)
	now := time.Now()
	visit := func(rel string, size, modified int64, mode fs.FileMode) {
		if size == 0 || !rules.Expired(modified, now, 7) {
			return
		}
		full := filepath.Join(path, filepath.FromSlash(rel))
		matched := false
		for _, item := range caches {
			if !strings.HasPrefix(full, item.Path+string(filepath.Separator)) {
				continue
			}
			name := filepath.ToSlash(full[len(item.Path)+1:])
			if rules.CacheEntry(item.Kind, name, false, uint16(mode.Perm())) {
				matched = true
				break
			}
		}
		if !matched {
			for _, rule := range browsers {
				if !strings.HasPrefix(full, rule.Base+string(filepath.Separator)) {
					continue
				}
				if kind, days := rule.Classify(full); kind != "" && rules.Expired(modified, now, days) {
					matched = true
					break
				}
			}
		}
		if !matched {
			return
		}
		name, _, _ := strings.Cut(rel, "/")
		if summary {
			name = filepath.Base(path)
		}
		hint := hints[name]
		hint.State = "candidate"
		hint.Reason = "路径和文件名符合已知缓存格式，修改时间已满 7 天。未核验占用和所有者，仅供查看。"
		hint.Count++
		hint.Bytes += size
		hints[name] = hint
	}
	var result Breakdown
	if summary {
		tree, err := session.Tree(ctx, path, visit)
		if err != nil {
			return Breakdown{}, err
		}
		result = Breakdown{Bytes: tree.Bytes, Warnings: tree.Warnings, Items: []Directory{{Name: filepath.Base(path), Path: path, Folder: true, Bytes: tree.Bytes, ModifiedAt: tree.ModifiedAt}}}
	} else {
		var err error
		result, err = measureDirectory(ctx, session, path, visit)
		if err != nil {
			return Breakdown{}, err
		}
	}
	result.ReadOnly = true
	for i, row := range result.Items {
		hint, ok := hints[row.Name]
		if !ok {
			hint = Advice{State: "unknown", Reason: "没有匹配到已知旧缓存。仅凭名称、大小或修改时间无法判断能否删除。"}
		}
		result.Items[i].Advice = hint
	}
	return result, nil
}
