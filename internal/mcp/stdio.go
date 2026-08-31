package mcp

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"

	"github.com/roctup/1c-buddy/internal/config"
)

// RunStdio implements a minimal MCP stdio transport (line-delimited JSON-RPC)
// without external SDK dependencies.
func RunStdio(s *config.Settings) error {
	client := NewMcpUpstreamClient(s)
	svc := NewMcpToolService(client)

	reader := bufio.NewReader(os.Stdin)
	writer := bufio.NewWriter(os.Stdout)
	defer writer.Flush()

	initialized := false

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			writeStdio(writer, map[string]any{
				"jsonrpc": "2.0", "id": nil,
				"error": map[string]any{"code": -32700, "message": "Parse error"},
			})
			continue
		}
		method, _ := msg["method"].(string)
		id := msg["id"]
		params, _ := msg["params"].(map[string]any)
		if params == nil {
			params = map[string]any{}
		}

		switch method {
		case "initialize":
			initialized = true
			writeStdio(writer, map[string]any{
				"jsonrpc": "2.0", "id": id,
				"result": map[string]any{
					"protocolVersion": "2025-03-26",
					"serverInfo":      map[string]any{"name": serverName, "version": version},
					"capabilities":    map[string]any{"tools": map[string]any{}},
				},
			})
		case "initialized":
			// notification, no response
		case "tools/list":
			if !initialized {
				writeStdio(writer, rpcError(id, -32600, "Server not initialized"))
				continue
			}
			defs := buildToolDefinitions()
			tools := []map[string]any{}
			for _, d := range defs {
				tools = append(tools, map[string]any{
					"name":        d.Name,
					"description": d.Description,
					"inputSchema": d.InputSchema,
				})
			}
			writeStdio(writer, map[string]any{
				"jsonrpc": "2.0", "id": id,
				"result": map[string]any{"tools": tools},
			})
		case "tools/call":
			if !initialized {
				writeStdio(writer, rpcError(id, -32600, "Server not initialized"))
				continue
			}
			name, _ := params["name"].(string)
			arguments, _ := params["arguments"].(map[string]any)
			if arguments == nil {
				arguments = map[string]any{}
			}
			result, err := svc.Execute(name, arguments)
			if te, ok := err.(*ToolInputError); ok {
				writeStdio(writer, map[string]any{
					"jsonrpc": "2.0", "id": id,
					"result": map[string]any{"content": []map[string]any{{"type": "text", "text": te.Message}}, "isError": true},
				})
			} else if _, ok := err.(*ToolNotFoundError); ok {
				writeStdio(writer, rpcError(id, -32601, "Инструмент не найден: "+name))
			} else if ae, ok := err.(*ApiError); ok {
				writeStdio(writer, rpcError(id, -32603, describeAPIError(ae), map[string]any{"detail": ae.Message}))
			} else if err != nil {
				writeStdio(writer, rpcError(id, -32603, "Непредвиденная ошибка при обращении к 1C.ai"))
			} else {
				writeStdio(writer, map[string]any{
					"jsonrpc": "2.0", "id": id,
					"result": map[string]any{"content": []map[string]any{{"type": "text", "text": result.Text}}},
				})
			}
		default:
			if method != "" {
				writeStdio(writer, rpcError(id, -32601, "Method not found: "+method))
			}
		}
	}
}

func describeAPIError(e *ApiError) string {
	switch {
	case e.StatusCode == 401 || e.StatusCode == 403:
		return "Ошибка: 1C.ai отклонил запрос (нет доступа). Проверьте ONEC_AI_TOKEN и права доступа."
	case e.StatusCode == 429:
		return "Ошибка: превышен лимит запросов к 1C.ai. Повторите попытку позже."
	case e.StatusCode >= 500:
		return "Ошибка: сервис 1C.ai временно недоступен. Повторите попытку позже."
	case e.StatusCode == 0:
		return "Ошибка: сетевая ошибка при обращении к 1C.ai."
	default:
		return "Ошибка: 1C.ai вернул ошибку при обработке запроса."
	}
}

func writeStdio(w *bufio.Writer, msg map[string]any) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	_, _ = w.Write(append(b, '\n'))
	_ = w.Flush()
}
