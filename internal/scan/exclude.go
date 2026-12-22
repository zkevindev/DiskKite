package scan

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

// Exclusions match entry names at any depth or slash-separated paths from
// the selected root. The walker prunes matching directories before descent.
type Exclusions []string

func CompileExclusions(lines []string) (Exclusions, error) {
	out := Exclusions{}
	seen := map[string]bool{}
	for _, line := range lines {
		pattern := strings.TrimSpace(line)
		key := strings.ToLower(pattern)
		if key == "" || seen[key] {
			continue
		}
		if len(out) >= 64 {
			return nil, errors.New("最多可设置 64 条排除规则")
		}
		_, err := path.Match(key, "")
		if err != nil || len(key) > 256 || !utf8.ValidString(key) || strings.ContainsAny(key, "\\:\x00\n\r") || path.IsAbs(key) || path.Clean(key) != key || key == "." || key == ".." || strings.HasPrefix(key, "../") || strings.Contains(key, "**") {
			return nil, fmt.Errorf("无效的排除规则 %q，请使用名称、通配符或相对路径", pattern)
		}
		seen[key] = true
		out = append(out, key)
	}
	return out, nil
}

func (rules Exclusions) skips(rel, name string) bool {
	if strings.EqualFold(name, ".diskkite-recovery") || strings.EqualFold(name, ".diskkite") {
		return true
	}
	if len(rules) == 0 {
		return false
	}
	rel, name = strings.ToLower(rel), strings.ToLower(name)
	for _, pattern := range rules {
		target := name
		if strings.Contains(pattern, "/") {
			target = rel
		}
		if match, _ := path.Match(pattern, target); match {
			return true
		}
	}
	return false
}
