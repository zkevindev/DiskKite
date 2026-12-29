package main

import (
	"context"
	"github.com/zkevindev/DiskKite/internal/scan"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Read metadata only from small regular files. Never execute project code.
func smallFile(path string, limit int64) ([]byte, error) {
	if scan.CheckPath(path) != nil {
		return nil, unverified
	}
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, unverified
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	now, err := f.Stat()
	if err != nil || !os.SameFile(st, now) {
		return nil, unverified
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, unverified
	}
	return data, nil
}

func rustOverrides(home string) ([]projectPin, int) {
	file := filepath.Join(home, ".rustup", "settings.toml")
	if _, err := os.Lstat(file); os.IsNotExist(err) {
		return nil, 0
	}
	data, err := smallFile(file, 1<<20)
	if err != nil {
		return []projectPin{{"rust", "*", "rustup 配置不可读"}}, 1
	}
	var pins []projectPin
	inOverrides := false
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inOverrides = strings.TrimSpace(strings.SplitN(line, "#", 2)[0]) == "[overrides]"
			continue
		}
		if !inOverrides || line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// The project key can contain '=' or '#'. Only the toolchain value matters.
		loc := rustAssignment.FindStringSubmatch(line)
		if len(loc) != 2 {
			return append(pins, projectPin{"rust", "*", "rustup 配置不完整"}), 1
		}
		pins = append(pins, projectPin{"rust", loc[1], "rustup overrides"})
	}
	return pins, 0
}

var rustAssignment = regexp.MustCompile("=\\s*[\"']([a-zA-Z0-9_.-]+)[\"']\\s*(?:#.*)?$")

func pythonPins(path string) []projectPin {
	for _, bin := range []string{"bin/python", "bin/python3", "Scripts/python.exe"} {
		resolved, err := filepath.EvalSymlinks(filepath.Join(filepath.Dir(path), bin))
		if err != nil {
			continue
		}
		parent := filepath.Dir(filepath.Dir(resolved))
		if filepath.Base(filepath.Dir(resolved)) != "bin" {
			parent = filepath.Dir(resolved)
		}
		name := filepath.Base(parent)
		if strings.HasPrefix(name, "cpython-") || pinNumber.MatchString(name) {
			return []projectPin{{"python", strings.TrimPrefix(name, "cpython-"), "虚拟环境解释器"}}
		}
	}
	return nil
}

func imageFile(path string) bool {
	n := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(n, ".yaml") || strings.HasSuffix(n, ".yml") {
		// Avoid reading large unrelated lock files, schemas and generated documents.
		if strings.HasSuffix(n, "-lock.yaml") || strings.Contains(n, "openapi") || strings.HasSuffix(n, "configmap.yaml") {
			return false
		}
		return true
	}
	return n == "dockerfile" || strings.HasPrefix(n, "dockerfile.") || strings.HasSuffix(n, ".dockerfile") || n == "containerfile" || strings.HasSuffix(n, ".sh") || n == "makefile"
}

var runCommand = regexp.MustCompile(`(?:^|[[:space:]])(?:docker|podman)[[:space:]]+(?:run|pull|create)[[:space:]]+`)
var literalImage = regexp.MustCompile(`^[a-z0-9][a-z0-9./_-]*(?::[[:alnum:]_.-]+|@sha256:[a-f0-9]{64})$`)
var imageLine = regexp.MustCompile("(?i)^\\s*(?:-\\s*)?(?:from\\s+(?:--platform=\\S+\\s+)?|image\\s*:\\s*)[\"']?([a-z0-9][a-z0-9_.:/@-]*)(?:[\"'\\s#]|$)")

func imagePins(text string) []projectPin {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\\\r\n", " "), "\\\n", " ")
	var pins []projectPin
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		if loc := runCommand.FindStringIndex(line); loc != nil {
			// Match only literal versioned tokens. Do not evaluate substitutions or source scripts.
			for _, part := range strings.Fields(line[loc[1]:]) {
				if strings.HasPrefix(part, "#") {
					break
				}
				token := strings.Trim(part, "'\"")
				if literalImage.MatchString(token) {
					pins = append(pins, projectPin{"image", imageKey(token), "容器命令"})
				}
			}
		}
		if match := imageLine.FindStringSubmatch(line); match != nil {
			pins = append(pins, projectPin{"image", imageKey(match[1]), "项目配置"})
		}
	}
	return pins
}
func imageKey(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "docker.io/"), "library/")
	if !strings.Contains(s, "@") && !strings.Contains(filepath.Base(s), ":") {
		s += ":latest"
	}
	return s
}

func referencePins(ctx context.Context, home string) ([]projectPin, int) {
	state := newInspection(ctx)
	if state.pins != nil {
		return state.pins()
	}
	return projectPins(ctx, home, state.project)
}
