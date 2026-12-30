package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPProtocolLifecycleAndTools(t *testing.T) {
	d := testDisk(t)
	tmpFile := filepath.Join(t.TempDir(), "probe.dat")
	if err := os.WriteFile(tmpFile, []byte("diskkite-mcp"), 0600); err != nil {
		t.Fatal(err)
	}

	reqs := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"inspect_file_locks","arguments":{"path":` + mustJSONString(t, tmpFile) + `}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"space_history","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"unknown_tool","arguments":{}}}`,
	}

	var out bytes.Buffer
	if err := runMCPServer(context.Background(), d, strings.NewReader(strings.Join(reqs, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	// 6 responses (notification produces no response).
	if len(lines) != 6 {
		t.Fatalf("got %d responses, want 6:\n%s", len(lines), out.String())
	}

	var initResp struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name string `json:"name"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatal(err)
	}
	if initResp.Result.ProtocolVersion != mcpProtocolVersion || initResp.Result.ServerInfo.Name != "DiskKite" {
		t.Fatalf("unexpected init response: %s", lines[0])
	}

	var listResp struct {
		Result struct {
			Tools []mcpToolDef `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Result.Tools) < 10 {
		t.Fatalf("expected >=10 tools, got %d", len(listResp.Result.Tools))
	}
	for _, tool := range listResp.Result.Tools {
		if !tool.Annotations.ReadOnlyHint || tool.Annotations.DestructiveHint {
			t.Fatalf("tool %s must be strictly read-only: %+v", tool.Name, tool.Annotations)
		}
	}

	var lockResp struct {
		Result mcpCallResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[3]), &lockResp); err != nil {
		t.Fatal(err)
	}
	if lockResp.Result.IsError || len(lockResp.Result.Content) != 1 || !strings.Contains(lockResp.Result.Content[0].Text, `"readOnly": true`) {
		t.Fatalf("unexpected inspect_file_locks result: %s", lines[3])
	}

	var unknownResp struct {
		Result mcpCallResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[5]), &unknownResp); err != nil {
		t.Fatal(err)
	}
	if !unknownResp.Result.IsError {
		t.Fatalf("unknown tool should return isError=true: %s", lines[5])
	}
}

func mustJSONString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
