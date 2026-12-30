package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zkevindev/DiskKite/internal/scan"
)

const mcpProtocolVersion = "2024-11-05"

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpToolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	IdempotentHint  bool `json:"idempotentHint"`
	OpenWorldHint   bool `json:"openWorldHint"`
}

type mcpToolDef struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	InputSchema map[string]any     `json:"inputSchema"`
	Annotations mcpToolAnnotations `json:"annotations"`
}

type mcpCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type mcpContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mcpCallResult struct {
	Content []mcpContent `json:"content"`
	IsError bool         `json:"isError,omitempty"`
}

func mcpToolDefinitions() []mcpToolDef {
	ro := mcpToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false}
	noArgs := map[string]any{
		"type":                 "object",
		"properties":           map[string]any{},
		"additionalProperties": false,
	}
	pathOnly := func(desc string) map[string]any {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": desc},
			},
			"required":             []string{"path"},
			"additionalProperties": false,
		}
	}
	pathWithMin := func(desc string, defaultMiB int) map[string]any {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":    map[string]any{"type": "string", "description": desc},
				"min_mib": map[string]any{"type": "integer", "description": fmt.Sprintf("Minimum file size in MiB (default %d)", defaultMiB)},
				"exclude": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "Optional names or relative paths to exclude (e.g. node_modules, *.zip)",
				},
			},
			"required":             []string{"path"},
			"additionalProperties": false,
		}
	}
	return []mcpToolDef{
		{
			Name:        "disk_checkup",
			Description: "Run a strictly read-only DiskKite space checkup summarizing reclaimable caches, AI models, containers, IDE caches, toolchains, installers, archives, Xcode, residuals, and hidden space.",
			InputSchema: noArgs,
			Annotations: ro,
		},
		{
			Name:        "analyze_path",
			Description: "Read-only directory disk usage breakdown and file type summary for a local path.",
			InputSchema: pathOnly("Absolute or relative directory path to analyze"),
			Annotations: ro,
		},
		{
			Name:        "find_large_files",
			Description: "Read-only scan for the largest files under a directory.",
			InputSchema: pathWithMin("Directory path to scan", 100),
			Annotations: ro,
		},
		{
			Name:        "find_duplicates",
			Description: "Read-only duplicate file scan (size + SHA-256) under a directory.",
			InputSchema: pathWithMin("Directory path to scan for duplicates", 10),
			Annotations: ro,
		},
		{
			Name:        "inspect_file_locks",
			Description: "Read-only lookup of local processes currently holding open file descriptors, mappings, or working directories on a file or folder.",
			InputSchema: pathOnly("File or directory path to inspect for open handles"),
			Annotations: ro,
		},
		{
			Name:        "list_ai_models",
			Description: "Read-only inventory of local AI models (Ollama, Hugging Face, LM Studio, ModelScope, etc.) and local AI agent caches/data.",
			InputSchema: noArgs,
			Annotations: ro,
		},
		{
			Name:        "list_ports",
			Description: "Read-only list of local TCP listening and UDP bound ports, owning processes, uptime, and residual macOS app listeners.",
			InputSchema: noArgs,
			Annotations: ro,
		},
		{
			Name:        "list_worktrees",
			Description: "Read-only audit of Git worktrees in a repository or multi-repo workspace, including protection reasons and ignored directory bloat.",
			InputSchema: pathOnly("Git repository or workspace directory path"),
			Annotations: ro,
		},
		{
			Name:        "hidden_space",
			Description: "Read-only diagnosis of hidden disk usage: APFS purgeable space, local Time Machine snapshots, device backups, trash, and DiskKite recovery bin.",
			InputSchema: noArgs,
			Annotations: ro,
		},
		{
			Name:        "space_history",
			Description: "Read-only capacity history recorded by DiskKite, including per-category attribution for free-space changes.",
			InputSchema: noArgs,
			Annotations: ro,
		},
		{
			Name:        "system_health",
			Description: "Read-only system status including CPU, memory, volume capacity, SSD SMART health, battery, and user LaunchAgents (with orphaned/missing-target status).",
			InputSchema: noArgs,
			Annotations: ro,
		},
		{
			Name:        "list_app_versions",
			Description: "Read-only macOS audit of duplicate app copies, preview channels, staged updates, and rollback backups.",
			InputSchema: noArgs,
			Annotations: ro,
		},
	}
}

type mcpServer struct {
	disk *Disk
}

func runMCPServer(ctx context.Context, d *Disk, in io.Reader, out io.Writer) error {
	srv := &mcpServer{disk: d}
	scanner := bufio.NewScanner(in)
	// Allow generous JSON-RPC messages (up to 4 MiB).
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)

	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req mcpRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(mcpResponse{
				JSONRPC: "2.0",
				Error:   &mcpError{Code: -32700, Message: "Parse error: " + err.Error()},
			})
			continue
		}
		resp := srv.handle(ctx, req)
		if resp == nil {
			continue
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *mcpServer) handle(ctx context.Context, req mcpRequest) *mcpResponse {
	// Notifications omit id and must not receive a response.
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"
	switch req.Method {
	case "initialize":
		return &mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": mcpProtocolVersion,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "DiskKite",
					"version": s.disk.AppVersion(),
				},
				"instructions": "DiskKite MCP is strictly read-only. Use these tools to diagnose disk usage, file locks, ports, worktrees, and capacity drops. Never delete files automatically; direct the user to review and confirm any cleanup inside the DiskKite desktop app.",
			},
		}
	case "notifications/initialized", "notifications/cancelled":
		return nil
	case "ping":
		if isNotification {
			return nil
		}
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return &mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": mcpToolDefinitions()},
		}
	case "tools/call":
		var params mcpCallParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return &mcpResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &mcpError{Code: -32602, Message: "Invalid params: " + err.Error()},
			}
		}
		res := s.callTool(ctx, params.Name, params.Arguments)
		return &mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: res}
	default:
		if isNotification {
			return nil
		}
		return &mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &mcpError{Code: -32601, Message: "Method not found: " + req.Method},
		}
	}
}

func (s *mcpServer) callTool(ctx context.Context, name string, rawArgs json.RawMessage) mcpCallResult {
	var data any
	var err error

	parsePath := func() (string, error) {
		var args struct {
			Path string `json:"path"`
		}
		if len(rawArgs) > 0 {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return "", err
			}
		}
		p := strings.TrimSpace(args.Path)
		if p == "" {
			return "", errors.New("path is required")
		}
		if strings.HasPrefix(p, "~/") && s.disk.home != "" {
			p = filepath.Join(s.disk.home, p[2:])
		}
		return filepath.Abs(p)
	}

	parsePathMin := func(defaultMiB int) (string, int, []string, error) {
		var args struct {
			Path    string   `json:"path"`
			MinMiB  int      `json:"min_mib"`
			Exclude []string `json:"exclude"`
		}
		if len(rawArgs) > 0 {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return "", 0, nil, err
			}
		}
		p := strings.TrimSpace(args.Path)
		if p == "" {
			return "", 0, nil, errors.New("path is required")
		}
		if strings.HasPrefix(p, "~/") && s.disk.home != "" {
			p = filepath.Join(s.disk.home, p[2:])
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", 0, nil, err
		}
		minMiB := args.MinMiB
		if minMiB <= 0 {
			minMiB = defaultMiB
		}
		return abs, minMiB, args.Exclude, nil
	}

	switch name {
	case "disk_checkup":
		data, err = s.disk.SpaceCheckup(ctx)
	case "analyze_path":
		var p string
		p, err = parsePath()
		if err == nil {
			data, err = readOnly(ctx, p, s.disk.home)
		}
	case "find_large_files":
		var p string
		var minMiB int
		var excl []string
		p, minMiB, excl, err = parsePathMin(100)
		if err == nil {
			data, err = largeFiles(ctx, p, minMiB, excl...)
		}
	case "find_duplicates":
		var p string
		var minMiB int
		var excl []string
		p, minMiB, excl, err = parsePathMin(10)
		if err == nil {
			data, err = scan.Duplicates(ctx, p, minMiB, excl...)
		}
	case "inspect_file_locks":
		var p string
		p, err = parsePath()
		if err == nil {
			data, err = s.disk.InspectFileLocks(ctx, p)
		}
	case "list_ai_models":
		data, _, err = scanAIModels(s.disk.inspectionContext(ctx), s.disk.home)
	case "list_ports":
		data, err = new(portState).report(ctx, false)
	case "list_worktrees":
		var p string
		p, err = parsePath()
		if err == nil {
			data, err = scanWorktrees(ctx, p)
		}
	case "hidden_space":
		data, err = scanHiddenSpace(ctx, s.disk.home)
	case "space_history":
		var pts []SpacePoint
		pts, err = s.disk.SpaceHistory()
		if err == nil {
			data = map[string]any{
				"readOnly":   true,
				"count":      len(pts),
				"points":     pts,
				"latestDrop": LatestDropAttribution(pts),
			}
		}
	case "system_health":
		data, err = s.disk.SystemHealth(ctx)
	case "list_app_versions":
		data, err = s.disk.appVersions(ctx, false)
	default:
		return mcpCallResult{
			IsError: true,
			Content: []mcpContent{{Type: "text", Text: "Unknown tool: " + name}},
		}
	}

	if err != nil {
		return mcpCallResult{
			IsError: true,
			Content: []mcpContent{{Type: "text", Text: err.Error()}},
		}
	}
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return mcpCallResult{
			IsError: true,
			Content: []mcpContent{{Type: "text", Text: err.Error()}},
		}
	}
	return mcpCallResult{
		Content: []mcpContent{{Type: "text", Text: string(encoded)}},
	}
}

func mcpConfigSnippet() string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = "DiskKite"
	}
	doc := map[string]any{
		"mcpServers": map[string]any{
			"diskkite": map[string]any{
				"command": exe,
				"args":    []string{"--mcp"},
			},
		},
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return `{"mcpServers":{"diskkite":{"command":"DiskKite","args":["--mcp"]}}}`
	}
	return string(raw)
}
