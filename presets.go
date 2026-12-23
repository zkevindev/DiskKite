package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/zkevindev/DiskKite/internal/scan"
)

const presetsName = "presets.json"

var presetsMu sync.Mutex

type CleanupPreset struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	NameEn      string   `json:"nameEn,omitempty"`
	Description string   `json:"description"`
	DescEn      string   `json:"descEn,omitempty"`
	BuiltIn     bool     `json:"builtIn"`
	Keys        []string `json:"keys"` // subset of checkup category keys
}

type PresetReport struct {
	ReadOnly        bool              `json:"readOnly"`
	Preset          CleanupPreset     `json:"preset"`
	ScannedAt       int64             `json:"scannedAt"`
	ActionableBytes int64             `json:"actionableBytes"`
	Categories      []CheckupCategory `json:"categories"`
}

var validPresetKeys = []string{"safe", "idecaches", "toolchains", "installers", "archives", "aimodels", "docker", "xcode", "appcaches", "residuals"}

func builtInPresets() []CleanupPreset {
	return []CleanupPreset{
		{
			ID:          "dev-weekly",
			Name:        "开发者周常回血",
			NameEn:      "Developer Weekly Tidy",
			Description: "组合扫描开发工具缓存、IDE 与 AI 代理、历史工具链、遗留安装包与已解压压缩包",
			DescEn:      "Dev caches, IDE & AI agents, old toolchains, installers, and unpacked archives",
			BuiltIn:     true,
			Keys:        []string{"safe", "idecaches", "toolchains", "installers", "archives"},
		},
		{
			ID:          "heavy-reclaim",
			Name:        "大户专项排查",
			NameEn:      "Heavy Space Hogs",
			Description: "集中核对本地 AI 模型、Docker/OrbStack 容器镜像、Xcode 与浏览器/通讯缓存",
			DescEn:      "Local AI models, containers, Xcode storage, and browser/messenger caches",
			BuiltIn:     true,
			Keys:        []string{"aimodels", "docker", "xcode", "appcaches"},
		},
		{
			ID:          "everyday-tidy",
			Name:        "日常轻量整理",
			NameEn:      "Everyday Quick Tidy",
			Description: "清理浏览器与通讯缓存、下载目录遗留安装包、已解压压缩包与疑似卸载残留",
			DescEn:      "Browser & messenger caches, leftover installers, unpacked archives, and app leftovers",
			BuiltIn:     true,
			Keys:        []string{"appcaches", "installers", "archives", "residuals"},
		},
	}
}

func readCustomPresets(home string) ([]CleanupPreset, error) {
	presetsMu.Lock()
	defer presetsMu.Unlock()
	root, err := localDir(home, false)
	if err != nil || root == nil {
		return nil, err
	}
	defer root.Close()
	st, err := root.Lstat(presetsName)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > 32<<10 || scan.CheckPath(filepath.Join(root.Name(), presetsName)) != nil {
		return nil, errors.New("自定义方案文件异常")
	}
	raw, err := root.ReadFile(presetsName)
	if err != nil {
		return nil, err
	}
	var list []CleanupPreset
	if json.Unmarshal(raw, &list) != nil {
		return nil, errors.New("自定义方案文件格式无效")
	}
	return list, nil
}

func writeCustomPresets(home string, list []CleanupPreset) error {
	presetsMu.Lock()
	defer presetsMu.Unlock()
	root, err := localDir(home, true)
	if err != nil {
		return err
	}
	defer root.Close()
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := ".tmp-" + rand.Text()
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cErr := f.Close(); err == nil {
		err = cErr
	}
	if err != nil {
		return err
	}
	return root.Rename(tmp, presetsName)
}

func (d *Disk) Presets() ([]CleanupPreset, error) {
	all := builtInPresets()
	custom, err := readCustomPresets(d.home)
	if err != nil {
		return all, nil
	}
	for _, c := range custom {
		c.BuiltIn = false
		all = append(all, c)
	}
	return all, nil
}

func (d *Disk) SavePreset(name, desc string, keys []string) ([]CleanupPreset, error) {
	if len(name) == 0 || len(name) > 40 {
		return nil, errors.New("方案名称需为 1 至 40 个字符")
	}
	var cleanKeys []string
	for _, k := range keys {
		if slices.Contains(validPresetKeys, k) && !slices.Contains(cleanKeys, k) {
			cleanKeys = append(cleanKeys, k)
		}
	}
	if len(cleanKeys) == 0 {
		return nil, errors.New("请至少选择 1 个扫描模块")
	}
	custom, _ := readCustomPresets(d.home)
	if len(custom) >= 12 {
		return nil, errors.New("最多保存 12 个自定义方案")
	}
	custom = append(custom, CleanupPreset{
		ID:          "custom-" + rand.Text()[:8],
		Name:        name,
		Description: desc,
		BuiltIn:     false,
		Keys:        cleanKeys,
	})
	if err := writeCustomPresets(d.home, custom); err != nil {
		return nil, err
	}
	return d.Presets()
}

func (d *Disk) DeletePreset(id string) ([]CleanupPreset, error) {
	custom, err := readCustomPresets(d.home)
	if err != nil {
		return nil, err
	}
	filtered := make([]CleanupPreset, 0, len(custom))
	for _, c := range custom {
		if c.ID != id {
			filtered = append(filtered, c)
		}
	}
	if err := writeCustomPresets(d.home, filtered); err != nil {
		return nil, err
	}
	return d.Presets()
}

func (d *Disk) RunPreset(ctx context.Context, presetID string) (PresetReport, error) {
	all, err := d.Presets()
	if err != nil {
		return PresetReport{}, err
	}
	var chosen *CleanupPreset
	for i := range all {
		if all[i].ID == presetID {
			chosen = &all[i]
			break
		}
	}
	if chosen == nil {
		return PresetReport{}, errors.New("未找到指定的清理方案")
	}
	checkup, err := d.SpaceCheckup(ctx)
	if err != nil {
		return PresetReport{}, err
	}
	wanted := map[string]bool{}
	for _, k := range chosen.Keys {
		wanted[k] = true
	}
	out := PresetReport{
		ReadOnly:   true,
		Preset:     *chosen,
		ScannedAt:  time.Now().UnixMilli(),
		Categories: []CheckupCategory{},
	}
	for _, c := range checkup.Categories {
		if wanted[c.Key] {
			out.Categories = append(out.Categories, c)
			out.ActionableBytes += c.ActionableBytes
		}
	}
	return out, nil
}
