package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
)

func (d *Disk) residueSources(ctx context.Context) ([]residueSource, int, error) {
	return macResidueSources(ctx, d.home, d.Applications())
}

func macResidueSources(ctx context.Context, home string, apps []Location) ([]residueSource, int, error) {
	installed := map[string]bool{}
	warnings := 0
	for _, app := range apps {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		id := appIdentifier(ctx, app.Path)
		if id == "" {
			warnings++
			continue
		}
		installed[strings.ToLower(id)] = true
	}
	if len(installed) == 0 {
		return nil, 0, errors.New("无法核对已安装应用，已跳过残留分析")
	}
	missing := func(name string) (bool, error) {
		name = strings.ToLower(name)
		if !bundleIdentifier.MatchString(name) || strings.Count(name, ".") < 2 || strings.HasPrefix(name, "com.apple.") {
			return false, nil
		}
		// Keep related helper processes and shared vendor data out of the report.
		for id := range installed {
			if name == id || strings.HasPrefix(name, id+".") || strings.HasPrefix(id, name+".") {
				return false, nil
			}
		}
		return true, nil
	}
	lib := filepath.Join(home, "Library")
	return []residueSource{{filepath.Join(lib, "Caches"), "应用缓存", missing}, {filepath.Join(lib, "Logs"), "应用日志", missing}}, warnings, nil
}
