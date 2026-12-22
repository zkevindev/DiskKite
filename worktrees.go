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
	mu      sync.Mutex
	root    folderChoice
	visible map[string]bool
	tickets map[string]Worktree
	confirm func(context.Context, Worktree) (bool, error)
}

type Worktree struct {
	ID         string `json:"id,omitempty"`
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	Head       string `json:"head"`
	Main       bool   `json:"main"`
	Locked     bool   `json:"locked"`
	Missing    bool   `json:"missing"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	Eligible   bool   `json:"eligible"`
	Reason     string `json:"reason"`
	identity   scan.Stamp
	admin      scan.Stamp
}

type WorktreeReport struct {
	ReadOnly      bool       `json:"readOnly"`
	Items         []Worktree `json:"items"`
	EligibleBytes int64      `json:"eligibleBytes"`
}

var errGit = errors.New("无法读取 Git 工作树，请安装 Git 并选择仓库根目录")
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

func worktreeBlock(ctx context.Context, w Worktree) string {
	if w.Locked {
		return "已锁定"
	}
	if w.Branch == "" || len(w.Head) < 40 {
		return "无法核实提交"
	}
	admin := gitPath(ctx, w.Path, "--absolute-git-dir")
	if admin == "" {
		return "无法核实工作树"
	}
	for _, flag := range []string{"index.lock", "HEAD.lock", "rebase-apply", "rebase-merge", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_START", "sequencer", "modules"} {
		if _, err := os.Lstat(filepath.Join(admin, flag)); !os.IsNotExist(err) {
			return "有未完成操作或子模块"
		}
	}
	// Git status and worktree remove may invoke clean filters. Refuse
	// repositories with local filter commands before either operation.
	keys, err := localGit(ctx, w.Path, "config", "--name-only", "--list", "-z")
	if err != nil || strings.Contains(strings.ToLower(keys), "filter.") {
		return "存在自定义过滤器或配置不可读"
	}
	index, err := localGit(ctx, w.Path, "ls-files", "-v", "--stage", "-z")
	if err != nil {
		return "无法读取索引"
	}
	var files []string
	for line := range strings.SplitSeq(index, "\x00") {
		if line == "" {
			continue
		}
		_, file, ok := strings.Cut(line, "\t")
		if !ok {
			return "无法核实索引"
		}
		files = append(files, file)
		if !strings.HasPrefix(line, "H 100644 ") && !strings.HasPrefix(line, "H 100755 ") {
			return "含子模块、链接或特殊索引项"
		}
	}
	status, err := localGit(ctx, w.Path, "status", "--porcelain=v1", "-z", "--ignored", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return "无法核实工作区状态"
	}
	if status != "" {
		if strings.HasPrefix(status, "!! ") {
			return "含被忽略的文件"
		}
		return "有改动或未跟踪文件"
	}
	if scan.CheckCheckout(ctx, w.Path, files) != nil {
		return "含额外目录、链接或受保护内容"
	}
	refs, err := localGit(ctx, w.Path, "for-each-ref", "--count=1", "--format=%(refname)", "--contains=HEAD", "refs/remotes/")
	if err != nil || strings.TrimSpace(refs) == "" {
		return "未确认提交已推送"
	}
	return ""
}

func inspectTree(ctx context.Context, primary, selected string, w *Worktree, busy func(string) bool) {
	if w.Missing || !checkWorktree(ctx, primary, w) {
		w.Missing = true
		w.Reason = "路径缺失或关联无法核实"
		return
	}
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
		w.Reason = worktreeBlock(ctx, *w)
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

func scanWorktrees(ctx context.Context, root string) (WorktreeReport, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	items, err := listWorktrees(ctx, root)
	if err != nil {
		return WorktreeReport{}, err
	}
	r := WorktreeReport{ReadOnly: true, Items: items}
	for i := range items {
		inspectTree(ctx, items[0].Path, root, &items[i], nil)
		if ctx.Err() != nil {
			return WorktreeReport{}, ctx.Err()
		}
		if items[i].Eligible {
			r.EligibleBytes += items[i].Bytes
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Eligible != items[j].Eligible {
			return items[i].Eligible
		}
		return items[i].Bytes > items[j].Bytes
	})
	return r, nil
}

func (d *Disk) ChooseWorktreeRepo() (Location, error) {
	s := &d.worktrees
	s.mu.Lock()
	defer s.mu.Unlock()
	loc, err := s.root.pickDirectory("选择本机 Git 仓库根目录")
	if loc.Path != "" {
		s.tickets = nil
	}
	return loc, err
}

func (d *Disk) Worktrees(ctx context.Context) (WorktreeReport, error) {
	s := &d.worktrees
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	r, err := scanWorktrees(ctx, s.root.current())
	if err != nil {
		return r, err
	}
	s.visible = map[string]bool{}
	s.tickets = map[string]Worktree{}
	for i, item := range r.Items {
		if !item.Missing {
			s.visible[item.Path] = true
		}
		if item.Eligible {
			id := rand.Text()
			s.tickets[id] = item
			r.Items[i].ID = id
			r.ReadOnly = false
		}
	}
	return r, nil
}

func confirmWorktree(ctx context.Context, w Worktree) (bool, error) {
	parent := mygo.CallerWindow(ctx)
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
	if !d.moving.CompareAndSwap(false, true) {
		return false, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	root := s.root.current()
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
		inspectTree(ctx, items[0].Path, root, &w, busy)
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
