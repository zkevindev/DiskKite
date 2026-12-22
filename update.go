package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	appVersion     = "1.20.0"
	releaseAPIBase = "https://api.github.com/repos/zkevindev/DiskKite/releases/latest"
	releaseURLBase = "https://github.com/zkevindev/DiskKite/releases/"
)

type UpdateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest,omitempty"`
	HasUpdate bool   `json:"hasUpdate"`
	URL       string `json:"url,omitempty"`
	CheckedAt int64  `json:"checkedAt"`
}

func (d *Disk) AppVersion() string { return appVersion }

func parseSemver(tag string) ([3]int, bool) {
	tag = strings.TrimPrefix(strings.TrimSpace(tag), "v")
	if core, _, found := strings.Cut(tag, "-"); found {
		tag = core
	}
	parts := strings.Split(tag, ".")
	if len(parts) != 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}

func newerVersion(current, latest string) bool {
	c, ok1 := parseSemver(current)
	l, ok2 := parseSemver(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func fetchLatestRelease(ctx context.Context, endpoint string) (UpdateInfo, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return UpdateInfo{Current: appVersion}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "DiskKite/"+appVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return UpdateInfo{Current: appVersion}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{Current: appVersion}, errors.New("无法获取最新版本信息")
	}
	var payload struct {
		TagName    string `json:"tag_name"`
		HTMLURL    string `json:"html_url"`
		Prerelease bool   `json:"prerelease"`
		Draft      bool   `json:"draft"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return UpdateInfo{Current: appVersion}, err
	}
	info := UpdateInfo{
		Current:   appVersion,
		Latest:    strings.TrimPrefix(strings.TrimSpace(payload.TagName), "v"),
		CheckedAt: time.Now().UnixMilli(),
	}
	if !payload.Draft && !payload.Prerelease && newerVersion(appVersion, payload.TagName) {
		info.HasUpdate = true
		if strings.HasPrefix(payload.HTMLURL, releaseURLBase) {
			info.URL = payload.HTMLURL
		} else {
			info.URL = releaseURLBase + "latest"
		}
	}
	return info, nil
}

func (d *Disk) CheckUpdate(ctx context.Context) (UpdateInfo, error) {
	return fetchLatestRelease(ctx, releaseAPIBase)
}

func (d *Disk) OpenReleasePage(rawURL string) error {
	if rawURL == "" {
		rawURL = releaseURLBase + "latest"
	}
	if !strings.HasPrefix(rawURL, releaseURLBase) {
		return errors.New("仅允许打开 DiskKite 官方发布页")
	}
	return mygo.Shell.OpenExternal(rawURL)
}
