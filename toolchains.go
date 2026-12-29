package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

type toolchainState struct {
	mu      sync.Mutex
	visible map[string]bool
	tickets map[string]toolchainTicket
	confirm func(context.Context, []ToolchainItem) (bool, error)
	trash   func(string) error
}

type toolchainTicket struct {
	item  ToolchainItem
	stamp scan.Stamp
}

type ToolchainItem struct {
	Level      string `json:"level"`
	ID         string `json:"id,omitempty"`
	Manager    string `json:"manager"`
	Runtime    string `json:"runtime"`
	Version    string `json:"version"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	ModifiedAt int64  `json:"modifiedAt"`
	Active     bool   `json:"active"`
	Eligible   bool   `json:"eligible"`
	Reason     string `json:"reason"`
	Command    string `json:"command,omitempty"`
}

type ToolchainReport struct {
	ReadOnly      bool            `json:"readOnly"`
	Items         []ToolchainItem `json:"items"`
	Bytes         int64           `json:"bytes"`
	EligibleBytes int64           `json:"eligibleBytes"`
	Warnings      int             `json:"warnings"`
}

func activePathDirs() []string {
	var out []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p == "" {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			out = append(out, filepath.Clean(resolved))
		}
		out = append(out, filepath.Clean(p))
	}
	return out
}

func pathInActivePATH(dir string, pathDirs []string) bool {
	cleanDir := filepath.Clean(dir)
	resolvedDir := cleanDir
	if r, err := filepath.EvalSymlinks(cleanDir); err == nil {
		resolvedDir = filepath.Clean(r)
	}
	for _, p := range pathDirs {
		if contains(cleanDir, p) || contains(resolvedDir, p) {
			return true
		}
	}
	return false
}

func readTrimmedLine(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	return ""
}

func readRustupDefault(home string) string {
	raw, err := smallFile(filepath.Join(home, ".rustup", "settings.toml"), 1<<20)
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "default_toolchain") {
			_, rhs, ok := strings.Cut(line, "=")
			if ok {
				return strings.Trim(strings.TrimSpace(rhs), `"'`)
			}
		}
	}
	return ""
}

func inspectToolchainDir(ctx context.Context, manager, rt, version, dir string, active, allowTrash bool, reason, command string, protected func(string) bool) (toolchainTicket, bool, int) {
	if scan.CheckPath(dir) != nil {
		return toolchainTicket{}, false, 1
	}
	stamp, err := scan.Identify(dir, true)
	if err != nil {
		return toolchainTicket{}, false, 1
	}
	res, err := scan.Tree(ctx, dir, nil)
	if err != nil {
		return toolchainTicket{}, false, 1
	}
	if res.Bytes <= 0 {
		return toolchainTicket{}, false, res.Warnings
	}
	eligible := allowTrash && !active
	if active {
		eligible = false
		reason = "当前激活版本（受保护）"
	} else if protected != nil && protected(dir) {
		eligible = false
		reason = "已加入永久保护"
	} else if res.Warnings > 0 {
		eligible = false
		reason = "无法完整统计"
	} else if hasGitDir(dir) {
		eligible = false
		reason = "含 Git 目录"
	}
	return toolchainTicket{
		item: ToolchainItem{
			Manager:    manager,
			Runtime:    rt,
			Version:    version,
			Path:       dir,
			Bytes:      res.Bytes,
			ModifiedAt: max(res.LatestModifiedAt, res.ModifiedAt),
			Active:     active,
			Eligible:   eligible,
			Reason:     reason,
			Command:    command,
		},
		stamp: stamp,
	}, true, res.Warnings
}

func scanVersionDirList(ctx context.Context, root, manager, rt string, isActive func(name, full string) bool, allowTrash bool, cmdFn func(name string) string, protected func(string) bool, pathDirs []string) ([]toolchainTicket, int) {
	entries, err := os.ReadDir(root)
	if err != nil || scan.CheckPath(root) != nil {
		return nil, 0
	}
	var out []toolchainTicket
	warnings := 0
	// If multiple versions exist and none detected active via alias/PATH, protect newest lexicographically as fallback.
	var names []string
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		names = append(names, e.Name())
	}
	if len(names) == 0 {
		return nil, 0
	}
	sort.Strings(names)
	anyActive := false
	activeMap := map[string]bool{}
	for _, name := range names {
		full := filepath.Join(root, name)
		if pathInActivePATH(full, pathDirs) || (isActive != nil && isActive(name, full)) {
			activeMap[name] = true
			anyActive = true
		}
	}
	if !anyActive && len(names) == 1 {
		activeMap[names[0]] = true
	}
	for _, name := range names {
		if ctx.Err() != nil {
			return out, warnings
		}
		full := filepath.Join(root, name)
		active := activeMap[name]
		reason := "历史版本 · 核对后可移入回收站"
		if !allowTrash {
			reason = "历史版本（建议使用管理器命令清理）"
		}
		cmd := ""
		if cmdFn != nil {
			cmd = cmdFn(name)
		}
		t, ok, w := inspectToolchainDir(ctx, manager, rt, name, full, active, allowTrash, reason, cmd, protected)
		warnings += w
		if ok {
			out = append(out, t)
		}
	}
	return out, warnings
}

func scanHomebrewOldKegs(ctx context.Context, protected func(string) bool) ([]toolchainTicket, int) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil, 0
	}
	var out []toolchainTicket
	warnings := 0
	for _, prefix := range []string{"/opt/homebrew", "/usr/local"} {
		cellar := filepath.Join(prefix, "Cellar")
		optDir := filepath.Join(prefix, "opt")
		formulas, err := os.ReadDir(cellar)
		if err != nil {
			continue
		}
		for _, f := range formulas {
			if ctx.Err() != nil {
				return out, warnings
			}
			if !f.IsDir() || f.Type()&os.ModeSymlink != 0 || strings.HasPrefix(f.Name(), ".") {
				continue
			}
			formulaDir := filepath.Join(cellar, f.Name())
			versions, err := os.ReadDir(formulaDir)
			if err != nil || len(versions) < 2 {
				continue
			}
			var verNames []string
			for _, v := range versions {
				if v.IsDir() && v.Type()&os.ModeSymlink == 0 && !strings.HasPrefix(v.Name(), ".") {
					verNames = append(verNames, v.Name())
				}
			}
			if len(verNames) < 2 {
				continue
			}
			sort.Strings(verNames)
			linkedTarget, _ := filepath.EvalSymlinks(filepath.Join(optDir, f.Name()))
			latest := verNames[len(verNames)-1]
			for _, v := range verNames {
				full := filepath.Join(formulaDir, v)
				resolved, _ := filepath.EvalSymlinks(full)
				if v == latest || (linkedTarget != "" && (resolved == linkedTarget || full == linkedTarget)) {
					continue
				}
				t, ok, w := inspectToolchainDir(ctx, "Homebrew", f.Name(), v, full, false, false, "旧版本 Cellar（只读 · 运行 brew cleanup）", "brew cleanup "+f.Name(), protected)
				warnings += w
				if ok {
					out = append(out, t)
				}
			}
		}
	}
	return out, warnings
}

func scanToolchains(ctx context.Context, home string, protected func(string) bool) (ToolchainReport, []toolchainTicket, error) {
	if err := ctx.Err(); err != nil {
		return ToolchainReport{}, nil, err
	}
	pathDirs := activePathDirs()
	var tickets []toolchainTicket
	warnings := 0
	appendPart := func(list []toolchainTicket, w int) {
		tickets = append(tickets, list...)
		warnings += w
	}

	// nvm
	nvmDefault := readTrimmedLine(filepath.Join(home, ".nvm", "alias", "default"))
	appendPart(scanVersionDirList(ctx, filepath.Join(home, ".nvm", "versions", "node"), "nvm", "Node.js",
		func(name, _ string) bool {
			return nvmDefault != "" && (name == nvmDefault || strings.TrimPrefix(name, "v") == strings.TrimPrefix(nvmDefault, "v") || strings.HasPrefix(name, "v"+nvmDefault+"."))
		},
		true, func(v string) string { return "nvm uninstall " + v }, protected, pathDirs))

	// fnm (macOS + Linux)
	for _, fnmRoot := range []string{
		filepath.Join(home, "Library", "Application Support", "fnm", "node-versions"),
		filepath.Join(home, ".local", "share", "fnm", "node-versions"),
		filepath.Join(home, ".fnm", "node-versions"),
	} {
		fnmDefaultTarget, _ := filepath.EvalSymlinks(filepath.Join(filepath.Dir(fnmRoot), "aliases", "default"))
		appendPart(scanVersionDirList(ctx, fnmRoot, "fnm", "Node.js",
			func(_, full string) bool {
				return fnmDefaultTarget != "" && contains(full, fnmDefaultTarget)
			},
			true, func(v string) string { return "fnm uninstall " + v }, protected, pathDirs))
	}

	// volta
	appendPart(scanVersionDirList(ctx, filepath.Join(home, ".volta", "tools", "image", "node"), "Volta", "Node.js",
		nil, true, nil, protected, pathDirs))

	// pyenv
	pyenvGlobal := readTrimmedLine(filepath.Join(home, ".pyenv", "version"))
	appendPart(scanVersionDirList(ctx, filepath.Join(home, ".pyenv", "versions"), "pyenv", "Python",
		func(name, _ string) bool { return pyenvGlobal != "" && name == pyenvGlobal },
		true, func(v string) string { return "pyenv uninstall " + v }, protected, pathDirs))

	// uv managed pythons
	appendPart(scanVersionDirList(ctx, filepath.Join(home, ".local", "share", "uv", "python"), "uv", "Python",
		nil, true, func(v string) string { return "uv python uninstall " + v }, protected, pathDirs))

	// conda environments
	for _, condaEnvs := range []string{
		filepath.Join(home, "miniconda3", "envs"),
		filepath.Join(home, "anaconda3", "envs"),
		filepath.Join(home, "miniforge3", "envs"),
		filepath.Join(home, "opt", "miniconda3", "envs"),
		filepath.Join(home, ".conda", "envs"),
	} {
		appendPart(scanVersionDirList(ctx, condaEnvs, "Conda", "Env",
			func(name, _ string) bool { return name == "base" },
			true, func(v string) string { return "conda env remove -n " + v }, protected, pathDirs))
	}

	// rustup toolchains
	rustDefault := readRustupDefault(home)
	appendPart(scanVersionDirList(ctx, filepath.Join(home, ".rustup", "toolchains"), "rustup", "Rust",
		func(name, _ string) bool {
			return rustDefault != "" && (name == rustDefault || strings.HasPrefix(name, rustDefault+"-"))
		},
		true, func(v string) string { return "rustup toolchain uninstall " + v }, protected, pathDirs))

	// rbenv
	rbenvGlobal := readTrimmedLine(filepath.Join(home, ".rbenv", "version"))
	appendPart(scanVersionDirList(ctx, filepath.Join(home, ".rbenv", "versions"), "rbenv", "Ruby",
		func(name, _ string) bool { return rbenvGlobal != "" && name == rbenvGlobal },
		true, func(v string) string { return "rbenv uninstall " + v }, protected, pathDirs))

	// Go SDKs (~/sdk/go*)
	if entries, err := os.ReadDir(filepath.Join(home, "sdk")); err == nil && scan.CheckPath(filepath.Join(home, "sdk")) == nil {
		var goNames []string
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), "go") && e.Type()&os.ModeSymlink == 0 {
				goNames = append(goNames, e.Name())
			}
		}
		sort.Strings(goNames)
		for i, name := range goNames {
			full := filepath.Join(home, "sdk", name)
			active := pathInActivePATH(full, pathDirs) || (i == len(goNames)-1 && len(goNames) == 1)
			t, ok, w := inspectToolchainDir(ctx, "Go SDK", "Go", name, full, active, true, "历史 Go SDK · 核对后可移入回收站", "", protected)
			warnings += w
			if ok {
				tickets = append(tickets, t)
			}
		}
	}

	// mise & asdf installs/<tool>/<version>
	for _, mgr := range []struct{ name, root string }{
		{"mise", filepath.Join(home, ".local", "share", "mise", "installs")},
		{"asdf", filepath.Join(home, ".asdf", "installs")},
	} {
		tools, err := os.ReadDir(mgr.root)
		if err != nil || scan.CheckPath(mgr.root) != nil {
			continue
		}
		for _, tool := range tools {
			if !tool.IsDir() || tool.Type()&os.ModeSymlink != 0 || strings.HasPrefix(tool.Name(), ".") {
				continue
			}
			appendPart(scanVersionDirList(ctx, filepath.Join(mgr.root, tool.Name()), mgr.name, tool.Name(),
				nil, true, func(v string) string { return fmt.Sprintf("%s uninstall %s %s", mgr.name, tool.Name(), v) }, protected, pathDirs))
		}
	}

	// Homebrew old cellar kegs (read-only advice with brew cleanup command)
	appendPart(scanHomebrewOldKegs(ctx, protected))

	state := newInspection(ctx)
	pins, pinWarnings := referencePins(ctx, home)
	warnings += pinWarnings
	for j := range tickets {
		if ctx.Err() != nil {
			return ToolchainReport{}, nil, ctx.Err()
		}
		i := &tickets[j].item
		protectPins(pins, i)
		grade := review
		i.Level = state.assess(i.Path, &i.Eligible, &i.Reason, grade)
	}
	if ctx.Err() != nil {
		return ToolchainReport{}, nil, ctx.Err()
	}
	sort.SliceStable(tickets, func(i, j int) bool {
		if tickets[i].item.Eligible != tickets[j].item.Eligible {
			return tickets[i].item.Eligible
		}
		return tickets[i].item.Bytes > tickets[j].item.Bytes
	})
	report := ToolchainReport{ReadOnly: true, Items: make([]ToolchainItem, 0, len(tickets)), Warnings: warnings}
	for _, t := range tickets {
		report.Items = append(report.Items, t.item)
		report.Bytes += t.item.Bytes
		if t.item.Eligible {
			report.EligibleBytes += t.item.Bytes
		}
	}
	return report, tickets, nil
}

func (d *Disk) Toolchains(ctx context.Context) (ToolchainReport, error) {
	s := &d.toolchains
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets = nil
	report, tickets, err := scanToolchains(d.inspectionContext(ctx), d.home, d.protectedChecker())
	if err != nil {
		return ToolchainReport{}, err
	}
	s.visible = map[string]bool{}
	s.tickets = map[string]toolchainTicket{}
	for i, t := range tickets {
		s.visible[t.item.Path] = true
		if t.item.Eligible {
			id := rand.Text()
			t.item.ID = id
			s.tickets[id] = t
			report.Items[i].ID = id
			report.ReadOnly = false
		}
	}
	return report, nil
}

func confirmToolchains(ctx context.Context, items []ToolchainItem) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	var lines []string
	var total int64
	for _, item := range items {
		lines = append(lines, fmt.Sprintf("[%s] %s %s (%s)", item.Manager, item.Runtime, item.Version, item.Path))
		total += item.Bytes
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf("将 %d 个历史工具链版本移到系统回收站？", len(items)),
		Detail:  previewDialogLines(lines, 12) + fmt.Sprintf("\n\n共 %.1f MiB。当前默认/激活版本已自动保护。移到系统回收站后清倒前可恢复。", float64(total)/(1<<20)),
		Buttons: []string{"取消", "移到系统回收站"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return answer.Button == 1, err
}

func (d *Disk) TrashToolchains(ctx context.Context, ids []string) (ProjectResult, error) {
	s := &d.toolchains
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ProjectResult
	if len(ids) == 0 || len(ids) > 100 {
		return out, errors.New("请勾选 1 至 100 个历史工具链版本")
	}
	seen := map[string]bool{}
	var chosen []toolchainTicket
	var display []ToolchainItem
	for _, id := range ids {
		ticket, ok := s.tickets[id]
		if !ok || seen[id] {
			return out, staleFiles
		}
		seen[id] = true
		chosen = append(chosen, ticket)
		display = append(display, ticket.item)
	}
	if !isPresetApproved(ctx) {
		confirm := s.confirm
		if confirm == nil {
			confirm = confirmToolchains
		}
		ok, err := confirm(ctx, display)
		if err != nil {
			return out, err
		}
		if !ok {
			return ProjectResult{Cancelled: true}, nil
		}
	}
	s.tickets = nil
	if !d.moving.CompareAndSwap(false, true) {
		return out, errors.New("另一项操作正在进行")
	}
	defer d.moving.Store(false)
	busy, err := busyFiles(ctx)
	if err != nil {
		return out, err
	}
	protected := d.protectedChecker()
	trash := s.trash
	if trash == nil {
		trash = mygo.Shell.TrashItem
	}
	out.Moved = []string{}
	out.Skipped = []string{}
	pins, _ := projectPins(ctx, d.home, d.projects.root.current())
	if version := readRustupDefault(d.home); version != "" {
		pins = append(pins, projectPin{"rust", version, "rustup 默认工具链"})
	}
	for _, ticket := range chosen {
		p := ticket.item.Path
		protectPins(pins, &ticket.item)
		if !ticket.item.Eligible || pathInActivePATH(p, activePathDirs()) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		if ctx.Err() != nil || !contains(d.home, p) || scan.CheckPath(p) != nil || hasGitDir(p) || (protected != nil && protected(p)) {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		stamp, err := scan.Identify(p, true)
		if err != nil || stamp != ticket.stamp {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		if busy != nil {
			inUse := runtime.GOOS == "darwin" && busy(p)
			res, treeErr := scan.Tree(ctx, p, func(rel string, _ int64, _ int64, _ fs.FileMode) {
				if !inUse && busy(filepath.Join(p, filepath.FromSlash(rel))) {
					inUse = true
				}
			})
			if treeErr != nil || res.Warnings != 0 || inUse {
				out.Skipped = append(out.Skipped, p)
				continue
			}
		}
		if trash(p) != nil {
			out.Skipped = append(out.Skipped, p)
			continue
		}
		out.Moved = append(out.Moved, p)
		out.Bytes += ticket.item.Bytes
	}
	if len(out.Moved) > 0 {
		d.recordLedger("toolchains", "trash", len(out.Moved), out.Bytes, fmt.Sprintf("移入系统回收站 %d 个历史工具链版本", len(out.Moved)))
	}
	return out, nil
}
