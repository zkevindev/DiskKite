// Package apps groups user-owned application directories without executing
// launchers, reading profile contents or requiring a package manager.
package apps

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zkevindev/DiskKite/internal/scan"
)

type Part struct {
	Path, Label, Category string
}

type Group struct {
	Name  string
	Parts []Part
}

type Layout struct {
	OS, Home, Config, Cache, Data string
}

type area struct {
	root, label, category, prefix string
	exclude                       []string
}

func (l Layout) areas() []area {
	if l.OS == "windows" {
		// LocalAppData also holds settings, profiles and databases. It is
		// not a cache directory even though os.UserCacheDir returns it.
		areas := []area{
			{l.Config, "漫游数据", "data", "", []string{"Microsoft", "Google", "Tencent"}},
			{l.Cache, "本地数据", "data", "", []string{"Microsoft", "Google", "Tencent", "Packages", "Programs", "Temp", "Application Data", "ConnectedDevicesPlatform", "VirtualStore", "CrashDumps", "BraveSoftware"}},
		}
		if filepath.IsAbs(l.Cache) {
			areas = append(areas,
				area{filepath.Join(l.Cache, "Programs"), "用户安装", "binary", "", []string{"Common"}},
				area{filepath.Join(l.Cache, "Packages"), "应用包数据", "data", "Windows 包 · ", nil})
		}
		return areas
	}
	return []area{
		{l.Config, "配置", "data", "", nil},
		{l.Data, "应用数据", "data", "", []string{"applications", "fonts", "icons", "themes", "Trash", "mime", "flatpak", "dbus-1", "keyrings"}},
		{l.Cache, "缓存", "cache", "", nil},
		{filepath.Join(l.Home, ".var", "app"), "Flatpak 数据", "data", "Flatpak · ", nil},
		{filepath.Join(l.Home, "snap"), "Snap 数据", "data", "Snap · ", nil},
	}
}

func excluded(a area, name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	for _, skip := range a.exclude {
		if strings.EqualFold(skip, name) {
			return true
		}
	}
	return false
}

// Catalog only enumerates one level of each known area. Exact names are
// case-sensitive on Linux. Package namespaces stay separate from loose folders.
func Catalog(l Layout) []Group {
	groups := map[string]*Group{}
	key := func(name string) string {
		if l.OS == "windows" {
			return strings.ToLower(name)
		}
		return name
	}
	add := func(name string, p Part) {
		k := key(name)
		if groups[k] == nil {
			groups[k] = &Group{Name: name}
		}
		g := groups[k]
		for _, existing := range g.Parts {
			if key(existing.Path) == key(p.Path) {
				return
			}
		}
		g.Parts = append(g.Parts, p)
	}
	for _, a := range l.areas() {
		if scan.CheckPath(a.root) != nil {
			continue
		}
		entries, err := os.ReadDir(a.root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || excluded(a, entry.Name()) {
				continue
			}
			path := filepath.Join(a.root, entry.Name())
			if scan.CheckPath(path) != nil {
				continue
			}
			name := entry.Name()
			if l.OS == "windows" && strings.EqualFold(name, "Microsoft VS Code") && a.category == "binary" {
				name = "Code"
			}
			add(a.prefix+name, Part{path, a.label, a.category})
		}
	}
	if l.OS == "windows" && filepath.IsAbs(l.Cache) {
		// Attribute only the product directory, never its vendor's whole tree.
		for _, product := range []struct{ root, name, dir, label string }{
			{l.Cache, "Google Chrome", "Google/Chrome/User Data", "浏览器资料"},
			{l.Cache, "Microsoft Edge", "Microsoft/Edge/User Data", "浏览器资料"},
			{l.Cache, "Brave", "BraveSoftware/Brave-Browser/User Data", "浏览器资料"},
			{l.Config, "企业微信", "Tencent/WXWork", "漫游数据"},
			{l.Cache, "企业微信", "Tencent/WXWork", "本地数据"},
			{l.Config, "微信", "Tencent/WeChat", "漫游数据"},
			{l.Cache, "微信", "Tencent/WeChat", "本地数据"},
			{l.Config, "微信", "Tencent/Weixin", "漫游数据"},
			{l.Cache, "微信", "Tencent/Weixin", "本地数据"},
		} {
			path := filepath.Join(product.root, product.dir)
			if scan.CheckPath(path) != nil {
				continue
			}
			if st, err := os.Stat(path); err == nil && st.IsDir() {
				add(product.name, Part{path, product.label, "data"})
			}
		}
	}
	result := make([]Group, 0, len(groups))
	for _, g := range groups {
		result = append(result, *g)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
