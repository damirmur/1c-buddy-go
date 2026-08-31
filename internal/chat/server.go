package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/roctup/1c-buddy/internal/config"
	"github.com/roctup/1c-buddy/internal/onec"
)

// StreamRequest is the JSON the browser sends over the WebSocket.
type StreamRequest struct {
	Message              string            `json:"message"`
	ConversationID       string            `json:"conversation_id"`
	CreateNewSession     bool              `json:"create_new_session"`
	ProgrammingLanguage  string            `json:"programming_language"`
	ParentUUID           string            `json:"parent_uuid"`
	WorkspaceInstructions string           `json:"workspace_instructions"`
	MCPConfig            *MCPConfig        `json:"mcp_config"`
	ActiveMCPMapping     *ActiveMCPMapping `json:"active_mcp_mapping"`
	ActiveMCPFindMapping *ActiveMCPMapping `json:"active_mcp_find_mapping"`
}

// ChatServer holds shared state for the chat UI.
type ChatServer struct {
	settings *config.Settings
	client   *onec.Client
	upgrader websocket.Upgrader
	version  string
}

func NewChatServer(s *config.Settings, client *onec.Client, version string) *ChatServer {
	return &ChatServer{
		settings: s,
		client:   client,
		version:  version,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

// Routes registers the chat HTTP routes on mux.
func (s *ChatServer) Routes(mux *http.ServeMux, staticFS http.FileSystem) {
	mux.HandleFunc("/chat", s.handleChatPage(staticFS))
	mux.Handle("/chat/static/", http.StripPrefix("/chat/static/", http.FileServer(staticFS)))
	mux.HandleFunc("/chat/api/config", s.handleConfig)
	mux.HandleFunc("/chat/api/mcp/list-tools", s.handleMCPListTools)
	mux.HandleFunc("/chat/ws", s.handleWS)
}

func (s *ChatServer) handleChatPage(staticFS http.FileSystem) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := staticFS.Open("index.html")
		if err != nil {
			http.Error(w, "index.html not found", http.StatusNotFound)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeContent(w, r, "index.html", time.Time{}, f)
	}
}

func (s *ChatServer) handleConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"app_version":                         s.version,
		"max_attached_files_size_kb":          s.settings.MaxAttachedFilesSizeKB,
		"custom_instructions_enabled":        s.settings.ChatCustomInstructionsEnabled,
		"custom_mcp_enabled":                  s.settings.ChatCustomMCPEnabled,
		"custom_instructions_max_length":     s.settings.ChatCustomInstructionsMaxLength,
		"custom_mcp_max_servers":             s.settings.ChatCustomMCPMaxServers,
		"custom_mcp_max_tools_per_server":    s.settings.ChatCustomMCPMaxToolsPerServer,
	})
}

type mcpListRequest struct {
	Servers []MCPServerConfig `json:"servers"`
}

func (s *ChatServer) handleMCPListTools(w http.ResponseWriter, r *http.Request) {
	if !s.settings.ChatCustomMCPEnabled {
		writeJSONStatus(w, 403, map[string]any{"error": "Custom MCP is disabled"})
		return
	}
	var req mcpListRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONStatus(w, 400, map[string]any{"error": "invalid body"})
		return
	}
	result := map[string]any{"servers": []any{}}
	ctx := r.Context()
	for _, server := range req.Servers {
		if len(result["servers"].([]any)) >= s.settings.ChatCustomMCPMaxServers {
			break
		}
		item := map[string]any{
			"id": server.ID, "name": server.Name, "url": server.URL,
			"enabled": server.Enabled, "tools": []any{}, "error": nil,
		}
		if !server.Enabled {
			result["servers"] = append(result["servers"].([]any), item)
			continue
		}
		tools, err := onec.ListMCPTools(ctx, server.URL)
		if err != nil {
			item["error"] = err.Error()
		} else {
			for _, t := range tools {
				if len(item["tools"].([]any)) >= s.settings.ChatCustomMCPMaxToolsPerServer {
					break
				}
				name, _ := t["name"].(string)
				if name == "" {
					continue
				}
				desc, _ := t["description"].(string)
				schema, _ := t["inputSchema"].(map[string]any)
				if schema == nil {
					schema = map[string]any{"type": "object", "properties": map[string]any{}}
				}
				item["tools"] = append(item["tools"].([]any), map[string]any{
					"name": name, "description": desc, "inputSchema": schema,
					"parameters": schema,
				})
			}
		}
		result["servers"] = append(result["servers"].([]any), item)
	}
	writeJSON(w, result)
}

func (s *ChatServer) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	_, msg, err := conn.ReadMessage()
	if err != nil {
		return
	}
	var req StreamRequest
	if err := json.Unmarshal(msg, &req); err != nil {
		sendWS(conn, "error", map[string]any{"message": "invalid request"})
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				cancel()
				return
			}
		}
	}()

	convID := strings.TrimSpace(req.ConversationID)
	if req.CreateNewSession || convID == "" {
		id, err := s.client.GetOrCreateSession(true, req.ProgrammingLanguage)
		if err != nil {
			sendWS(conn, "error", map[string]any{"message": err.Error()})
			return
		}
		convID = id
	} else {
		if !s.client.SessionExists(convID) {
			s.client.AddSession(convID)
		}
	}
	sendWS(conn, "meta", map[string]any{"conversation_id": convID})

	prepared := prepareMessage(req.Message, s.settings)
	inputTokens := countTokens(prepared)

	extraTools, resolver := s.buildCustomization(ctx, &req)

	opts := onec.IterOptions{ExtraTools: extraTools, MCPResolver: resolver}

	prevRaw := ""
	for ev := range s.client.IterMessageStream(ctx, convID, prepared, parentUUIDOrNil(req.ParentUUID), opts) {
		if ev.Error != "" {
			sendWS(conn, "error", map[string]any{"message": ev.Error})
			sendWS(conn, "done", map[string]any{})
			return
		}
		if ev.ReasoningDelta != "" {
			sendWS(conn, "reasoning", map[string]any{"text": ev.ReasoningDelta})
		}
		if ev.Text != "" {
			delta := computeDelta(prevRaw, ev.Text)
			if delta != "" {
				sendWS(conn, "delta", map[string]any{"text": delta, "message_id": ev.MessageID})
			}
			prevRaw = ev.Text
		}
		if ev.ToolCall != nil {
			sendWS(conn, "tool_call", ev.ToolCall)
		}
		if ev.ToolResult != nil {
			sendWS(conn, "tool_result", ev.ToolResult)
		}
		if ev.ToolFollowup != nil {
			sendWS(conn, "tool_followup", ev.ToolFollowup)
		}
		if ev.Finished {
			outputTokens := countTokens(prevRaw)
			sendWS(conn, "tokens", map[string]any{
				"input_tokens":  inputTokens,
				"output_tokens": outputTokens,
				"total_tokens":  inputTokens + outputTokens,
			})
			sendWS(conn, "done", map[string]any{})
			return
		}
	}
	sendWS(conn, "done", map[string]any{})
}

func (s *ChatServer) buildCustomization(ctx context.Context, req *StreamRequest) ([]map[string]any, func(string) (*onec.MCPSnapshot, bool)) {
	extraTools := []map[string]any{}
	snapshots := map[string]*onec.MCPSnapshot{}

	if s.settings.ChatCustomInstructionsEnabled && strings.TrimSpace(req.WorkspaceInstructions) != "" {
		instr := req.WorkspaceInstructions
		if len(instr) > s.settings.ChatCustomInstructionsMaxLength {
			instr = instr[:s.settings.ChatCustomInstructionsMaxLength]
		}
		extraTools = append(extraTools, BuildInstructionCarrierTool(instr))
	}

	if s.settings.ChatCustomMCPEnabled && req.MCPConfig != nil {
		if snap := ResolveActiveMCPSnapshot(ctx, req.MCPConfig, req.ActiveMCPMapping, s.settings, mcpMappingToolName); snap != nil {
			snapshots[snap.UpstreamName] = snap
			extraTools = append(extraTools, BuildUpstreamMCPTool(snap))
		}
		if snap := ResolveActiveMCPSnapshot(ctx, req.MCPConfig, req.ActiveMCPFindMapping, s.settings, mcpFindMappingToolName); snap != nil {
			snapshots[snap.UpstreamName] = snap
			extraTools = append(extraTools, BuildUpstreamMCPTool(snap))
		}
	}

	resolver := func(toolName string) (*onec.MCPSnapshot, bool) {
		s, ok := snapshots[toolName]
		return s, ok
	}
	return extraTools, resolver
}

// --- helpers ---

func parentUUIDOrNil(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	s := v
	return &s
}

func computeDelta(prev, cur string) string {
	if prev == "" {
		return cur
	}
	if strings.HasPrefix(cur, prev) {
		return cur[len(prev):]
	}
	return cur
}

func prepareMessage(message string, s *config.Settings) string {
	maxLen := s.OnecAIInputMaxLength
	if len(message) <= maxLen {
		return message
	}
	notice := fmt.Sprintf("\n\n[TRUNCATED: Original message length was %d characters, truncated to %d characters]", len(message), maxLen)
	avail := maxLen - len(notice)
	if avail > 0 {
		return message[:avail] + notice
	}
	return message[:maxLen]
}

func countTokens(text string) int {
	// Rough heuristic approximation of tiktoken token count.
	return (len([]rune(text)) + 3) / 4
}

func sendWS(conn *websocket.Conn, msgType string, data any) {
	payload := map[string]any{"type": msgType}
	for k, v := range toMap(data) {
		payload[k] = v
	}
	_ = conn.WriteJSON(payload)
}

func toMap(data any) map[string]any {
	switch m := data.(type) {
	case map[string]any:
		return m
	default:
		b, _ := json.Marshal(data)
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		return out
	}
}

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

func writeJSONStatus(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
