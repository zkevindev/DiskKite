package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/zkevindev/DiskKite/internal/scan"
)

const (
	guardStatusName = "guard-status.json"
	guardLabel      = "io.github.zkevindev.diskkite.guard"
)

var guardMu sync.Mutex

type GuardConfig struct {
	Enabled      bool   `json:"enabled"`
	Interval     string `json:"interval"` // "daily" or "weekly"
	LowFreeGiB   int    `json:"lowFreeGiB"`
	SpikeWarnGiB int    `json:"spikeWarnGiB"`
}

type GuardStatus struct {
	Supported     bool        `json:"supported"`
	Config        GuardConfig `json:"config"`
	PlistPath     string      `json:"plistPath,omitempty"`
	LastRunAt     int64       `json:"lastRunAt,omitempty"`
	LastAlert     string      `json:"lastAlert,omitempty"`
	LastFreeBytes int64       `json:"lastFreeBytes,omitempty"`
	LastDelta     int64       `json:"lastDelta,omitempty"`
}

func defaultGuardConfig() GuardConfig {
	return GuardConfig{
		Enabled:      false,
		Interval:     "daily",
		LowFreeGiB:   20,
		SpikeWarnGiB: 10,
	}
}

func validateGuardConfig(cfg GuardConfig) (GuardConfig, error) {
	if cfg.Interval == "" {
		cfg.Interval = "daily"
	}
	if cfg.Interval != "daily" && cfg.Interval != "weekly" {
		return GuardConfig{}, errors.New("定时周期仅支持 daily 或 weekly")
	}
	if cfg.LowFreeGiB < 5 || cfg.LowFreeGiB > 500 {
		return GuardConfig{}, errors.New("低空间预警阈值需在 5 至 500 GiB 之间")
	}
	if cfg.SpikeWarnGiB < 1 || cfg.SpikeWarnGiB > 200 {
		return GuardConfig{}, errors.New("增长暴涨阈值需在 1 至 200 GiB 之间")
	}
	return cfg, nil
}

func readGuardState(home string) GuardStatus {
	guardMu.Lock()
	defer guardMu.Unlock()
	st := GuardStatus{
		Supported: runtime.GOOS == "darwin",
		Config:    defaultGuardConfig(),
		PlistPath: guardPlistPath(home),
	}
	root, err := localDir(home, false)
	if err == nil && root != nil {
		defer root.Close()
		if raw, err := root.ReadFile(guardStatusName); err == nil {
			_ = json.Unmarshal(raw, &st)
		}
	}
	st.Supported = runtime.GOOS == "darwin"
	st.PlistPath = guardPlistPath(home)
	if st.PlistPath != "" {
		if _, err := os.Lstat(st.PlistPath); err == nil {
			st.Config.Enabled = true
		} else {
			st.Config.Enabled = false
		}
	}
	if cfg, err := validateGuardConfig(st.Config); err == nil {
		st.Config = cfg
	} else {
		st.Config = defaultGuardConfig()
	}
	return st
}

func writeGuardState(home string, st GuardStatus) error {
	guardMu.Lock()
	defer guardMu.Unlock()
	root, err := localDir(home, true)
	if err != nil {
		return err
	}
	defer root.Close()
	if info, err := root.Lstat(guardStatusName); err == nil {
		if !info.Mode().IsRegular() || scan.CheckPath(filepath.Join(root.Name(), guardStatusName)) != nil {
			return errors.New("守护状态文件异常")
		}
	}
	data, err := json.MarshalIndent(st, "", "  ")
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
	return root.Rename(tmp, guardStatusName)
}

func (d *Disk) GuardStatus() GuardStatus {
	return readGuardState(d.home)
}

func (d *Disk) ConfigureGuard(cfg GuardConfig) (GuardStatus, error) {
	cfg, err := validateGuardConfig(cfg)
	if err != nil {
		return GuardStatus{}, err
	}
	if runtime.GOOS != "darwin" {
		return GuardStatus{}, errors.New("后台定时快照与低空间预警仅在 macOS 上支持")
	}
	if err := syncLaunchAgent(d.home, cfg); err != nil {
		return GuardStatus{}, err
	}
	st := readGuardState(d.home)
	st.Config = cfg
	if err := writeGuardState(d.home, st); err != nil {
		return GuardStatus{}, err
	}
	return st, nil
}

// RunGuardCheck records a lightweight space snapshot, evaluates free-space and
// growth-spike thresholds, and optionally emits a native notification.
func (d *Disk) RunGuardCheck(ctx context.Context, lowGiB, spikeGiB int, notify bool) (GuardStatus, error) {
	st := readGuardState(d.home)
	if lowGiB <= 0 {
		lowGiB = st.Config.LowFreeGiB
	}
	if spikeGiB <= 0 {
		spikeGiB = st.Config.SpikeWarnGiB
	}
	prevPoints, _ := d.SpaceHistory()
	var prevAvail int64
	if len(prevPoints) > 0 {
		prevAvail = prevPoints[len(prevPoints)-1].Available
	}
	vol, err := d.Volume()
	if err != nil {
		return st, err
	}
	snap, _ := d.TakeTimelineSnapshot(ctx, "定时守护快照")
	_, _ = d.recordGuardSpace(vol, snap.Folders)
	var delta int64
	if prevAvail > 0 {
		delta = prevAvail - int64(vol.Available) // positive means disk space consumed
	}
	var alerts []string
	freeGiB := float64(vol.Available) / float64(1<<30)
	if freeGiB < float64(lowGiB) {
		alerts = append(alerts, fmt.Sprintf("可用空间仅剩 %.1f GiB（低于 %d GiB 阈值）", freeGiB, lowGiB))
	}
	if delta > int64(spikeGiB)*(1<<30) {
		alerts = append(alerts, fmt.Sprintf("较上次记录额外消耗 %.1f GiB（超过 %d GiB 阈值）", float64(delta)/float64(1<<30), spikeGiB))
	}
	alertMsg := ""
	if len(alerts) > 0 {
		alertMsg = alerts[0]
		if len(alerts) > 1 {
			alertMsg = alerts[0] + "；" + alerts[1]
		}
		if notify {
			sendGuardNotification(ctx, "DiskKite 空间提醒", alertMsg)
		}
	}
	st.LastRunAt = time.Now().UnixMilli()
	st.LastAlert = alertMsg
	st.LastFreeBytes = vol.Available
	st.LastDelta = delta
	_ = writeGuardState(d.home, st)
	return st, nil
}
