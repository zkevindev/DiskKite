//go:build darwin || linux

package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestContainersScanAndGuardedCleanup(t *testing.T) {
	dir, err := os.MkdirTemp("", "dk-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if realDir, err := filepath.EvalSymlinks(dir); err == nil {
		dir = realDir
	}
	sock := filepath.Join(dir, "d.sock")
	if len(sock) > 95 {
		dir, err = os.MkdirTemp("/tmp", "dk-*")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		if realDir, err := filepath.EvalSymlinks(dir); err == nil {
			dir = realDir
		}
		sock = filepath.Join(dir, "d.sock")
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	deleted := map[string]bool{}
	imageNowUsed := false

	mux := http.NewServeMux()
	mux.HandleFunc("/system/df", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"BuildCache": []map[string]any{
				{"Size": 50 << 20, "Shared": false, "InUse": false, "LastUsedAt": time.Now().Add(-48 * time.Hour)},
				{"Size": 20 << 20, "Shared": false, "InUse": true, "LastUsedAt": time.Now()},
			},
			"Containers": []map[string]any{
				{"Id": "ctr-running", "Names": []string{"/web"}, "Image": "nginx:latest", "ImageID": "sha256:img-used", "State": "running", "Status": "Up 2 hours", "SizeRw": 10 << 20, "Created": time.Now().Unix()},
				{"Id": "ctr-stopped", "Names": []string{"/old-job"}, "Image": "alpine:3", "ImageID": "sha256:img-used2", "State": "exited", "Status": "Exited (0) 3 days ago", "SizeRw": 15 << 20, "Created": time.Now().Unix()},
			},
			"ImageUsage": map[string]int64{"TotalSize": 310 << 20, "Reclaimable": 210 << 20},
			"Images": []map[string]any{
				{"Id": "sha256:img-used", "RepoTags": []string{"nginx:latest"}, "Size": 100 << 20, "Containers": 1, "Created": time.Now().Unix()},
				{"Id": "sha256:img-unused", "RepoTags": []string{"old:1.0"}, "Size": 200 << 20, "SharedSize": 60 << 20, "Containers": 0, "Created": time.Now().Unix()},
				{"Id": "sha256:img-raced", "RepoTags": []string{"<none>:<none>"}, "Size": 80 << 20, "SharedSize": 20 << 20, "Containers": 0, "Created": time.Now().Unix()},
			},
		})
	})
	mux.HandleFunc("/build/prune", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RawQuery != "all=false" {
			http.Error(w, "bad", 400)
			return
		}
		deleted["build"] = true
		_ = json.NewEncoder(w).Encode(map[string]any{"SpaceReclaimed": 50 << 20})
	})
	mux.HandleFunc("/containers/ctr-stopped/json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"State": map[string]bool{"Running": false}})
	})
	mux.HandleFunc("/containers/ctr-stopped", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" || r.URL.RawQuery != "v=false&force=false" {
			http.Error(w, "bad", 400)
			return
		}
		deleted["ctr-stopped"] = true
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/containers/json", func(w http.ResponseWriter, r *http.Request) {
		list := []map[string]any{{"ImageID": "sha256:img-used"}}
		if imageNowUsed {
			list = append(list, map[string]any{"ImageID": "sha256:img-raced"})
		}
		_ = json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("/images/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/images/sha256:img-unused/json" {
			_ = json.NewEncoder(w).Encode(map[string]any{"Id": "sha256:img-unused", "RepoTags": []string{"old:1.0"}})
			return
		}
		if r.Method != "DELETE" || r.URL.RawQuery != "force=false&noprune=false" {
			http.Error(w, "bad", 400)
			return
		}
		deleted[strings.TrimPrefix(r.URL.Path, "/images/")] = true
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	ctx := t.Context()
	report, tickets, err := scanContainerEngines(ctx, []ContainerEngine{{Name: "TestEngine", Socket: sock}})
	if err != nil || !report.ReadOnly || len(report.Items) != 6 {
		t.Fatal(report, err)
	}

	if report.Bytes != (310+50+15+10)<<20 || report.EligibleBytes != (210+50+15)<<20 {
		t.Fatalf("engine summary counted twice or ignored: %+v", report)
	}
	if report.SharedBytes != 110<<20 || report.CheckupBytes != 265<<20 {
		t.Fatal("exclusive and shared image layers", report)
	}
	details := checkupDetails{images: report}
	var retained int64
	for _, row := range details.categoryRows("docker", keep, "", false) {
		retained += row.size
		if row.id != "" {
			t.Fatal("retained layers have action ID")
		}
	}
	if retained+report.CheckupBytes != report.Bytes {
		t.Fatal("container details do not reconcile")
	}
	var selection int64
	for _, item := range report.Items {
		if item.Kind == "image" && item.Eligible {
			selection += item.Bytes
		}
	}
	if selection != 200<<20 {
		t.Fatalf("selection included shared layers: %d", selection)
	}
	d := testDisk(t)
	d.containers.tickets = map[string]containerTicket{}
	var ids []string
	protected := 0
	for i, tk := range tickets {
		if tk.item.Eligible {
			id := "tk-" + string(rune('a'+i))
			tk.item.ID = id
			d.containers.tickets[id] = tk
			ids = append(ids, id)
		} else {
			protected++
		}
	}
	if protected != 2 || len(ids) != 4 {
		t.Fatal("expected 2 protected and 4 eligible", protected, len(ids), report.Items)
	}

	// Simulate race: img-raced becomes referenced right after user confirmation.
	d.containers.confirm = func(context.Context, []ContainerItem) (bool, error) {
		imageNowUsed = true
		return true, nil
	}
	res, err := d.CleanContainers(ctx, ids)
	if err != nil || res.Cancelled || len(res.Results) != 4 {
		t.Fatal(res, err)
	}
	if !deleted["build"] || !deleted["ctr-stopped"] || !deleted["sha256:img-unused"] {
		t.Fatal("expected safe items cleaned", deleted)
	}
	if deleted["sha256:img-raced"] {
		t.Fatal("raced image was deleted despite container referencing it!")
	}
	incomplete := 0
	for _, o := range res.Results {
		if o.Incomplete {
			incomplete++
		}
	}
	if incomplete != 1 {
		t.Fatal("expected 1 skipped raced item", res.Results)
	}
}
