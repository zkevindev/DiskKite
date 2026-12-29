package main

import (
	"context"
	"sort"
	"strings"
)

func scanBusy(ctx context.Context) (func(string) bool, error) {
	paths, err := openPaths(ctx)
	if err != nil {
		return nil, err
	}
	for i, p := range paths {
		paths[i] = strings.ToLower(p)
	}
	sort.Strings(paths)
	return func(root string) bool {
		root = strings.ToLower(root)
		if _, ok := sort.Find(len(paths), func(i int) int { return strings.Compare(root, paths[i]) }); ok {
			return true
		}
		prefix := root + "/"
		i := sort.SearchStrings(paths, prefix)
		return i < len(paths) && strings.HasPrefix(paths[i], prefix)
	}, nil
}
