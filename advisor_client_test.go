//go:build !classic

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAdvisorPlan(t *testing.T) {
	a := advisorFixture(t)
	a.report.Categories = append(a.report.Categories, CheckupCategory{Key: "sentinel-key"}, CheckupCategory{Key: "hidden", GradeTotals: GradeTotals{RecommendedBytes: 100}})
	a.openAdvisor("")
	f := a.advisor.facts
	b, _ := json.Marshal(f)
	if strings.Contains(string(b), "sentinel") || len(f.Categories) != 5 || f.Categories[0].Sources["browser"] != 3<<30 || f.Categories[0].Age["90daysOrMore"] != 3<<30 {
		t.Fatal(string(b))
	}
	for _, v := range []string{"NaN", "Inf", "0", "-1", "0.0001", "1000001", "abc"} {
		if _, e := readGoal(v, false, false); e == nil {
			t.Fatal(v)
		}
	}
	g, e := readGoal("1.5", true, true)
	if e != nil || g.Bytes != 1536<<20 {
		t.Fatal(g, e)
	}
	p := planFor(f, g, advisorAnswer{Priorities: []advisorPriority{{Category: "docker"}, {Category: "installers"}}})
	if p.total != 4<<30 || p.steps[0].key != "installers" {
		t.Fatal(p)
	}
	g.Bytes = 20 << 30
	p = planFor(f, g, advisorAnswer{})
	if p.total != 6<<30 || len(p.steps) != 3 || p.steps[2].grade != 1 {
		t.Fatal(p)
	}
	g.AvoidDev = false
	if planFor(f, g, advisorAnswer{}).total != 10<<30 {
		t.Fatal("manual")
	}
	a.openAdvisor("aimodels")
	if len(a.advisor.facts.Categories) != 1 || len(planFor(a.advisor.facts, g, advisorAnswer{}).steps) != 0 {
		t.Fatal("protected scope")
	}
}

func TestAdvisorHistory(t *testing.T) {
	a := advisorFixture(t)
	now, total := a.report.ScannedAt, a.report.Volume.Total
	pts := []SpacePoint{{At: now, Total: total, Available: 0}, {At: now - 1, Total: total - 1, Available: 10}, {At: now - 5, Total: total, Available: -1}}
	for i := 1; i <= 17; i++ {
		pts = append(pts, SpacePoint{At: now - int64(i)*time.Hour.Milliseconds(), Total: total, Available: int64(130+i) << 30})
	}
	f := projectAdvisor(a.report, &a.details, pts, "appcaches")
	trend := trendFor(f)
	if len(f.Trend) != 14 || trend.elapsed != 14 || trend.delta != -16<<30 || trend.largestLoss != 3<<30 {
		t.Fatal(f, trend)
	}
	prev := CheckupReport{ScannedAt: now - 1, Volume: a.report.Volume, Categories: []CheckupCategory{{Key: "appcaches", TotalBytes: 3 << 30}, {Key: "docker", TotalBytes: 100}}, Warnings: 1}
	f.compare(prev, a.report)
	if f.Change != nil {
		t.Fatal(f.Change)
	}
	prev.Warnings = 0
	f.compare(prev, a.report)
	if len(f.Change) != 1 || f.Change["appcaches"] != 2<<30 {
		t.Fatal(f.Change)
	}
}

func TestAdvisorProvider(t *testing.T) {
	for _, url := range []string{"file:///x", "https://me:pass@domain.test/v1", "https://domain.test/v1?key=x", "http://localhost/v1#foo", "http://example.test/v1", "http://localhost.fake/", "https://host/secret-123"} {
		if _, e := parseAdvisorService(AdvisorConfig{"custom", url, "test"}, "secret-123"); e == nil {
			t.Fatal(url)
		}
	}
	if _, e := parseAdvisorService(AdvisorConfig{"ollama", "https://example.test", "m"}, ""); e == nil {
		t.Fatal("local mode")
	}
	a := advisorFixture(t)
	a.openAdvisor("")
	for i := 0; i < 5; i++ {
		a.advisor.turns = append(a.advisor.turns, advisorTurn{Question: string(rune('a' + i))})
	}
	p, e := a.advisor.prompt()
	if e != nil || len(p.History) != 3 || p.History[0].Question != "c" {
		t.Fatal(e, p.History)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sentinel-auth" {
			t.Error("authorization")
		}
		switch r.URL.Path {
		case "/v1/models":
			if r.Method != "GET" {
				t.Error(r.Method)
			}
			io.WriteString(w, `{"data":[{"id":"mock"},{"id":"mock"}]}`)
		case "/v1/chat/completions":
			b, _ := io.ReadAll(r.Body)
			if r.Method != "POST" || strings.Contains(string(b), "sentinel") || !strings.Contains(string(b), "allowedPriorities") || !strings.Contains(string(b), "Use English.") {
				t.Error("unexpected payload")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"summary":"Review cached pages","priorities":[{"category":"appcaches","why":"Rebuildable","check":"Close browser"}]}`}}}})
		case "/redirect":
			http.Redirect(w, r, "/unexpected", 302)
		case "/error":
			http.Error(w, "sentinel-server-secret", 403)
		case "/big":
			io.WriteString(w, strings.Repeat(" ", 513<<10)+"{}")
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	}))
	defer server.Close()
	svc, e := parseAdvisorService(AdvisorConfig{"lmstudio", server.URL, "mock"}, "sentinel-auth")
	if e != nil || !svc.local {
		t.Fatal(e)
	}
	ctx := context.Background()
	models, e := svc.models(ctx)
	if e != nil || len(models) != 1 || models[0] != "mock" {
		t.Fatal(models, e)
	}
	answer, e := svc.analyze(ctx, p, true)
	if e != nil || len(answer.Priorities) != 1 {
		t.Fatal(answer, e)
	}
	svc.base = server.URL
	for _, path := range []string{"/redirect", "/error", "/big"} {
		if e := svc.request(ctx, path, nil, new(any)); e == nil || strings.Contains(e.Error(), "sentinel") {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := svc.analyze(ctx, p, false); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

func TestAdvisorRejectUnsafe(t *testing.T) {
	a := advisorFixture(t)
	a.openAdvisor("")
	p, _ := a.advisor.prompt()
	good := `{"summary":"Review","priorities":[{"category":"appcaches","why":"cached","check":"close"}]}`
	if _, e := parseAdvice(good, p); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{good + "{}", `{"summary":"bad"}`, strings.Replace(good, "Review", "123 GiB", 1), strings.Replace(good, "Review", "https://domain.test", 1), strings.Replace(good, "appcaches", "docker", 1), strings.Replace(good, "appcaches", "aimodels", 1), strings.Replace(good, "appcaches", "unknown", 1), strings.Replace(good, "cached", "/Users/test", 1), strings.Replace(good, `"why"`, `"action":"delete","why"`, 1), `{"summary":"bad","priorities":[{"category":"appcaches","why":"a","check":"b"},{"category":"appcaches","why":"a","check":"b"}]}`} {
		if _, e := parseAdvice(bad, p); e == nil {
			t.Fatal(bad)
		}
	}
}
