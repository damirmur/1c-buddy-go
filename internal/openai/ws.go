package openai

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

var openaiWSUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// RoutesWS registers the WebSocket transport for the OpenAI-compatible API.
func (s *Server) RoutesWS(mux *http.ServeMux) {
	mux.HandleFunc("/v1/chat/completions/ws", s.handleChatCompletionsWS)
}

func (s *Server) handleChatCompletionsWS(w http.ResponseWriter, r *http.Request) {
	if !s.authGuard(r) {
		writeJSONStatus(w, 401, errorBody("Invalid or missing API key", "authentication_error", 401))
		return
	}
	conn, err := openaiWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var req chatCompletionRequest
		if err := json.Unmarshal(data, &req); err != nil {
			_ = conn.WriteJSON(wsEnvelope("error", map[string]any{"message": "invalid request body"}))
			return
		}
		instruction := s.extractInstruction(&req)
		if strings.TrimSpace(instruction) == "" {
			_ = conn.WriteJSON(wsEnvelope("error", map[string]any{"message": "messages must include at least one user message"}))
			return
		}
		model := req.Model
		if model == "" {
			model = s.settings.PublicModelID
		}
		convID := r.Header.Get("X-1C-Conversation-Id")
		if convID == "" {
			if md, ok := req.Metadata["conversation_id"].(string); ok {
				convID = md
			}
		}
		var cerr error
		if convID == "" {
			convID, cerr = s.client.GetOrCreateSession(true, "")
		} else {
			s.client.AddSession(convID)
		}
		if cerr != nil {
			_ = conn.WriteJSON(wsEnvelope("error", map[string]any{"message": cerr.Error()}))
			return
		}

		if req.Stream {
			serr := s.runStream(r.Context(), convID, instruction, model, func(obj map[string]any) {
				_ = conn.WriteJSON(wsEnvelope("chunk", obj))
			})
			if serr != nil {
				_ = conn.WriteJSON(wsEnvelope("error", map[string]any{"message": serr.Error()}))
			}
			_ = conn.WriteJSON(wsEnvelope("done", map[string]any{"conversation_id": convID}))
		} else {
			finalText, ferr := s.runNonStream(convID, instruction)
			if ferr != nil {
				_ = conn.WriteJSON(wsEnvelope("error", map[string]any{"message": ferr.Error()}))
				return
			}
			id := "chatcmpl-" + randHex()
			obj := map[string]any{
				"id":      id,
				"object":  "chat.completion",
				"created": time.Now().Unix(),
				"model":   model,
				"choices": []map[string]any{{
					"index": 0,
					"message": map[string]any{
						"role":    "assistant",
						"content": strings.TrimSpace(finalText),
					},
					"finish_reason": "stop",
				}},
				"usage": map[string]any{"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0},
			}
			_ = conn.WriteJSON(wsEnvelope("final", obj))
			_ = conn.WriteJSON(wsEnvelope("done", map[string]any{"conversation_id": convID}))
		}
	}
}

func wsEnvelope(t string, data any) map[string]any {
	return map[string]any{"type": t, "data": data}
}
