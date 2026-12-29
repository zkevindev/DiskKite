package main

import (
	"context"
	"encoding/csv"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Keep executable names only. Process arguments may contain secrets.
type runningApps map[string]bool

type processProviderKey struct{}

func processSnapshot(ctx context.Context) runningApps {
	if snapshot, ok := ctx.Value(processProviderKey{}).(func() runningApps); ok {
		return snapshot()
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if runtime.GOOS == "linux" {
		return linuxProcessNames(ctx)
	}
	cmd := "/bin/ps"
	args := []string{"-ax", "-o", "comm="}
	if runtime.GOOS == "windows" {
		cmd = "tasklist.exe"
		args = []string{"/FO", "CSV", "/NH"}
	}
	raw, err := exec.CommandContext(ctx, cmd, args...).Output()
	if err != nil {
		return nil
	}
	names := strings.Split(string(raw), "\n")
	if runtime.GOOS == "windows" {
		rows, err := csv.NewReader(strings.NewReader(string(raw))).ReadAll()
		if err != nil {
			return nil
		}
		names = nil
		for _, row := range rows {
			if len(row) > 0 {
				names = append(names, row[0])
			}
		}
	}
	return processNames(names)
}

// Read executable names directly. Minimal Linux installations need not
// include procps, and the comm files do not contain command arguments.
func linuxProcessNames(ctx context.Context) runningApps {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil
		}
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "comm"))
		if err == nil {
			names = append(names, string(raw))
		} else if !os.IsNotExist(err) {
			return nil
		}
	}
	return processNames(names)
}

func processNames(names []string) runningApps {
	out := runningApps{}
	for _, p := range names {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(p), ".exe")
		if i := strings.Index(p, ".app/contents/"); i >= 0 && !strings.Contains(p, ".appex/") {
			out[filepath.Base(p[:i])] = true
		}
		// npm changes its process title. An idle npm exec server is not an installer.
		if strings.HasPrefix(name, "npm ") && !strings.HasPrefix(name, "npm exec ") {
			name = "npm"
		}
		out[name] = true
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var appAliases = map[string][]string{
	"code":           {"visual studio code", "code helper", "code - insiders"},
	"cursor agent":   {"cursor", "cursor-agent"},
	"claude desktop": {"claude"},
	"claude code":    {"claude"},
	"trae cn":        {"trae-cn"},
	"gradle wrapper": {"gradle", "gradlew", "android studio", "studio64"},
	"android":        {"gradle", "gradlew", "android studio", "studio64"},
	"gradle":         {"gradlew", "android studio", "studio64"},
	"chrome":         {"google chrome", "chromium", "google-chrome"},
	"edge":           {"microsoft edge", "msedge"},
	"wechat":         {"微信", "weixin"},
	"wecom":          {"weworkmac", "wxwork", "企业微信"},
	"brave":          {"brave browser", "brave-browser"},
	"lark":           {"larkshell", "飞书"},
	"dingtalk":       {"钉钉"},
	"brew":           {"homebrew"},
	"xcode":          {"xcodebuild"},
	"cocoapods":      {"pod"},
	"pip":            {"pip3"},
}

func (apps runningApps) active(owner string) bool {
	key := strings.ToLower(owner)
	if key == "go" || key == "temp" {
		return apps["compile"] || apps["link"] || apps["go build"]
	}
	if apps[key] {
		return true
	}
	for _, name := range appAliases[key] {
		if apps[name] {
			return true
		}
	}
	return false
}

type CacheAdvice struct {
	Status string `json:"status,omitempty"`
	Impact string `json:"impact,omitempty"`
}

const (
	readyStatus   = "ready"
	quitStatus    = "quit"
	unknownStatus = "unknown"
	reviewStatus  = "review"
	downloadCost  = "下次使用需联网重新下载"
	rebuildCost   = "首次使用会重新构建，启动可能变慢"
	webCost       = "下次打开会重新加载资源"
	logCost       = "清理后无法再用这些日志排查问题"
	updateCost    = "保留已安装应用，离线重装需另备安装包"
)

func (a CacheAdvice) label() string {
	switch a.Status {
	case readyStatus:
		return "可直接清理"
	case quitStatus:
		return "退出应用或结束任务后重新扫描"
	case unknownStatus:
		return "运行状态未核实"
	}
	return ""
}

func (s *inspection) assessCache(owner, path string, eligible *bool, reason *string, grade string, a *CacheAdvice) string {
	if *eligible && (s.apps == nil || s.apps() == nil) {
		*eligible = false
		a.Status = unknownStatus
		*reason = "请稍后重新扫描"
		return keep
	}
	if *eligible && s.apps().active(owner) {
		*eligible = false
		a.Status = quitStatus
		*reason = owner + " 正在运行"
		return keep
	}
	level := s.assess(path, eligible, reason, grade)
	if !*eligible {
		return keep
	}

	a.Status = reviewStatus
	if level == recommended {
		a.Status = readyStatus
	}
	return level
}

var gradleDist = regexp.MustCompile(`^gradle-[0-9]+(\.[0-9]+){1,3}-(bin|all)$`)
var electronHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

func ideCost(i *IDECacheItem) string {
	base := filepath.Base(i.Path)
	switch i.Category {
	case "Gradle Wrapper":
		if gradleDist.MatchString(base) {
			return downloadCost
		}
	case "Electron":
		if electronHash.MatchString(base) {
			return downloadCost
		}
	case "Android":
		if base == "cache" {
			return rebuildCost
		}
	case "Code", "Cursor", "Windsurf":
		switch base {
		case "Cache":
			return webCost
		case "CachedData", "Code Cache":
			return rebuildCost
		}
		if i.Category == "Cursor" && filepath.Base(filepath.Dir(i.Path)) == "CachedData" && commitName.MatchString(base) {
			return rebuildCost
		}
	}
	return ""
}

func agentCost(i *AIModelItem) string {
	if i.Kind == "model" {
		return "移除本地模型，使用前需重新获取权重"
	}
	if i.Kind != "agent-cache" {
		return ""
	}
	switch filepath.Base(i.Path) {
	case "update.dmg":
		return updateCost
	case "cache", "Cache", "component_crx_cache":
		return webCost
	case "Code Cache", "GPUCache", "GraphiteDawnCache", "cursor-compile-cache":
		return rebuildCost
	case "log", "logs", "debug":
		return logCost
	}
	return ""
}

func developerGrade(kind string) string {
	switch kind {
	case "npm", "pip", "uv", "cargo", "brew", "go", "gradle", "xcode":
		return recommended
	}
	return review
}

func oldCache(ms int64) bool { return ms > 0 && ms <= time.Now().Add(-7*24*time.Hour).UnixMilli() }

func appCost(i *AppCacheItem) string {
	switch i.Group {
	case "browser", "messenger":
		return webCost
	case "logs":
		return logCost
	case "icloud":
		return downloadCost
	}
	return ""
}
