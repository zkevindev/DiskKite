package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitFixture(t *testing.T) (*Disk, string, string, func(...string)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is unavailable")
	}
	d := testDisk(t)
	root := filepath.Join(d.home, "main")
	linked := filepath.Join(d.home, "feature tree")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=DiskKite Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.autocrlf=false"}, args...)...)
		cmd.Dir = root
		for _, v := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %.400s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".env\nnode_modules/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	projectFiles(t, root, "code.txt")
	run("add", "--all")
	run("commit", "-qm", "initial")
	run("update-ref", "refs/remotes/origin/main", "HEAD")
	run("worktree", "add", "-q", "-b", "feature", linked)
	d.worktrees.root.path = root
	d.worktrees.confirm = func(context.Context, Worktree) (bool, error) { t.Fatal("unexpected confirmation"); return false, nil }
	return d, root, linked, run
}

func TestWorktreeRemoval(t *testing.T) {
	d, root, linked, run := gitFixture(t)
	ctx := t.Context()
	ro, err := scanWorktrees(ctx, root)
	if err != nil || !ro.ReadOnly || len(ro.Items) != 2 || !ro.Items[0].Eligible || ro.Items[0].ID != "" || ro.Items[0].Branch != "feature" || ro.Items[0].Bytes < 1 || !ro.Items[1].Main || ro.Items[1].Eligible {
		t.Fatal(ro, err)
	}
	get := func() string {
		r, err := d.Worktrees(ctx)
		if err != nil || r.ReadOnly || len(r.Items) != 2 || r.Items[0].ID == "" || r.Items[0].Path != linked {
			t.Fatal(r, err)
		}
		return r.Items[0].ID
	}
	stale, id := get(), get()
	for _, key := range []string{"", stale, linked, root} {
		if _, err := d.RemoveWorktree(ctx, key); err == nil {
			t.Fatal("accepted", key)
		}
	}
	d.worktrees.confirm = func(context.Context, Worktree) (bool, error) { return false, nil }
	if ok, err := d.RemoveWorktree(ctx, id); err != nil || ok {
		t.Fatal(ok, err)
	}
	d.worktrees.confirm = func(context.Context, Worktree) (bool, error) { projectFiles(t, linked, ".env"); return true, nil }
	if ok, err := d.RemoveWorktree(ctx, id); ok || err == nil {
		t.Fatal("accepted ignored file")
	}
	if err = os.Remove(filepath.Join(linked, ".env")); err != nil {
		t.Fatal(err)
	}
	d.worktrees.confirm = func(_ context.Context, w Worktree) (bool, error) { return w.Path == linked, nil }
	id = get()
	if ok, err := d.RemoveWorktree(ctx, id); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err = os.Stat(linked); !os.IsNotExist(err) {
		t.Fatal("worktree still present", err)
	}
	run("show-ref", "--verify", "refs/heads/feature")
	run("show-ref", "--verify", "refs/remotes/origin/main")
	if _, err = os.Stat(filepath.Join(root, "code.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := d.RemoveWorktree(ctx, id); err == nil {
		t.Fatal("reused ticket")
	}
}

func TestWorktreeProtections(t *testing.T) {
	d, root, linked, run := gitFixture(t)
	check := func(reason string) {
		t.Helper()
		r, err := d.Worktrees(t.Context())
		if err != nil || !r.ReadOnly {
			t.Fatal(r, err)
		}
		for _, item := range r.Items {
			if item.Path == linked && strings.Contains(item.Reason, reason) && item.ID == "" {
				return
			}
		}
		t.Fatal(reason, r)
	}
	run("worktree", "lock", linked)
	check("锁定")
	run("worktree", "unlock", linked)
	d.worktrees.root.path = linked
	check("当前选择")
	d.worktrees.root.path = root
	empty := filepath.Join(linked, "untracked empty folder")
	if err := os.Mkdir(empty, 0700); err != nil {
		t.Fatal(err)
	}
	check("额外目录")
	if err := os.Remove(empty); err != nil {
		t.Fatal(err)
	}
	projectFiles(t, linked, "node_modules/package/index.js")
	check("忽略")
	if err := os.RemoveAll(filepath.Join(linked, "node_modules")); err != nil {
		t.Fatal(err)
	}
	projectFiles(t, linked, "local")
	check("改动")
	run("-C", linked, "add", "local")
	check("改动")
	run("-C", linked, "commit", "-qm", "local only")
	check("推送")
	run("-C", linked, "update-index", "--assume-unchanged", "code.txt")
	check("特殊索引")
	run("config", "filter.example.clean", "false")
	check("过滤器")
	cancelled, stop := context.WithCancel(t.Context())
	stop()
	if _, err := d.Worktrees(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestWorktreeMissingAndDetached(t *testing.T) {
	d, root, _, run := gitFixture(t)
	other := filepath.Join(d.home, "另一个工作树")
	run("worktree", "add", "--detach", other)
	r, err := scanWorktrees(t.Context(), root)
	if err != nil || len(r.Items) != 3 {
		t.Fatal(r, err)
	}
	found := false
	for _, w := range r.Items {
		if w.Path == other && w.Eligible && w.Branch == "分离 HEAD" {
			found = true
		}
	}
	if !found {
		t.Fatal(r)
	}
	if err := os.Rename(other, other+" moved"); err != nil {
		t.Fatal(err)
	}
	r, err = scanWorktrees(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range r.Items {
		if w.Path == other && w.Missing && !w.Eligible && w.Prunable {
			// Verify PruneWorktree removes only the stale registration.
			gui, err := d.Worktrees(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var pid string
			for _, gw := range gui.Items {
				if gw.Path == other {
					pid = gw.PruneID
				}
			}
			if pid == "" {
				t.Fatal("missing prune ticket", gui)
			}
			d.worktrees.confirmPrune = func(context.Context, Worktree) (bool, error) { return true, nil }
			ok, err := d.PruneWorktree(t.Context(), pid)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
			after, err := scanWorktrees(t.Context(), root)
			if err != nil || len(after.Items) != 2 {
				t.Fatal("stale registration still listed", after, err)
			}
			return
		}
	}
	t.Fatal(r)
}

func TestWorktreeWorkspaceAndIgnoredDetail(t *testing.T) {
	d, root, linked, _ := gitFixture(t)
	projectFiles(t, linked, "node_modules/big-pkg/bundle.js")

	// Scan parent workspace directory (contains main repo + linked worktree).
	d.worktrees.root.path = d.home
	r, err := d.Worktrees(t.Context())
	if err != nil || !r.Workspace || r.ReposScanned != 1 || len(r.Items) != 2 {
		t.Fatal(r, err)
	}
	foundDetail := false
	for _, w := range r.Items {
		if w.Path == linked && strings.Contains(w.Reason, "忽略") && strings.Contains(w.Detail, "node_modules") {
			foundDetail = true
		}
	}
	if !foundDetail {
		t.Fatal("expected ignored top-level detail", r.Items)
	}
	// Clean node_modules and verify workspace-mode RemoveWorktree works!
	if err := os.RemoveAll(filepath.Join(linked, "node_modules")); err != nil {
		t.Fatal(err)
	}
	r, err = d.Worktrees(t.Context())
	if err != nil || r.ReadOnly || len(r.Items) != 2 || r.Items[0].ID == "" || r.Items[0].RepoRoot != root {
		t.Fatal(r, err)
	}
	d.worktrees.confirm = func(context.Context, Worktree) (bool, error) { return true, nil }
	ok, err := d.RemoveWorktree(t.Context(), r.Items[0].ID)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := os.Stat(linked); !os.IsNotExist(err) {
		t.Fatal("linked worktree not removed in workspace mode", err)
	}
}
