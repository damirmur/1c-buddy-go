package mcp

import (
	"encoding/json"
	"net/http"
)

// HTTPServer serves the MCP Streamable HTTP endpoint.
type HTTPServer struct {
	store  *sessionStore
	client *McpUpstreamClient
	svc    *McpToolService
}

func NewHTTPServer(client *McpUpstreamClient) *HTTPServer {
	return &HTTPServer{
		store:  newSessionStore(3600),
		client: client,
		svc:    NewMcpToolService(client),
	}
}

func (h *HTTPServer) Routes(mux *http.ServeMux) {
	mux.HandleFunc("/mcp", h.handleMCP)
}

func (h *HTTPServer) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeMCPJSON(w, http.StatusOK, map[string]any{
			"name":     serverName,
			"version":  version,
			"endpoint": "/mcp",
		})
		return
	}
	if r.Method != http.MethodPost {
		writeMCPJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeMCPJSON(w, 400, rpcError(nil, -32600, "Invalid JSON."))
		return
	}
	resp, newSession, isNotif := h.processMessage(payload, r.Header.Get("Mcp-Session-Id"))
	if isNotif {
		w.WriteHeader(202)
		return
	}
	if newSession != "" {
		w.Header().Set("Mcp-Session-Id", newSession)
	}
	writeMCPJSON(w, 200, resp)
}

// processMessage handles a single JSON-RPC payload, shared by the HTTP and
// WebSocket transports. currentSession is the active session id (from the
// Mcp-Session-Id header for HTTP, or the per-connection session for WS).
// It returns the JSON-RPC response (nil for notifications), the new session id
// (non-empty only right after initialize), and whether the message was a
// notification that requires no response.
func (h *HTTPServer) processMessage(payload map[string]any, currentSession string) (resp map[string]any, newSession string, isNotif bool) {
	method, _ := payload["method"].(string)
	hasID := payload["id"] != nil
	isNotif = method != "" && !hasID
	if (payload["result"] != nil || payload["error"] != nil) && method == "" {
		return nil, currentSession, true
	}
	if isNotif && method != "initialize" {
		return nil, currentSession, true
	}
	if method == "" {
		return rpcError(nil, -32600, "Unsupported JSON-RPC message type."), currentSession, false
	}

	var req JsonRpcRequest
	b, _ := json.Marshal(payload)
	_ = json.Unmarshal(b, &req)

	switch req.Method {
	case "initialize":
		sess := h.store.create()
		result := InitializeResult{
			ProtocolVersion: "2025-03-26",
			ServerInfo:      ServerInfo{Name: serverName, Version: version},
			Capabilities:    map[string]any{"tools": map[string]any{}},
		}
		rm, _ := marshal(result)
		return map[string]any{
			"jsonrpc": "2.0", "id": req.ID, "result": rm,
		}, sess.id, false
	case "initialized":
		return nil, currentSession, true
	case "tools/list":
		if h.store.get(currentSession) == nil {
			return rpcError(req.ID, -32000, "Unknown or expired session"), currentSession, false
		}
		defs := buildToolDefinitions()
		tools := []ToolDesc{}
		for _, d := range defs {
			tools = append(tools, ToolDesc{Name: d.Name, Description: d.Description, InputSchema: d.InputSchema})
		}
		res := ToolsListResult{Tools: tools}
		rm, _ := marshal(res)
		return map[string]any{
			"jsonrpc": "2.0", "id": req.ID, "result": rm,
		}, currentSession, false
	case "tools/call":
		if h.store.get(currentSession) == nil {
			return rpcError(req.ID, -32000, "Unknown or expired session"), currentSession, false
		}
		params, _ := req.Params["params"].(map[string]any)
		if params == nil {
			params = req.Params
		}
		name, _ := params["name"].(string)
		arguments, _ := params["arguments"].(map[string]any)
		if arguments == nil {
			arguments = map[string]any{}
		}
		result, err := h.svc.Execute(name, arguments)
		var r2 map[string]any
		if te, ok := err.(*ToolInputError); ok {
			r2 = map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"content": []map[string]any{{"type": "text", "text": te.Message}}},
			}
		} else if _, ok := err.(*ToolNotFoundError); ok {
			r2 = rpcError(req.ID, -32601, "Tool not found", map[string]any{"name": name})
		} else if ae, ok := err.(*ApiError); ok {
			data := map[string]any{"detail": ae.Message}
			if ae.StatusCode != 0 {
				data["upstream_status"] = ae.StatusCode
			}
			r2 = rpcError(req.ID, -32603, "Internal error", data)
		} else if err != nil {
			r2 = rpcError(req.ID, -32603, "Internal error", map[string]any{"detail": err.Error()})
		} else {
			header := ""
			if result.Title != "" {
				header = result.Title + ":\n\n"
			}
			text := header + result.Text + "\n\nСессия: -\nРазговор: " + result.ConversationID
			r2 = map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"content": []map[string]any{{"type": "text", "text": text}}},
			}
		}
		return r2, currentSession, false
	default:
		return rpcError(req.ID, -32601, "Method not found: "+req.Method), currentSession, false
	}
}

func (h *HTTPServer) requireSession(r *http.Request) error {
	sid := r.Header.Get("Mcp-Session-Id")
	if sid == "" {
		return errNoSession
	}
	if h.store.get(sid) == nil {
		return errNoSession
	}
	return nil
}

var errNoSession = &sessionError{}

type sessionError struct{}

func (e *sessionError) Error() string { return "no session" }

func rpcError(id any, code int, message string, data ...any) map[string]any {
	var d any
	if len(data) > 0 {
		d = data[0]
	}
	return map[string]any{
		"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": code, "message": message, "data": d},
	}
}

func writeMCPJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
