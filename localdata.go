package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/zkevindev/DiskKite/internal/scan"
)

func localDir(home string, create bool) (*os.Root, error) {
	dir := filepath.Join(home, ".diskkite")
	if err := scan.CheckPath(home); err != nil {
		return nil, err
	}
	if create {
		if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return nil, err
		}
	}
	if err := scan.CheckPath(dir); err != nil {
		if !create && os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return os.OpenRoot(dir)
}

func readList[T any](root *os.Root, filename string) ([]T, error) {
	return readLimitedList[T](root, filename, 32<<10)
}

func readLimitedList[T any](root *os.Root, filename string, limit int64) ([]T, error) {
	items := []T{}
	invalid := errors.New("本地文件异常，已保留原文件，请检查 ~/.diskkite/" + filename)
	if st, err := root.Lstat(filename); err == nil {
		if !st.Mode().IsRegular() || st.Size() > limit || scan.CheckPath(filepath.Join(root.Name(), filename)) != nil {
			return nil, invalid
		}
		data, err := root.ReadFile(filename)
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(data, &items) != nil || items == nil {
			return nil, invalid
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return items, nil
}

func writeList[T any](root *os.Root, filename string, items []T) error {
	return writeLimitedList(root, filename, items, 32<<10)
}

func writeLimitedList[T any](root *os.Root, filename string, items []T, limit int) error {
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	if len(data) > limit {
		return errors.New("本地记录过大，未保存")
	}
	name := ".tmp-" + rand.Text()
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(name)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Rename(name, filename)
}
