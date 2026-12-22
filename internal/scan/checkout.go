package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
)

// CheckCheckout requires an exact match between the index and the on-disk
// tree, including directories that Git status may not report. The top-level
// .git file of a linked checkout is its only expected untracked entry.
func CheckCheckout(ctx context.Context, root string, files []string) error {
	invalid := errors.New("工作树包含额外目录、链接或无法核实的内容")
	expected := map[string]bool{".": true, ".git": false}
	for _, file := range files {
		if !fs.ValidPath(file) || file == ".git" || file == "." {
			return invalid
		}
		expected[file] = false
		for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
			if expected[dir] {
				break
			}
			expected[dir] = true
		}
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	var device uint64
	err = fs.WalkDir(dir.FS(), ".", func(rel string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		folder, ok := expected[rel]
		if err != nil || !ok || folder != entry.IsDir() {
			return invalid
		}
		info, err := entry.Info()
		if err != nil || link(info) || !owned(info) || !folder && !info.Mode().IsRegular() {
			return invalid
		}
		m, err := measure(root, rel, info)
		if err != nil {
			return err
		}
		if rel == "." {
			device = m.device
		}
		if m.device != device || !folder && m.linked {
			return invalid
		}
		delete(expected, rel)
		return nil
	})
	if err != nil {
		return err
	}
	if len(expected) != 0 {
		return invalid
	}
	return ctx.Err()
}
