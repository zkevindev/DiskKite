//go:build !classic

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAdvisorPartialComparison(t *testing.T) {
	a := advisorFixture(t)
	a.report.Warnings = 2
	a.report.Categories[1].Warnings = 2
	prev := a.report
	prev.ScannedAt--
	prev.Categories = append([]CheckupCategory(nil), a.report.Categories...)
	prev.Categories[1].Warnings = 0
	prev.Categories[2].Warnings = 1
	prev.Warnings = 1
	for i := range prev.Categories {
		prev.Categories[i].TotalBytes--
	}
	a.advisor.previous = prev
	a.openAdvisor("")
	f := a.advisor.facts
	if len(f.Change) != 2 || f.Change["appcaches"] != 1 || f.Change["aimodels"] != 1 {
		t.Fatal(f.Change)
	}
	a.advisor.avoidDev = true
	a.advisor.turns = []advisorTurn{{Question: "previous", Answer: advisorAnswer{Priorities: []advisorPriority{{Category: "aimodels"}}}}}
	p, err := a.advisor.prompt()
	if len(p.History) != 0 {
		t.Fatal("excluded categories in prior context")
	}
	if err != nil || len(p.Facts.Change) != 1 || len(p.Facts.Categories) != 2 || len(f.Change) != 2 {
		t.Fatal(p, err)
	}
	a.openAdvisor("docker")
	p, err = a.advisor.prompt()
	if err == nil || len(p.Facts.Categories) > 0 || len(p.Allowed) > 0 {
		t.Fatal(p, err)
	}
}

func TestAdvisorActualRequestAndProbe(t *testing.T) {
	a := advisorFixture(t)
	a.openAdvisor("")
	a.advisor.facts.Change = map[string]int64{"docker": 12345, "installers": 16}
	a.advisor.avoidDev = true
	p, err := a.advisor.prompt()
	if err != nil {
		t.Fatal(err)
	}
	preview, _ := json.Marshal(p)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != "POST" {
			t.Error("probe must test chat")
		}
		var payload struct {
			Model    string
			Messages []struct{ Role, Content string }
		}
		if e := json.NewDecoder(r.Body).Decode(&payload); e != nil || payload.Model != "local" {
			t.Error("bad payload")
			return
		}
		switch len(payload.Messages) {
		case 1:
			if payload.Messages[0].Content != "Reply with OK." || payload.Messages[0].Role != "user" {
				t.Error("probe data leak")
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"OK"}}]}`)
		case 2:
			data := payload.Messages[1].Content
			if data != string(preview) {
				t.Error("preview differs from sent data")
			}
			for _, key := range []string{"docker", "aimodels", "safe", "idecaches", "toolchains", "xcode", "12345", "sentinel"} {
				if strings.Contains(data, key) {
					t.Error(key)
				}
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"{\"summary\":\"Review\",\"priorities\":[]}"}}]}`)
		default:
			t.Error("unexpected messages")
		}
	}))
	defer server.Close()
	svc, e := parseAdvisorService(AdvisorConfig{"ollama", server.URL, "local"}, "")
	if e != nil {
		t.Fatal(e)
	}
	if e = svc.probe(t.Context()); e != nil {
		t.Fatal(e)
	}
	// Even a caller with the unfiltered local snapshot cannot transmit excluded categories.
	p.Facts = a.advisor.facts
	if _, e = svc.analyze(t.Context(), p, false); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if svc.probe(ctx) == nil {
		t.Fatal("cancelled probe succeeded")
	}
}

func TestAdvisorSensitiveQuestions(t *testing.T) {
	s := advisorState{}
	for _, q := range []string{"/Users/test/path", "检查/Applications/Editor.app", "/Library/Caches/test", "/opt/demo", "/自定义/目录", "/Volumes/X", "/etc/hosts", "~/Downloads/demo", "file:///tmp/example", "C:\\temp\\demo", `\\\\server\share`, "api_key=abc123", "Bearer sentinel"} {
		s.question = q
		if _, err := s.prompt(); err == nil {
			t.Errorf("not blocked: %q", q)
		}
	}
	s.question = "Should I keep IDE/Agent caches?"
	if _, e := s.prompt(); e != nil {
		t.Fatal(e)
	}
}

func TestAdvisorClearAndIssueDetails(t *testing.T) {
	a := advisorFixture(t)
	a.report.Warnings = 1
	a.report.Issues = []ScanIssue{{"appcaches", "permission", "系统拒绝读取 Safari 缓存，已跳过该目录。", 1}, {"safe", "protected", "缓存位于 Git 工作目录，已按保护规则跳过。", 2}}
	a.openAdvisor("")
	a.cfg.Advisor = AdvisorConfig{"ollama", "http://127.0.0.1:11434/v1", "demo"}
	s := &a.advisor
	s.turns = []advisorTurn{{Question: "old", Answer: advisorAnswer{Summary: "answer"}}}
	s.question = "unfinished"
	a.notice = "请求已取消"
	win := ui.NewTester(a.view, 1060, 720)
	click := func(label string) {
		t.Helper()
		if err := win.Click(label); err != nil {
			t.Fatal(err, win.Texts())
		}
		win.Frame()
	}
	click("清空对话")
	if s.question != "" || len(s.turns) > 0 || a.notice != "" || s.preview {
		t.Fatal("stale conversation")
	}
	click("扫描警告 · 1")
	if !a.issuesOpen || !win.HasText("权限不足") || !win.HasText("正常保护") {
		t.Fatal(win.Texts())
	}
	click("返回")
	if a.issuesOpen || !s.open {
		t.Fatal("lost advisor state")
	}
	click("模型设置")
	if !win.HasText("测试连接") {
		t.Fatal(win.Texts())
	}
}

func TestAdvisorAutoHistory(t *testing.T) {
	d := testDisk(t)
	r := CheckupReport{ScannedAt: time.Now().UnixMilli(), Volume: Volume{Total: 100 << 30, Available: 20 << 30}}
	save := func(enabled bool, want int) {
		t.Helper()
		if err := d.recordCheckupSpace(r, enabled); err != nil {
			t.Fatal(err)
		}
		pts, err := d.SpaceHistory()
		if err != nil || len(pts) != want {
			t.Fatal(pts, err)
		}
	}
	save(false, 0)
	save(true, 1)
	save(true, 1)
	r.ScannedAt += 30000
	save(true, 1)
	r.Volume.Available -= 1 << 30
	save(true, 2)
	r.ScannedAt += time.Hour.Milliseconds()
	save(true, 3)
	r.ScannedAt--
	save(true, 3)
	if pts, err := d.RecordSpace(); err != nil || len(pts) != 4 {
		t.Fatal("manual recording", err)
	}
	if err := os.WriteFile(d.home+"/.diskkite/space.json", []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.recordCheckupSpace(r, true); err == nil {
		t.Fatal("corrupt history overwritten")
	}
}
