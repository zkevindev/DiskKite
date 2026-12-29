package main

import (
	"context"
	"os"
	"testing"
)

func TestRestrictedDescriptorTables(t *testing.T) {
	d := testDisk(t)
	path := sampleCache(t, d)
	s := &inspection{apps: func() runningApps { return runningApps{} }, opened: func() (func(string) bool, error) { return nil, os.ErrPermission }}
	ctx := context.WithValue(t.Context(), inspectKey{}, s)
	r, err := d.DeveloperCaches(ctx)
	if err != nil || len(r.Groups) != 1 || r.Groups[0].Level != review || r.Groups[0].Eligible[7].Count != 1 {
		t.Fatal(r, err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err = d.DeveloperCaches(ctx)
	if err != nil || r.Groups[0].Eligible[7].Count != 0 || r.Groups[0].BusyCount != 1 {
		t.Fatal(r, err)
	}
}
