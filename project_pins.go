package main

import (
	"context"
	"encoding/json"
	"github.com/zkevindev/DiskKite/internal/scan"

	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type projectPin struct{ tool, version, source string }

var pinNumber = regexp.MustCompile(`^[vV]?([0-9]+(?:\.[0-9]+){0,3})(?:\.[xX*])?$`)

func pinTool(name string) string {
	switch strings.ToLower(name) {
	case "node", "nodejs", "node.js":
		return "node"
	case "python", "python3":
		return "python"
	case "rust", "rustup":
		return "rust"
	case "golang", "go":
		return "go"
	case "ruby":
		return "ruby"
	}
	return strings.ToLower(name)
}
func matchesPin(p projectPin, i ToolchainItem) bool {
	if p.tool != pinTool(i.Runtime) {
		return false
	}
	v := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(i.Version, "cpython-"), "go"), "v")
	if p.version == "*" && p.tool == "rust" {
		return true
	}
	if p.version == "" {
		return false
	}
	return v == p.version || strings.HasPrefix(v, p.version+"-") || strings.HasPrefix(v, p.version+".")
}

var pinFiles = map[string]string{".nvmrc": "node", ".node-version": "node", ".python-version": "python", ".ruby-version": "ruby", ".go-version": "go", "rust-toolchain": "rust", "rust-toolchain.toml": "rust", "pyvenv.cfg": "python", "go.mod": "go", "go.work": "go", "package.json": "node", ".tool-versions": "", ".mise.toml": "", "mise.toml": ""}

func parsePins(name, content string) []projectPin {
	var pins []projectPin
	add := func(tool, s string) {
		s = strings.Trim(strings.TrimSpace(s), "'\"")
		m := pinNumber.FindStringSubmatch(s)
		if m != nil {
			s = m[1]
		} else if tool != "rust" || s == "" {
			return
		}
		pins = append(pins, projectPin{pinTool(tool), s, name})
	}
	if name == "package.json" {
		var pkg struct{ Volta, Engines map[string]string }
		if json.Unmarshal([]byte(content), &pkg) == nil {
			add("node", pkg.Volta["node"])
			add("node", pkg.Engines["node"])
		}
		return pins
	}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		switch name {
		case "rust-toolchain.toml", "rust-toolchain":
			if key == "channel" {
				add("rust", value)
			} else if name == "rust-toolchain" && len(fields) == 1 && !strings.HasPrefix(line, "[") {
				add("rust", line)
			}
		case "pyvenv.cfg":
			if key == "version" || key == "version_info" {
				add("python", value)
			}
		case "go.mod", "go.work":
			if len(fields) == 2 && (fields[0] == "go" || fields[0] == "toolchain") {
				add("go", strings.TrimPrefix(fields[1], "go"))
			}
		case ".tool-versions":
			for _, v := range fields[1:] {
				add(fields[0], v)
			}
		case ".mise.toml", "mise.toml":
			add(key, value)
		default:
			add(pinFiles[name], fields[0])
		}
	}
	return pins
}
func projectPins(ctx context.Context, home, selected string) ([]projectPin, int) {
	extra, err := (&Disk{home: home}).ReferenceRoots()
	pins, warnings := rustOverrides(home)
	if err != nil {
		warnings++
	}
	roots := append([]string{selected}, extra...)
	explicit := len(roots)
	for _, dir := range []string{"work", "Projects", "Developer", "code", "src", "repos", "github", "go/src", "Documents/GitHub"} {
		roots = append(roots, filepath.Join(home, dir))
	}
	visited := map[string]bool{}
	for index, root := range roots {
		entries, files := 0, 0
		if index < explicit && root != "" && scan.CheckPath(root) != nil {
			warnings++
			continue
		}
		if root == "" || scan.CheckPath(root) != nil {
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			entries++
			if entries > 120000 || files >= 5000 {
				recordIssue(ctx, "toolchains", "limit", "项目引用扫描达到上限（12 万个目录项或 5000 个配置文件）。请缩小项目引用目录。", 1)
				return unverified
			}
			if err != nil {
				warnings++
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				if visited[path] {
					return filepath.SkipDir
				}
				if path != root {
					rel, _ := filepath.Rel(root, path)
					if strings.Count(rel, string(os.PathSeparator)) >= 9 || strings.HasPrefix(name, ".") && name != ".venv" && name != ".github" {
						return filepath.SkipDir
					}
					switch name {
					case "node_modules", "target", "build", "dist", "vendor", "Pods", "__pycache__", "DerivedData", ".git", "site-packages", "__tests__", "out", "bin", "obj", "venv-cache":
						return filepath.SkipDir
					}
				}
				visited[path] = true
				return nil
			}
			if _, ok := pinFiles[name]; !ok && !imageFile(name) || !d.Type().IsRegular() {
				return nil
			}
			files++
			b, e := smallFile(path, 256<<10)
			if e != nil {
				warnings++
				return nil
			}
			if imageFile(name) {
				pins = append(pins, imagePins(string(b))...)
			} else {
				if name == "pyvenv.cfg" {
					pins = append(pins, pythonPins(path)...)
				}
				pins = append(pins, parsePins(name, string(b))...)
			}
			return nil
		})
		if err != nil {
			warnings++
			if ctx.Err() != nil {
				break
			}
		}
	}
	return pins, warnings
}
func protectPins(pins []projectPin, i *ToolchainItem) {
	if !i.Eligible {
		return
	}
	for _, p := range pins {
		if matchesPin(p, *i) {
			i.Eligible = false
			i.Command = ""
			i.Reason = "项目声明 " + p.source + " · " + p.version + "，已保护"
			return
		}
	}
	i.Reason = "已扫描范围未发现固定版本引用，请确认其他项目依赖"
}
