//go:build !classic

package main

import (
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Only this projection can reach a model. Never serialize checkupDetails,
// nativeRow, CheckupReport, file names, free-form scanner messages or tickets.
type advisorFacts struct {
	Total              int64             `json:"totalBytes"`
	Free               int64             `json:"freeBytes"`
	Warnings           int               `json:"scanWarnings"`
	Categories         []advisorCategory `json:"categories"`
	Trend              []advisorSample   `json:"capacityHistory,omitempty"`
	Change             map[string]int64  `json:"changeSincePreviousCheckupBytes,omitempty"`
	HistoryUnavailable bool              `json:"historyUnavailable,omitempty"`
}
type advisorCategory struct {
	Key         string `json:"category"`
	Warnings    int    `json:"warnings,omitempty"`
	SharedBytes int64  `json:"sharedBytes,omitempty"`
	GradeTotals
	Total   int64            `json:"totalBytes"`
	Count   int              `json:"reportedCount"`
	Info    bool             `json:"informationOnly,omitempty"`
	Sources map[string]int64 `json:"sourceBytes,omitempty"`
	Age     map[string]int64 `json:"lastModifiedBytes,omitempty"`
}
type advisorSample struct {
	HoursAgo int64 `json:"hoursAgo"`
	Free     int64 `json:"freeBytes"`
}

func projectAdvisor(r CheckupReport, d *checkupDetails, history []SpacePoint, scope string) advisorFacts {
	f := advisorFacts{Total: r.Volume.Total, Free: r.Volume.Available, Warnings: r.Warnings}
	if scope != "" {
		f.Warnings = 0
	}
	for _, c := range r.Categories {
		if scope != "" && scope != c.Key {
			continue
		}
		switch c.Key {
		case "safe", "docker", "aimodels", "xcode", "residuals", "idecaches", "toolchains", "appcaches", "installers", "archives", "bin", "hidden":
		default:
			continue
		}
		if scope != "" {
			f.Warnings = c.Warnings
		}
		cat := advisorCategory{Key: c.Key, Warnings: c.Warnings, SharedBytes: c.SharedBytes, GradeTotals: c.GradeTotals, Total: c.TotalBytes, Count: c.Count, Info: c.InfoOnly || c.Key == "bin" || c.Key == "hidden", Sources: map[string]int64{}, Age: map[string]int64{}}
		if cat.Info {
			cat.GradeTotals = GradeTotals{}
		}
		// Aggregate each source once. No paths, item IDs or scanner text.
		observe := func(size, modified int64, source string) {
			if size <= 0 {
				return
			}
			switch source {
			case "browser", "messenger", "logs", "icloud", "model", "agent-data", "agent-cache", "image", "container", "build-cache", "archive", "vm":
				cat.Sources[source] += size
			}
			if modified <= 0 || modified > r.ScannedAt {
				return
			}
			days := (r.ScannedAt - modified) / (24 * time.Hour).Milliseconds()
			bucket := "under7days"
			switch {
			case days >= 90:
				bucket = "90daysOrMore"
			case days >= 30:
				bucket = "30to89days"
			case days >= 7:
				bucket = "7to29days"
			}
			cat.Age[bucket] += size
		}
		switch c.Key {
		case "docker":
			for _, i := range d.images.Items {
				observe(i.Bytes, i.ModifiedAt, i.Kind)
			}
		case "aimodels":
			for _, i := range d.agents.Items {
				observe(i.ExclusiveBytes, i.ModifiedAt, i.Kind)
			}
		case "xcode":
			for _, i := range d.xcode.Items {
				observe(i.Bytes, i.ModifiedAt, "")
			}
		case "residuals":
			for _, i := range d.residuals.Items {
				observe(i.Bytes, i.ModifiedAt, "")
			}
		case "idecaches":
			for _, i := range d.ide.Items {
				observe(i.Bytes, i.ModifiedAt, "")
			}
		case "toolchains":
			for _, i := range d.tools.Items {
				observe(i.Bytes, i.ModifiedAt, "")
			}
		case "appcaches":
			for _, i := range d.apps.Items {
				observe(i.Bytes, i.ModifiedAt, i.Group)
			}
		case "installers":
			for _, i := range d.packages.Items {
				observe(i.Bytes, i.ModifiedAt, "")
			}
		case "archives":
			for _, i := range d.archives.Items {
				observe(i.Bytes, i.ModifiedAt, i.Kind)
			}
		}
		f.Categories = append(f.Categories, cat)
	}
	// Keep only samples from the same capacity, never infer a directory from them.
	for _, p := range history {
		if p.valid() && p.Total == f.Total && p.At < r.ScannedAt {
			f.Trend = append(f.Trend, advisorSample{(r.ScannedAt - p.At) / time.Hour.Milliseconds(), p.Available})
		}
	}
	sort.SliceStable(f.Trend, func(i, j int) bool { return f.Trend[i].HoursAgo > f.Trend[j].HoursAgo })
	if len(f.Trend) > 14 {
		f.Trend = f.Trend[len(f.Trend)-14:]
	}
	return f
}

// An older aggregate without a breakdown cannot identify incomplete categories.
func (r CheckupReport) unscopedWarnings() bool {
	n := r.Warnings
	for _, c := range r.Categories {
		n -= c.Warnings
	}
	return n > 0 && len(r.Issues) == 0
}

// Compare only categories complete in both checkups.
func (f *advisorFacts) compare(previous, current CheckupReport) {
	if previous.ScannedAt <= 0 || previous.ScannedAt >= current.ScannedAt || previous.Volume.Total != current.Volume.Total || current.Volume.Total <= 0 || previous.unscopedWarnings() || current.unscopedWarnings() {
		return
	}
	for _, c := range f.Categories {
		if c.Info || c.Warnings != 0 {
			continue
		}
		for _, old := range previous.Categories {
			if old.Key == c.Key && old.Warnings == 0 && !old.InfoOnly && c.Total != old.TotalBytes {
				if f.Change == nil {
					f.Change = map[string]int64{}
				}
				f.Change[c.Key] = c.Total - old.TotalBytes
				break
			}
		}
	}
}

type advisorGoal struct {
	Bytes         int64 `json:"goalBytes,omitempty"`
	IncludeReview bool  `json:"includeManualReview"`
	AvoidDev      bool  `json:"avoidDeveloperTools"`
}

func readGoal(s string, review, avoid bool) (advisorGoal, error) {
	g := advisorGoal{IncludeReview: review, AvoidDev: avoid}
	s = strings.TrimSpace(s)
	if s == "" {
		return g, nil
	}
	n, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(n) || n < 0.01 || n > 1e6 {
		return g, errors.New(nt("请输入 0.01 至 1000000 GiB 的目标，或留空"))
	}
	g.Bytes = int64(math.Ceil(n * (1 << 30)))
	return g, nil
}
func (g advisorGoal) allows(key string) bool {
	switch key {
	case "installers", "archives", "appcaches", "residuals":
		return true
	case "safe", "docker", "aimodels", "xcode", "idecaches", "toolchains":
		return !g.AvoidDev
	}
	return false
}

// Use the same projection for the preview, model request and trend card.
// Never mutate the original snapshot when toggling filters.
func (f advisorFacts) filtered(g advisorGoal) advisorFacts {
	if !g.AvoidDev {
		return f
	}
	out := f
	out.Categories = []advisorCategory{}
	out.Warnings = 0
	out.Change = nil
	for _, cat := range f.Categories {
		if !g.allows(cat.Key) {
			continue
		}
		out.Categories = append(out.Categories, cat)
		out.Warnings += cat.Warnings
		if delta, ok := f.Change[cat.Key]; ok {
			if out.Change == nil {
				out.Change = map[string]int64{}
			}
			out.Change[cat.Key] = delta
		}
	}
	return out
}

type advisorStep struct {
	key   string
	grade int
	bytes int64
}
type advisorPlan struct {
	steps []advisorStep
	total int64
}

// The model can rank eligible categories within a grade. It cannot add
// categories, change their grade, assign sizes, or name actionable files.
func planFor(f advisorFacts, g advisorGoal, answer advisorAnswer) advisorPlan {
	var p advisorPlan
	order := map[string]int{}
	for i, v := range answer.Priorities {
		order[v.Category] = i + 1
	}
	for grade := 0; grade <= 1; grade++ {
		if grade == 1 && !g.IncludeReview {
			break
		}
		var candidates []advisorStep
		for _, c := range f.Categories {
			if c.Info || !g.allows(c.Key) {
				continue
			}
			n := c.RecommendedBytes
			if grade == 1 {
				n = c.ReviewBytes
			}
			if n > 0 {
				candidates = append(candidates, advisorStep{c.Key, grade, n})
			}
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			a, b := candidates[i], candidates[j]
			x, y := order[a.key], order[b.key]
			if x != y {
				return x != 0 && (y == 0 || x < y)
			}
			return a.bytes > b.bytes
		})
		for _, c := range candidates {
			if g.Bytes > 0 && p.total >= g.Bytes {
				return p
			}
			p.steps = append(p.steps, c)
			p.total += c.bytes
		}
	}
	return p
}

type advisorTrend struct {
	elapsed, delta, largestLoss int64
}

func trendFor(f advisorFacts) (t advisorTrend) {
	if len(f.Trend) == 0 {
		return
	}
	first := f.Trend[0]
	t.elapsed = first.HoursAgo
	t.delta = f.Free - first.Free
	prev := first.Free
	for _, pt := range f.Trend[1:] {
		t.largestLoss = max(t.largestLoss, prev-pt.Free)
		prev = pt.Free
	}
	t.largestLoss = max(t.largestLoss, prev-f.Free)
	return
}
