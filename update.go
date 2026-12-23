package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	appVersion     = "1.23.0"
	releaseAPIBase = "https://api.github.com/repos/zkevindev/DiskKite/releases/latest"
	releaseURLBase = "https://github.com/zkevindev/DiskKite/releases/"
)

type UpdateInfo struct {
	Current     string `json:"current"`
	Latest      string `json:"latest,omitempty"`
	HasUpdate   bool   `json:"hasUpdate"`
	URL         string `json:"url,omitempty"`
	Notes       string `json:"notes,omitempty"`
	AssetName   string `json:"assetName,omitempty"`
	AssetURL    string `json:"assetUrl,omitempty"`
	ChecksumURL string `json:"checksumUrl,omitempty"`
	CheckedAt   int64  `json:"checkedAt"`
}

type VerifiedUpdateResult struct {
	Version   string `json:"version"`
	AssetName string `json:"assetName"`
	SavedPath string `json:"savedPath"`
	SHA256    string `json:"sha256"`
	Bytes     int64  `json:"bytes"`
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

func expectedPlatformAsset(version, goos, goarch string) string {
	switch goos {
	case "darwin":
		return fmt.Sprintf("DiskKite-%s-macos-%s.zip", version, goarch)
	case "windows":
		return fmt.Sprintf("DiskKite-%s-windows-%s.zip", version, goarch)
	default:
		return fmt.Sprintf("DiskKite-%s-linux-%s.tar.gz", version, goarch)
	}
}

func fetchLatestRelease(ctx context.Context, endpoint string) (UpdateInfo, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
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
		Body       string `json:"body"`
		Prerelease bool   `json:"prerelease"`
		Draft      bool   `json:"draft"`
		Assets     []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return UpdateInfo{Current: appVersion}, err
	}
	ver := strings.TrimPrefix(strings.TrimSpace(payload.TagName), "v")
	info := UpdateInfo{
		Current:   appVersion,
		Latest:    ver,
		CheckedAt: time.Now().UnixMilli(),
	}
	if len(payload.Body) > 4000 {
		info.Notes = payload.Body[:4000] + "\n…"
	} else {
		info.Notes = payload.Body
	}
	wantedAsset := expectedPlatformAsset(ver, runtime.GOOS, runtime.GOARCH)
	for _, a := range payload.Assets {
		if !strings.HasPrefix(a.BrowserDownloadURL, releaseURLBase) {
			continue
		}
		if a.Name == wantedAsset {
			info.AssetName = a.Name
			info.AssetURL = a.BrowserDownloadURL
		} else if a.Name == "SHA256SUMS.txt" {
			info.ChecksumURL = a.BrowserDownloadURL
		}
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

func parseChecksumForAsset(sums, assetName string) (string, bool) {
	for line := range strings.SplitSeq(sums, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == assetName && len(fields[0]) == 64 {
			return strings.ToLower(fields[0]), true
		}
	}
	return "", false
}

func downloadAndVerifyAsset(ctx context.Context, info UpdateInfo, destDir string, client *http.Client) (VerifiedUpdateResult, error) {
	if info.AssetName == "" || info.AssetURL == "" || info.ChecksumURL == "" {
		return VerifiedUpdateResult{}, errors.New("当前版本缺少对应架构安装包或校验文件")
	}
	if client == nil {
		client = http.DefaultClient
	}
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	// 1. Download SHA256SUMS.txt
	sumReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, info.ChecksumURL, nil)
	if err != nil {
		return VerifiedUpdateResult{}, err
	}
	sumReq.Header.Set("User-Agent", "DiskKite/"+appVersion)
	sumResp, err := client.Do(sumReq)
	if err != nil {
		return VerifiedUpdateResult{}, err
	}
	defer sumResp.Body.Close()
	if sumResp.StatusCode != http.StatusOK {
		return VerifiedUpdateResult{}, errors.New("无法下载 SHA256SUMS.txt 校验清单")
	}
	sumBytes, err := io.ReadAll(io.LimitReader(sumResp.Body, 128<<10))
	if err != nil {
		return VerifiedUpdateResult{}, err
	}
	expectedSHA, ok := parseChecksumForAsset(string(sumBytes), info.AssetName)
	if !ok {
		return VerifiedUpdateResult{}, errors.New("校验清单中未找到对应安装包哈希")
	}

	// 2. Download archive to temp file while computing SHA-256
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return VerifiedUpdateResult{}, err
	}
	tmpPath := filepath.Join(destDir, ".diskkite-update-"+rand.Text()+".part")
	outFile, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return VerifiedUpdateResult{}, err
	}
	keepTmp := false
	defer func() {
		if !keepTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	assetReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, info.AssetURL, nil)
	if err != nil {
		_ = outFile.Close()
		return VerifiedUpdateResult{}, err
	}
	assetReq.Header.Set("User-Agent", "DiskKite/"+appVersion)
	assetResp, err := client.Do(assetReq)
	if err != nil {
		_ = outFile.Close()
		return VerifiedUpdateResult{}, err
	}
	defer assetResp.Body.Close()
	if assetResp.StatusCode != http.StatusOK {
		_ = outFile.Close()
		return VerifiedUpdateResult{}, errors.New("安装包下载失败")
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(outFile, hasher), io.LimitReader(assetResp.Body, 256<<20))
	closeErr := outFile.Close()
	if copyErr != nil {
		return VerifiedUpdateResult{}, copyErr
	}
	if closeErr != nil {
		return VerifiedUpdateResult{}, closeErr
	}
	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	if actualSHA != expectedSHA {
		return VerifiedUpdateResult{}, fmt.Errorf("SHA-256 校验失败（期望 %s，实际 %s），已自动删除临时文件", expectedSHA[:12], actualSHA[:12])
	}

	// 3. Move verified archive into final Downloads path without clobbering existing files
	finalPath := filepath.Join(destDir, info.AssetName)
	if _, err := os.Lstat(finalPath); err == nil {
		ext := filepath.Ext(info.AssetName)
		base := strings.TrimSuffix(info.AssetName, ext)
		finalPath = filepath.Join(destDir, base+"-"+rand.Text()[:6]+ext)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return VerifiedUpdateResult{}, err
	}
	keepTmp = true
	return VerifiedUpdateResult{
		Version:   info.Latest,
		AssetName: info.AssetName,
		SavedPath: finalPath,
		SHA256:    actualSHA,
		Bytes:     written,
	}, nil
}

func (d *Disk) CheckUpdate(ctx context.Context) (UpdateInfo, error) {
	return fetchLatestRelease(ctx, releaseAPIBase)
}

func (d *Disk) DownloadVerifiedUpdate(ctx context.Context) (VerifiedUpdateResult, error) {
	info, err := fetchLatestRelease(ctx, releaseAPIBase)
	if err != nil {
		return VerifiedUpdateResult{}, err
	}
	if !info.HasUpdate {
		return VerifiedUpdateResult{}, errors.New("当前已是最新版本")
	}
	if !strings.HasPrefix(info.AssetURL, releaseURLBase) || !strings.HasPrefix(info.ChecksumURL, releaseURLBase) {
		return VerifiedUpdateResult{}, errors.New("仅允许从 DiskKite 官方 GitHub Releases 下载")
	}
	res, err := downloadAndVerifyAsset(ctx, info, filepath.Join(d.home, "Downloads"), nil)
	if err != nil {
		return VerifiedUpdateResult{}, err
	}
	mygo.Shell.ShowItemInFolder(res.SavedPath)
	return res, nil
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
