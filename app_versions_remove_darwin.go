package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

func (d *Disk) versionPlan(ctx context.Context, v, k AppVersion) (versionTicket, error) {
	paired := strings.EqualFold(v.BundleID, k.BundleID) || (v.Level == review && channelParent(v) == strings.ToLower(k.BundleID) && appFamily(v.Name) == appFamily(k.Name))
	if v.Level == keep || k.Source != "installed" || v.Keeper != k.Path || !paired || v.Path == k.Path || v.Running || v.Team != k.Team || k.Fingerprint == "" || v.Fingerprint == "" {
		return versionTicket{}, errSelection
	}
	if exe, err := os.Executable(); err != nil || contains(v.Path, exe) {
		return versionTicket{}, errSelection
	}
	if v.Team == "" && !(v.AdHoc && k.AdHoc && v.Level == review && filepath.Dir(v.Path) == filepath.Join(d.home, "Applications") && (v.Source == "backup" || v.Channel != "")) {
		return versionTicket{}, errSelection
	}
	switch v.Source {
	case "download", "desktop", "backup", "installed":
	default:
		return versionTicket{}, errSelection
	}
	// Standalone copies only. Do not select a folder containing a profile,
	// an app managed by an updater, or a bundle with portable user data.
	entries, err := os.ReadDir(v.Path)
	if err != nil {
		return versionTicket{}, err
	}
	for _, e := range entries {
		if e.Name() != "Contents" && e.Name() != ".DS_Store" {
			return versionTicket{}, errSelection
		}
	}
	intact := func(a AppVersion) bool {
		if !a.AdHoc {
			return d.verifySigner(ctx, a.Path, a.BundleID)
		}
		return bundleIdentifier.MatchString(a.BundleID) && exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", "-R=identifier \""+a.BundleID+"\"", a.Path).Run() == nil
	}
	if hasGitDir(filepath.Dir(v.Path)) || !intact(v) || !intact(k) {
		return versionTicket{}, errSelection
	}
	stamp, n, err := d.uninstallStamp(ctx, Item{Path: v.Path, Kind: "version"})
	if err != nil {
		return versionTicket{}, err
	}
	retained, _, err := d.uninstallStamp(ctx, Item{Path: k.Path, Kind: "version"})
	if err != nil {
		return versionTicket{}, err
	}
	v.Bytes = n
	v.Eligible = true
	return versionTicket{item: v, stamp: stamp, retained: retained}, nil
}

func confirmVersionRemoval(ctx context.Context, items []AppVersion) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errSelection
	}
	var lines []string
	for _, v := range items {
		lines = append(lines, fmt.Sprintf(nt("移走 %s  %s\n保留 %s  %s"), v.Path, v.Version, v.Keeper, v.KeeperVersion))
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: fmt.Sprintf(nt("将 %d 个应用副本移到废纸篓？"), len(items)),
		Detail:  strings.Join(lines, "\n\n") + "\n\n" + nt("只移走所选程序包。应用设置、共享数据和保留版本不受影响。"),
		Buttons: []string{nt("取消"), nt("移到废纸篓")}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return err == nil && answer.Button == 1, err
}

func (d *Disk) removeVersions(ctx context.Context, ids []string) (UninstallResult, error) {
	var result UninstallResult
	s := &d.versions
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(ids) == 0 || len(ids) > 10 {
		return result, errSelection
	}
	selected := map[string]bool{}
	var items []AppVersion
	for _, id := range ids {
		p, ok := s.tickets[id]
		if !ok || selected[p.item.Path] || !p.item.Eligible {
			return result, errSelection
		}
		selected[p.item.Path] = true
		items = append(items, p.item)
	}
	for _, v := range items {
		if selected[v.Keeper] {
			return result, errSelection
		}
	}
	confirm := s.confirm
	if confirm == nil {
		confirm = confirmVersionRemoval
	}
	ok, err := confirm(ctx, items)
	if err != nil || !ok {
		return UninstallResult{Cancelled: err == nil && !ok}, err
	}
	plans := s.tickets
	s.tickets = nil
	if !d.moving.CompareAndSwap(false, true) {
		return result, errors.New("另一项操作正在进行中")
	}
	defer d.moving.Store(false)
	// Rediscover both sides, including current signatures and grade. The native
	// caller supplies opaque IDs only, never arbitrary paths.
	_, fresh, err := d.scanVersions(ctx, s.applications())
	if err != nil {
		return result, err
	}
	for _, id := range ids {
		plan := plans[id]
		v := plan.item
		f, found := fresh[v.Path]
		if !found || f.stamp != plan.stamp || f.retained != plan.retained || f.item.Keeper != v.Keeper || f.item.Level != v.Level || f.item.Fingerprint != v.Fingerprint || f.item.Team != v.Team || f.item.LastUsedAt != v.LastUsedAt {
			return result, errSelection
		}
	}
	for _, id := range ids {
		plan := plans[id]
		v := plan.item
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		paths, e := openPaths(ctx)
		if e != nil {
			return result, e
		}
		rules, e := d.ProtectedPaths()
		if e != nil {
			return result, e
		}
		blocked := inUse(paths, v.Path)
		for _, rule := range rules {
			blocked = blocked || contains(v.Path, rule) || contains(rule, v.Path)
		}
		unchanged := func(path, want string) bool {
			if !filepath.IsAbs(path) {
				return false
			}
			stamp, _, err := d.uninstallStamp(ctx, Item{Path: path, Kind: "version"})
			return err == nil && stamp == want
		}
		if blocked || !unchanged(v.Keeper, plan.retained) || !unchanged(v.Path, plan.stamp) || ctx.Err() != nil || d.trash(v.Path) != nil {
			result.Skipped = append(result.Skipped, v.Path)
			continue
		}
		result.Moved = append(result.Moved, v.Path)
		result.Bytes += v.Bytes
	}
	if len(result.Moved) > 0 {
		_ = recordCleanup(d.home, d.device)
	}
	return result, nil
}
