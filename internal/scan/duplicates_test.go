package scan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDuplicates(t *testing.T) {
	dir := fixture(t)
	data := make([]byte, 1<<20)
	for _, name := range []string{"a", "dir/b", "c", "different"} {
		if name == "different" {
			data[len(data)-1] = 1
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(dir, "a"), filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(filepath.Join(dir, "a"), filepath.Join(dir, "link"))
	got, err := Duplicates(t.Context(), dir, 1)
	if err != nil || !got.ReadOnly || got.Count != 1 || got.ExtraBytes != 2<<20 || got.Warnings != 0 {
		t.Fatal(got, err)
	}
	g := got.Groups[0]
	if g.Count != 3 || len(g.Copies) != 3 || g.Size != 1<<20 {
		t.Fatal(g)
	}
	for i, name := range []string{"a", "c", "dir/b"} {
		if g.Copies[i].Path != filepath.Join(dir, name) || g.Copies[i].ModifiedAt <= 0 {
			t.Fatal(g)
		}
	}
	if r, err := Duplicates(t.Context(), dir, 2); err != nil || r.Count != 0 || r.Groups == nil {
		t.Fatal(r, err)
	}
	if _, err := Duplicates(t.Context(), dir, 0); err == nil {
		t.Fatal("invalid threshold")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Duplicates(ctx, dir, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestDigestRejectsReplacement(t *testing.T) {
	dir := fixture(t)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	name := filepath.Join("dir", "nested")
	path := filepath.Join(dir, name)
	info, err := root.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := measure(dir, filepath.ToSlash(name), info)
	if err != nil {
		t.Fatal(err)
	}
	c := candidate{name, m.identity, info.Size(), info.ModTime()}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, info.Size()), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, c.modified, c.modified); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.digest(t.Context(), root, make([]byte, 1024)); ok {
		t.Fatal("replacement was hashed")
	}
}

func TestPreferredCopy(t *testing.T) {
	cases := []struct {
		copies []Copy
		want   int
	}{
		{[]Copy{{Path: "a (1).pdf", ModifiedAt: 9}, {Path: "a.pdf", ModifiedAt: 1}}, 1},
		{[]Copy{{Path: "x", ModifiedAt: 1}, {Path: "folder/y", ModifiedAt: 2}}, 1},
		{[]Copy{{Path: "older/x", ModifiedAt: 2}, {Path: "x", ModifiedAt: 2}}, 1},
	}
	for _, tc := range cases {
		if got := Preferred(tc.copies); got != tc.want {
			t.Fatal(got, tc)
		}
	}
}
