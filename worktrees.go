package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type worktreeState struct {
	mu           sync.Mutex
	root         folderChoice
	visible      map[string]bool
	tickets      map[string]Worktree
	pruneTickets map[string]Worktree
	confirm      func(context.Context, Worktree) (bool, error)
	confirmPrune func(context.Context, Worktree) (bool, error)
}

type Worktree struct {
	ID         string `json:"id,omitempty"`
	PruneID    string `json:"pruneId,omitempty"`
	Repo       string `json:"repo,omitempty"`
	RepoRoot   string `json:"repoRoot,omitempty"`
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	Head       string `json:"head"`
	Main       bool   `json:"main"`
	Locked     bool   `json:"locked"`
	Missing    bool   `json:"missing"`
	Prunable   bool   `json:"prunable,omitempty"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	Eligible   bool   `json:"eligible"`
	Reason     string `json:"reason"`
	Detail     string `json:"detail,omitempty"`
	identity   scan.Stamp
	admin      scan.Stamp
}

type WorktreeReport struct {
	ReadOnly      bool       `json:"readOnly"`
	Workspace     bool       `json:"workspace,omitempty"`
	ReposScanned  int        `json:"reposScanned,omitempty"`
	Items         []Worktree `json:"items"`
	EligibleBytes int64      `json:"eligibleBytes"`
}

var errGit = errors.New("无法读取 Git 工作树，请安装 Git 并选择仓库根目录或包含 Git 仓库的工作区")
var errTreeChanged = errors.New("工作树状态已变化或正在使用，请重新扫描")

// Do not inherit a caller's repository, index, global filters, credential
// helpers or alternate Git executable directory. Disable lazy network access.
func localGit(ctx context.Context, dir string, args ...string) (string, error) {
	argv := []string{"--no-pager", "--no-replace-objects", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.quotePath=false", "-c", "core.pager=cat", "-c", "maintenance.auto=false"}
	cmd := exec.CommandContext(ctx, "git", append(argv, args...)...)
	cmd.Dir = dir
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1")
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", errGit
	}
	return string(out), nil
}

func gitPath(ctx context.Context, dir, option string) string {
	out, err := localGit(ctx, dir, "rev-parse", "--path-format=absolute", option)
	if err != nil {
		return ""
	}
	return filepath.Clean(strings.TrimSuffix(out, "\n"))
}

func parseWorktrees(raw string) ([]Worktree, error) {
	var items []Worktree
	seen := map[string]bool{}
	for record := range strings.SplitSeq(strings.TrimSuffix(raw, "\x00\x00"), "\x00\x00") {
		var w Worktree
		for field := range strings.SplitSeq(record, "\x00") {
			key, value, _ := strings.Cut(field, " ")
			switch key {
			case "worktree":
				w.Path = filepath.FromSlash(value)
			case "branch":
				w.Branch = strings.TrimPrefix(value, "refs/heads/")
			case "HEAD":
				w.Head = value
			case "detached":
				w.Branch = "分离 HEAD"
			case "locked":
				w.Locked = true
			case "prunable":
				w.Missing = true
				w.Prunable = true
			case "bare":
				return nil, errors.New("暂不支持裸仓库，请选择普通 Git 仓库")
			default:
				return nil, errGit
			}
		}
		if !filepath.IsAbs(w.Path) || w.Path != filepath.Clean(w.Path) || seen[w.Path] || !utf8.ValidString(record) || strings.IndexFunc(w.Path, unicode.IsControl) >= 0 {
			return nil, errGit
		}
		seen[w.Path] = true
		w.Main = len(items) == 0
		items = append(items, w)
	}
	return items, nil
}

// Resolve both ends of the link before traversing paths listed by a repository.
func checkWorktree(ctx context.Context, primary string, w *Worktree) bool {
	if scan.CheckPath(w.Path) != nil {
		return false
	}
	id, err := scan.Identify(w.Path, true)
	if err != nil || id.Inode == 0 {
		return false
	}
	w.identity = id
	if w.Main {
		return true
	}
	if contains(w.Path, primary) || contains(filepath.Join(primary, ".git"), w.Path) {
		return false
	}
	common := filepath.Join(primary, ".git")
	dot := filepath.Join(w.Path, ".git")
	if scan.CheckPath(dot) != nil {
		return false
	}
	st, err := os.Lstat(dot)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	admin := gitPath(ctx, w.Path, "--absolute-git-dir")
	if filepath.Dir(admin) != filepath.Join(common, "worktrees") || scan.CheckPath(admin) != nil || gitPath(ctx, w.Path, "--git-common-dir") != common || gitPath(ctx, w.Path, "--show-toplevel") != w.Path {
		return false
	}
	w.admin, err = scan.Identify(admin, true)
	if err != nil || w.admin.Inode == 0 {
		return false
	}
	backlink := filepath.Join(admin, "gitdir")
	if scan.CheckPath(backlink) != nil {
		return false
	}
	st, err = os.Lstat(backlink)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 32768 {
		return false
	}
	raw, err := os.ReadFile(backlink)
	return err == nil && filepath.Clean(strings.TrimSuffix(string(raw), "\n")) == dot
}

func formatCompactBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f KiB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func summarizeStatusEntries(ctx context.Context, root, status string) string {
	top := map[string]bool{}
	for entry := range strings.SplitSeq(status, "\x00") {
		if len(entry) < 4 {
			continue
		}
		rel := entry[3:]
		rel = strings.TrimSuffix(rel, "/")
		if rel == "" {
			continue
		}
		first, _, _ := strings.Cut(rel, "/")
		if first != "" && first != "." && first != ".." {
			top[first] = true
		}
	}
	type sized struct {
		name  string
		bytes int64
	}
	var list []sized
	for name := range top {
		p := filepath.Join(root, name)
		var size int64
		if st, err := os.Lstat(p); err == nil {
			if st.IsDir() {
				if res, err := scan.Tree(ctx, p, nil); err == nil {
					size = res.Bytes
				}
			} else if st.Mode().IsRegular() {
				size = st.Size()
			}
		}
		list = append(list, sized{name: name, bytes: size})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].bytes != list[j].bytes {
			return list[i].bytes > list[j].bytes
		}
		return list[i].name < list[j].name
	})
	if len(list) == 0 {
		return ""
	}
	limit := min(len(list), 3)
	parts := make([]string, 0, limit)
	for _, item := range list[:limit] {
		if item.bytes > 0 {
			parts = append(parts, fmt.Sprintf("%s (%s)", item.name, formatCompactBytes(item.bytes)))
		} else {
			parts = append(parts, item.name)
		}
	}
	if len(list) > limit {
		parts = append(parts, fmt.Sprintf("等 %d 项", len(list)))
	}
	return strings.Join(parts, "、")
}

func worktreeBlock(ctx context.Context, w Worktree) (string, string) {
	if w.Locked {
		return "已锁定", ""
	}
	if w.Branch == "" || len(w.Head) < 40 {
		return "无法核实提交", ""
	}
	admin := gitPath(ctx, w.Path, "--absolute-git-dir")
	if admin == "" {
		return "无法核实工作树", ""
	}
	for _, flag := range []string{"index.lock", "HEAD.lock", "rebase-apply", "rebase-merge", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_START", "sequencer", "modules"} {
		if _, err := os.Lstat(filepath.Join(admin, flag)); !os.IsNotExist(err) {
			return "有未完成操作或子模块", ""
		}
	}
	// Git status and worktree remove may invoke clean filters. Refuse
	// repositories with local filter commands before either operation.
	keys, err := localGit(ctx, w.Path, "config", "--name-only", "--list", "-z")
	if err != nil || strings.Contains(strings.ToLower(keys), "filter.") {
		return "存在自定义过滤器或配置不可读", ""
	}
	index, err := localGit(ctx, w.Path, "ls-files", "-v", "--stage", "-z")
	if err != nil {
		return "无法读取索引", ""
	}
	var files []string
	for line := range strings.SplitSeq(index, "\x00") {
		if line == "" {
			continue
		}
		_, file, ok := strings.Cut(line, "\t")
		if !ok {
			return "无法核实索引", ""
		}
		files = append(files, file)
		if !strings.HasPrefix(line, "H 100644 ") && !strings.HasPrefix(line, "H 100755 ") {
			return "含子模块、链接或特殊索引项", ""
		}
	}
	status, err := localGit(ctx, w.Path, "status", "--porcelain=v1", "-z", "--ignored", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return "无法核实工作区状态", ""
	}
	if status != "" {
		detail := summarizeStatusEntries(ctx, w.Path, status)
		if strings.HasPrefix(status, "!! ") {
			return "含被忽略的文件", detail
		}
		return "有改动或未跟踪文件", detail
	}
	if scan.CheckCheckout(ctx, w.Path, files) != nil {
		return "含额外目录、链接或受保护内容", ""
	}
	refs, err := localGit(ctx, w.Path, "for-each-ref", "--count=1", "--format=%(refname)", "--contains=HEAD", "refs/remotes/")
	if err != nil || strings.TrimSpace(refs) == "" {
		return "未确认提交已推送", ""
	}
	return "", ""
}

func findPrunableAdmin(primary, worktreePath string) (string, bool) {
	if _, err := os.Lstat(worktreePath); !os.IsNotExist(err) {
		return "", false
	}
	wtDir := filepath.Join(primary, ".git", "worktrees")
	if scan.CheckPath(wtDir) != nil {
		return "", false
	}
	entries, err := os.ReadDir(wtDir)
	if err != nil {
		return "", false
	}
	wantDot := filepath.Join(worktreePath, ".git")
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		admin := filepath.Join(wtDir, entry.Name())
		if scan.CheckPath(admin) != nil {
			continue
		}
		if _, err := os.Lstat(filepath.Join(admin, "locked")); !os.IsNotExist(err) {
			continue
		}
		backlink := filepath.Join(admin, "gitdir")
		st, err := os.Lstat(backlink)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 32768 {
			continue
		}
		raw, err := os.ReadFile(backlink)
		if err != nil {
			continue
		}
		if filepath.Clean(strings.TrimSuffix(string(raw), "\n")) == wantDot {
			return admin, true
		}
	}
	return "", false
}

func inspectTree(ctx context.Context, primary, selected string, w *Worktree, busy func(string) bool) {
	w.Repo = filepath.Base(primary)
	w.RepoRoot = primary
	if w.Missing || !checkWorktree(ctx, primary, w) {
		w.Missing = true
		if !w.Main && !w.Locked {
			if _, ok := findPrunableAdmin(primary, w.Path); ok {
				w.Prunable = true
				w.Reason = "目录已缺失 · 可清理失效登记"
				return
			}
		}
		w.Prunable = false
		w.Reason = "路径缺失或关联无法核实"
		return
	}
	w.Prunable = false
	inUse := busy != nil && runtime.GOOS == "darwin" && busy(w.Path)
	session := scan.Session{Exclude: scan.Exclusions{".git"}}
	result, err := session.Tree(ctx, w.Path, func(rel string, _ int64, _ int64, _ os.FileMode) {
		if busy != nil && !inUse && busy(filepath.Join(w.Path, filepath.FromSlash(rel))) {
			inUse = true
		}
	})
	w.Bytes, w.ModifiedAt = result.Bytes, result.LatestModifiedAt
	switch {
	case err != nil || result.Warnings != 0:
		w.Reason = "无法完整统计"
	case w.Main:
		w.Reason = "主工作树"
	case w.Path == selected:
		w.Reason = "当前选择的工作树"
	case inUse:
		w.Reason = "文件正在使用"
	default:
		w.Reason, w.Detail = worktreeBlock(ctx, *w)
		if w.Reason == "" {
			w.Eligible = true
			w.Reason = "可核对"
		}
	}
}

func listWorktrees(ctx context.Context, root string) ([]Worktree, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if scan.CheckPath(root) != nil || gitPath(ctx, root, "--show-toplevel") != root {
		return nil, errGit
	}
	raw, err := localGit(ctx, root, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	items, err := parseWorktrees(raw)
	if err != nil {
		return nil, err
	}
	common := filepath.Join(items[0].Path, ".git")
	if scan.CheckPath(common) != nil || gitPath(ctx, root, "--git-common-dir") != common {
		return nil, errGit
	}
	for _, w := range items {
		if w.Path == root {
			return items, nil
		}
	}
	return nil, errGit
}

var skipWorkspaceDirs = map[string]bool{
	"node_modules": true, "target": true, "build": true, "dist": true,
	"vendor": true, ".git": true, "DerivedData": true, "Pods": true,
}

func discoverWorkspaceRepos(ctx context.Context, root string) ([][]Worktree, int, error) {
	if scan.CheckPath(root) != nil {
		return nil, 0, errGit
	}
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() {
		return nil, 0, errGit
	}
	seenPrimary := map[string]bool{}
	var groups [][]Worktree
	reposScanned := 0
	const maxDepth = 3

	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > maxDepth {
			return nil
		}
		if depth > 0 {
			if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
				if items, err := listWorktrees(ctx, dir); err == nil && len(items) > 0 {
					primary := items[0].Path
					if !seenPrimary[primary] {
						seenPrimary[primary] = true
						reposScanned++
						if len(items) > 1 {
							groups = append(groups, items)
						}
					}
					return nil
				}
			}
		}
		if depth == maxDepth {
			return nil
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := entry.Name()
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || strings.HasPrefix(name, ".") || skipWorkspaceDirs[name] || strings.HasSuffix(strings.ToLower(name), ".app") {
				continue
			}
			if err := walk(filepath.Join(dir, name), depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, 0); err != nil {
		return nil, 0, err
	}
	return groups, reposScanned, nil
}

func scanWorktrees(ctx context.Context, root string) (WorktreeReport, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	if items, err := listWorktrees(ctx, root); err == nil {
		r := WorktreeReport{ReadOnly: true, ReposScanned: 1, Items: items}
		for i := range items {
			inspectTree(ctx, items[0].Path, root, &items[i], nil)
			if ctx.Err() != nil {
				return WorktreeReport{}, ctx.Err()
			}
			if items[i].Eligible {
				r.EligibleBytes += items[i].Bytes
			}
		}
		sortWorktrees(r.Items)
		return r, nil
	} else if !errors.Is(err, errGit) {
		return WorktreeReport{}, err
	}

	// Workspace mode: scan child repositories that have linked worktrees.
	groups, scanned, err := discoverWorkspaceRepos(ctx, root)
	if err != nil {
		return WorktreeReport{}, err
	}
	if scanned == 0 {
		return WorktreeReport{}, errGit
	}
	r := WorktreeReport{ReadOnly: true, Workspace: true, ReposScanned: scanned, Items: []Worktree{}}
	for _, items := range groups {
		primary := items[0].Path
		for i := range items {
			inspectTree(ctx, primary, "", &items[i], nil)
			if ctx.Err() != nil {
				return WorktreeReport{}, ctx.Err()
			}
			if items[i].Eligible {
				r.EligibleBytes += items[i].Bytes
			}
			r.Items = append(r.Items, items[i])
		}
	}
	sortWorktrees(r.Items)
	return r, nil
}

func sortWorktrees(items []Worktree) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Eligible != items[j].Eligible {
			return items[i].Eligible
		}
		if items[i].Prunable != items[j].Prunable {
			return items[i].Prunable
		}
		return items[i].Bytes > items[j].Bytes
	})
}

func (d *Disk) ChooseWorktreeRepo() (Location, error) {
	s := &d.worktrees
	s.mu.Lock()
	defer s.mu.Unlock()
	loc, err := s.root.pickDirectory("选择 Git 仓库或包含仓库的工作区")
	if loc.Path != "" {
		s.tickets = nil
		s.pruneTickets = nil
	}
	return loc, err
}

func (d *Disk) Worktrees(ctx context.Context) (WorktreeReport, error) {
	s := &d.worktrees
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	s.pruneTickets = nil
	r, err := scanWorktrees(ctx, s.root.current())
	if err != nil {
		return r, err
	}
	s.visible = map[string]bool{}
	s.tickets = map[string]Worktree{}
	s.pruneTickets = map[string]Worktree{}
	for i, item := range r.Items {
		if !item.Missing {
			s.visible[item.Path] = true
		}
		if item.Eligible {
			id := rand.Text()
			s.tickets[id] = item
			r.Items[i].ID = id
			r.ReadOnly = false
		} else if item.Prunable {
			pid := rand.Text()
			s.pruneTickets[pid] = item
			r.Items[i].PruneID = pid
		}
	}
	return r, nil
}

func confirmWorktree(ctx context.Context, w Worktree) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: "直接移除这个 Git 工作树？",
		Detail:  fmt.Sprintf("%s\n%s · %.12s\n\nGit 会直接删除工作目录和它的登记信息，不经过回收站。保留分支和远端仓库。请先关闭相关编辑器和终端。", w.Path, w.Branch, w.Head),
		Buttons: []string{"取消", "移除工作树"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func confirmPruneWorktree(ctx context.Context, w Worktree) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: "清理这条失效的工作树登记？",
		Detail:  fmt.Sprintf("仓库：%s\n原路径（已不存在）：%s\n分支：%s\n\n仅移除 .git/worktrees 中对应的失效登记目录，不删除分支或其他工作树。", w.RepoRoot, w.Path, w.Branch),
		Buttons: []string{"取消", "清理登记"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) RemoveWorktree(ctx context.Context, id string) (bool, error) {
	s := &d.worktrees
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.tickets[id]
	if !ok {
		return false, errTreeChanged
	}
	confirm := s.confirm
	if confirm == nil {
		confirm = confirmWorktree
	}
	ok, err := confirm(ctx, item)
	if err != nil || !ok {
		return false, err
	}
	s.tickets = nil
	s.pruneTickets = nil
	if !d.moving.CompareAndSwap(false, true) {
		return false, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	root := item.RepoRoot
	if root == "" {
		root = s.root.current()
	}
	selected := ""
	if s.root.current() == root {
		selected = root
	}
	items, err := listWorktrees(ctx, root)
	if err != nil {
		return false, err
	}
	busy, err := busyFiles(ctx)
	if err != nil {
		return false, err
	}
	for _, w := range items {
		if w.Path != item.Path {
			continue
		}
		inspectTree(ctx, items[0].Path, selected, &w, busy)
		if !w.Eligible || w != item || ctx.Err() != nil {
			return false, errTreeChanged
		}
		latest, err := listWorktrees(ctx, root)
		if err != nil {
			return false, err
		}
		valid := false
		for _, candidate := range latest {
			if candidate.Path == w.Path && !candidate.Main && !candidate.Missing && !candidate.Locked && candidate.Head == w.Head && candidate.Branch == w.Branch && checkWorktree(ctx, latest[0].Path, &candidate) && candidate.identity == w.identity && candidate.admin == w.admin {
				valid = true
				break
			}
		}
		if !valid {
			return false, errTreeChanged
		}
		if _, err := localGit(ctx, root, "worktree", "remove", "--", w.Path); err != nil {
			return false, errors.New("Git 未确认移除成功，请重新扫描。不会强制移除。")
		}
		return true, nil
	}
	return false, errTreeChanged
}

func (d *Disk) PruneWorktree(ctx context.Context, id string) (bool, error) {
	s := &d.worktrees
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.pruneTickets[id]
	if !ok {
		return false, errTreeChanged
	}
	confirm := s.confirmPrune
	if confirm == nil {
		confirm = confirmPruneWorktree
	}
	ok, err := confirm(ctx, item)
	if err != nil || !ok {
		return false, err
	}
	s.tickets = nil
	s.pruneTickets = nil
	if !d.moving.CompareAndSwap(false, true) {
		return false, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	root := item.RepoRoot
	if root == "" {
		root = s.root.current()
	}
	items, err := listWorktrees(ctx, root)
	if err != nil {
		return false, err
	}
	for _, w := range items {
		if w.Path != item.Path {
			continue
		}
		if w.Main || w.Locked || !w.Missing {
			return false, errTreeChanged
		}
		admin, ok := findPrunableAdmin(items[0].Path, w.Path)
		if !ok || filepath.Dir(admin) != filepath.Join(items[0].Path, ".git", "worktrees") {
			return false, errTreeChanged
		}
		if err := os.RemoveAll(admin); err != nil {
			return false, errors.New("无法移除失效登记，请检查权限后重试")
		}
		return true, nil
	}
	return false, errTreeChanged
}
