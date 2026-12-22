package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir"), 0700); err != nil {
		t.Fatal(err)
	}
	name := "测试 file.txt"
	if runtime.GOOS != "windows" {
		name = "测试\nfile.txt"
	}
	for _, p := range []string{name, "dir/nested"} {
		if err := os.WriteFile(filepath.Join(root, p), []byte(strings.Repeat("disk", 4096)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestTree(t *testing.T) {
	root := fixture(t)
	var files, bytes int64
	result, err := Tree(t.Context(), root, func(relative string, n, modified int64, mode fs.FileMode) {
		if !mode.IsRegular() || modified <= 0 || n <= 0 {
			t.Errorf("bad metadata for %q", relative)
		}
		files++
		bytes += n
	})
	if err != nil || files != 2 || len(result.Items) != 2 || result.Warnings != 0 || bytes > result.Bytes {
		t.Fatal(result, files, bytes, err)
	}
	if result.Items[0].Bytes < result.Items[1].Bytes {
		t.Fatal("not sorted by space")
	}
	for _, item := range result.Items {
		st, err := os.Stat(filepath.Join(root, item.Name))
		if err != nil {
			t.Fatal(err)
		}
		if st.ModTime().UnixMilli() != item.ModifiedAt || item.Folder != st.IsDir() {
			t.Fatalf("got %+v, stat returned time=%d dir=%t", item, st.ModTime().UnixMilli(), st.IsDir())
		}
	}
	if _, err := Tree(t.Context(), filepath.Join(root, "dir", "nested"), nil); err == nil {
		t.Fatal("file accepted as root")
	}
}

func TestHardLinkCountedOnce(t *testing.T) {
	root := fixture(t)
	if err := os.Link(filepath.Join(root, "dir", "nested"), filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	var files []string
	result, err := Tree(t.Context(), root, func(name string, _, _ int64, _ fs.FileMode) { files = append(files, name) })
	if err != nil || len(files) != 2 || files[0] != "alias" || result.Warnings > 0 {
		t.Fatal(files, result, err)
	}
}

func TestLinksSkipped(t *testing.T) {
	root := fixture(t)
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(fixture(t), alias); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	result, err := Tree(t.Context(), root, nil)
	if err != nil || len(result.Items) != 2 {
		t.Fatal(result, err)
	}
	for _, path := range []string{alias, filepath.Join(alias, "dir")} {
		if _, err := Tree(t.Context(), path, nil); err == nil {
			t.Fatal("followed link", path)
		}
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result, err := Tree(ctx, fixture(t), func(_ string, _, _ int64, _ fs.FileMode) { cancel() })
	if !errors.Is(err, context.Canceled) || len(result.Items) != 0 {
		t.Fatal(result, err)
	}
}
