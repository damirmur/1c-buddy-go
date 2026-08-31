package onec

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// CallExternalMCPTool performs initialize + tools/call against a private MCP
// server over Streamable HTTP and returns the text content.
func CallExternalMCPTool(ctx context.Context, serverURL, toolName string, args map[string]any) (string, error) {
	if !isPrivateMCPURL(serverURL) {
		return "", fmt.Errorf("MCP URL is not allowed. Only localhost/private addresses are permitted")
	}
	client := &http.Client{Timeout: 60 * time.Second}

	var sid string
	initReq := map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "1c-buddy-chat", "version": "1.0"},
		},
	}
	sid, initResp, err := mcpPost(ctx, client, serverURL, initReq, sid)
	if err != nil {
		return "", err
	}
	if initResp["error"] != nil {
		return "", fmt.Errorf("MCP initialize error: %v", initResp["error"])
	}
	callReq := map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{"name": toolName, "arguments": args},
	}
	_, callResp, err := mcpPost(ctx, client, serverURL, callReq, sid)
	if err != nil {
		return "", err
	}
	if callResp["error"] != nil {
		return "", fmt.Errorf("MCP tools/call error: %v", callResp["error"])
	}
	return mcpResultToText(callResp["result"]), nil
}

func mcpPost(ctx context.Context, client *http.Client, url string, payload map[string]any, sessionID string) (string, map[string]any, error) {
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2024-11-05")
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		txt, _ := io.ReadAll(resp.Body)
		return "", nil, fmt.Errorf("MCP HTTP %d: %s", resp.StatusCode, string(txt)[:min(1000, len(string(txt)))])
	}
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		sessionID = sid
	}
	data, _ := io.ReadAll(resp.Body)
	events := parseMCPSSE(string(data))
	if len(events) > 0 {
		if m, ok := events[len(events)-1].(map[string]any); ok {
			return sessionID, m, nil
		}
	}
	var generic map[string]any
	_ = json.Unmarshal(data, &generic)
	return sessionID, generic, nil
}

func parseMCPSSE(text string) []any {
	var events []any
	var block []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "data: ") {
			block = append(block, line[6:])
		} else if line == "" && len(block) > 0 {
			raw := strings.Join(block, "\n")
			block = nil
			var m any
			if err := json.Unmarshal([]byte(raw), &m); err == nil {
				events = append(events, m)
			}
		}
	}
	if len(block) > 0 {
		var m any
		if err := json.Unmarshal([]byte(strings.Join(block, "\n")), &m); err == nil {
			events = append(events, m)
		}
	}
	return events
}

func mcpResultToText(result any) string {
	m, ok := result.(map[string]any)
	if !ok {
		b, _ := json.Marshal(result)
		return string(b)
	}
	if content, ok := m["content"].([]any); ok {
		var parts []string
		for _, item := range content {
			if im, ok := item.(map[string]any); ok && im["type"] == "text" {
				if t, ok := im["text"].(string); ok {
					parts = append(parts, t)
				}
			} else {
				b, _ := json.Marshal(item)
				parts = append(parts, string(b))
			}
		}
		return strings.Join(parts, "\n")
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// ListMCPTools performs initialize + tools/list against a private MCP server.
func ListMCPTools(ctx context.Context, serverURL string) ([]map[string]any, error) {
	if !isPrivateMCPURL(serverURL) {
		return nil, fmt.Errorf("MCP URL is not allowed. Only localhost/private addresses are permitted")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	initReq := map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "1c-buddy-chat", "version": "1.0"},
		},
	}
	sid, initResp, err := mcpPost(ctx, client, serverURL, initReq, "")
	if err != nil {
		return nil, err
	}
	if initResp["error"] != nil {
		return nil, fmt.Errorf("MCP initialize error: %v", initResp["error"])
	}
	listReq := map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{},
	}
	_, listResp, err := mcpPost(ctx, client, serverURL, listReq, sid)
	if err != nil {
		return nil, err
	}
	if listResp["error"] != nil {
		return nil, fmt.Errorf("MCP tools/list error: %v", listResp["error"])
	}
	var tools []map[string]any
	if result, ok := listResp["result"].(map[string]any); ok {
		if raw, ok := result["tools"].([]any); ok {
			for _, t := range raw {
				if m, ok := t.(map[string]any); ok {
					tools = append(tools, m)
				}
			}
		}
	}
	return tools, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
