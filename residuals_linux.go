package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
)

func (d *Disk) residueSources(context.Context) ([]residueSource, int, error) {
	valid := regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z0-9_-]+){2,}$`)
	missing := func(name string) (bool, error) {
		if !valid.MatchString(name) {
			return false, nil
		}
		for _, base := range []string{filepath.Join(userDataDir(d.home), "flatpak"), "/var/lib/flatpak"} {
			_, err := os.Lstat(filepath.Join(base, "app", name))
			if !os.IsNotExist(err) {
				return false, err
			}
		}
		return true, nil
	}
	return []residueSource{{filepath.Join(d.home, ".var", "app"), "Flatpak 数据", missing}}, 0, nil
}
