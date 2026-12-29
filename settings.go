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

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

const settingsName = "settings.json"

var settingsMu sync.Mutex

// Provider credentials never enter the settings store.
type AdvisorConfig struct {
	Provider string `json:"provider,omitempty"`
	BaseURL  string `json:"baseURL,omitempty"`
	Model    string `json:"model,omitempty"`
}

type Settings struct {
	AutoRecordSpace  bool          `json:"autoRecordSpace"`
	Advisor          AdvisorConfig `json:"advisor,omitzero"`
	Language         string        `json:"language"`
	Theme            string        `json:"theme"`
	Unit             string        `json:"unit"`
	StartView        string        `json:"startView"`
	AutoCheckUpdates bool          `json:"autoCheckUpdates"`
	ShowMenuBar      bool          `json:"showMenuBar"`
	CloseToTray      bool          `json:"closeToTray"`
	DeveloperDays    int           `json:"developerDays"`
	ProjectDays      int           `json:"projectDays"`
	LargeMinMiB      int           `json:"largeMinMiB"`
}

type LocalDataStatus struct {
	ConfigDir      string `json:"configDir"`
	ConfigBytes    int64  `json:"configBytes"`
	RecoveryDir    string `json:"recoveryDir"`
	RecoveryBytes  int64  `json:"recoveryBytes"`
	HistoryCount   int    `json:"historyCount"`
	GrowthCount    int    `json:"growthCount"`
	ExclusionCount int    `json:"exclusionCount"`
	FullDiskAccess string `json:"fullDiskAccess"`
	Version        string `json:"version"`
}

func defaultSettings() Settings {
	return Settings{
		AutoRecordSpace:  true,
		Language:         "zh",
		Theme:            "system",
		Unit:             "binary",
		StartView:        "checkup",
		AutoCheckUpdates: true,
		ShowMenuBar:      true,
		CloseToTray:      false,
		DeveloperDays:    7,
		ProjectDays:      30,
		LargeMinMiB:      100,
	}
}

func validateSettings(s Settings) (Settings, error) {
	if s.Language == "" {
		s.Language = "zh"
	}
	if !slices.Contains([]string{"zh", "en"}, s.Language) {
		return Settings{}, errors.New("无效的界面语言")
	}
	if !slices.Contains([]string{"system", "light", "dark"}, s.Theme) {
		return Settings{}, errors.New("无效的主题模式")
	}
	if !slices.Contains([]string{"binary", "decimal"}, s.Unit) {
		return Settings{}, errors.New("无效的空间单位")
	}
	if !slices.Contains([]string{"checkup", "analysis", "cleanup", "safe"}, s.StartView) {
		return Settings{}, errors.New("无效的启动默认页")
	}
	if !slices.Contains([]int{7, 30, 90}, s.DeveloperDays) {
		return Settings{}, errors.New("无效的安全清理默认天数")
	}
	if !slices.Contains([]int{30, 90, 180}, s.ProjectDays) {
		return Settings{}, errors.New("无效的项目清理默认天数")
	}
	if !slices.Contains([]int{10, 100, 500, 1024}, s.LargeMinMiB) {
		return Settings{}, errors.New("无效的大文件默认下限")
	}
	return s, nil
}

func readSettingsFile(home string) (Settings, error) {
	root, err := localDir(home, false)
	if err != nil || root == nil {
		return defaultSettings(), err
	}
	defer root.Close()
	st, err := root.Lstat(settingsName)
	if os.IsNotExist(err) {
		return defaultSettings(), nil
	}
	invalid := errors.New("本地设置文件异常，已保留原文件，请检查 ~/.diskkite/" + settingsName)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 16<<10 || scan.CheckPath(filepath.Join(root.Name(), settingsName)) != nil {
		return Settings{}, invalid
	}
	raw, err := root.ReadFile(settingsName)
	if err != nil {
		return Settings{}, err
	}
	s := defaultSettings()
	if json.Unmarshal(raw, &s) != nil {
		return Settings{}, invalid
	}
	return validateSettings(s)
}

func writeSettingsFile(home string, s Settings) (Settings, error) {
	s, err := validateSettings(s)
	if err != nil {
		return Settings{}, err
	}
	root, err := localDir(home, true)
	if err != nil {
		return Settings{}, err
	}
	defer root.Close()
	if st, err := root.Lstat(settingsName); err == nil {
		if !st.Mode().IsRegular() || scan.CheckPath(filepath.Join(root.Name(), settingsName)) != nil {
			return Settings{}, errors.New("本地设置文件异常，未覆盖")
		}
	} else if !os.IsNotExist(err) {
		return Settings{}, err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return Settings{}, err
	}
	name := ".tmp-" + rand.Text()
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return Settings{}, err
	}
	defer root.Remove(name)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return Settings{}, err
	}
	if err := root.Rename(name, settingsName); err != nil {
		return Settings{}, err
	}
	return s, nil
}

func (d *Disk) Settings() (Settings, error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	return readSettingsFile(d.home)
}

func (d *Disk) SaveSettings(s Settings) (Settings, error) {
	settingsMu.Lock()
	saved, err := writeSettingsFile(d.home, s)
	settingsMu.Unlock()
	if err == nil {
		applyTraySettings(d, saved)
	}
	return saved, err
}

func (d *Disk) ResetSettings() (Settings, error) {
	settingsMu.Lock()
	saved, err := writeSettingsFile(d.home, defaultSettings())
	settingsMu.Unlock()
	if err == nil {
		applyTraySettings(d, saved)
	}
	return saved, err
}

func (d *Disk) LocalData(ctx context.Context) (LocalDataStatus, error) {
	cfgDir := filepath.Join(d.home, ".diskkite")
	recDir := d.recoveryRoot()
	status := LocalDataStatus{
		ConfigDir:      cfgDir,
		RecoveryDir:    recDir,
		FullDiskAccess: checkFullDiskAccess(d.home),
		Version:        appVersion,
	}
	if _, err := os.Lstat(cfgDir); err == nil {
		if res, err := scan.Tree(ctx, cfgDir, nil); err == nil {
			status.ConfigBytes = res.Bytes
		}
	}
	if _, err := os.Lstat(recDir); err == nil {
		if res, err := scan.Tree(ctx, recDir, nil); err == nil {
			status.RecoveryBytes = res.Bytes
		}
	}
	if pts, err := d.SpaceHistory(); err == nil {
		status.HistoryCount = len(pts)
	}
	if rules, err := d.Exclusions(); err == nil {
		status.ExclusionCount = len(rules)
	}
	for _, kind := range []string{"folders", "apps", "projects"} {
		if base, err := d.GrowthBase(kind); err == nil && base.At > 0 {
			status.GrowthCount++
		}
	}
	return status, ctx.Err()
}

func (d *Disk) RevealLocalData() error {
	dir := filepath.Join(d.home, ".diskkite")
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return errors.New("暂未生成 ~/.diskkite 本地数据目录")
	}
	if scan.CheckPath(dir) != nil {
		return errors.New("本地数据目录无法安全访问")
	}
	mygo.Shell.ShowItemInFolder(dir)
	return nil
}

func (d *Disk) ClearSpaceHistory(ctx context.Context) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: "清除全部磁盘容量历史记录？",
		Detail:  "仅删除本机保存的 ~/.diskkite/space.json，不影响实际文件、趋势基准和回收区。",
		Buttons: []string{"取消", "清除历史"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	if err != nil || answer.Button != 1 {
		return false, err
	}
	return true, removeSpaceHistory(d.home)
}

func removeSpaceHistory(home string) error {
	root, err := localDir(home, false)
	if err != nil || root == nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(historyName); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

var allowedDocURLs = map[string]string{
	"repo":     "https://github.com/zkevindev/DiskKite",
	"guide":    "https://github.com/zkevindev/DiskKite/blob/main/docs/guide.md",
	"cli":      "https://github.com/zkevindev/DiskKite/blob/main/docs/cli.md",
	"issues":   "https://github.com/zkevindev/DiskKite/issues",
	"releases": "https://github.com/zkevindev/DiskKite/releases",
}

func (d *Disk) OpenDocs(kind string) error {
	target, ok := allowedDocURLs[kind]
	if !ok {
		return errors.New("不支持的链接类型")
	}
	return mygo.Shell.OpenExternal(target)
}
