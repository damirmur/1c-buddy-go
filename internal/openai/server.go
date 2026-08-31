package openai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/roctup/1c-buddy/internal/config"
	"github.com/roctup/1c-buddy/internal/onec"
)

// Server implements the OpenAI-compatible gateway.
type Server struct {
	settings *config.Settings
	client   *onec.Client
}

func NewServer(s *config.Settings, client *onec.Client) *Server {
	return &Server{settings: s, client: client}
}

func (s *Server) Routes(mux *http.ServeMux) {
	mux.HandleFunc("/v1/models", s.handleModels)
	mux.HandleFunc("/v1/chat/completions", s.handleChatCompletions)
}

func (s *Server) authGuard(r *http.Request) bool {
	key := s.settings.OpenAICompatAPIKey
	if key == "" {
		return false
	}
	if v := r.URL.Query().Get("api_key"); v == key {
		return true
	}
	auth := r.Header.Get("Authorization")
	parts := strings.Fields(auth)
	return len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") && parts[1] == key
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	if !s.authGuard(r) {
		writeJSONStatus(w, 401, errorBody("Invalid or missing API key", "authentication_error", 401))
		return
	}
	created := time.Now().Unix()
	writeJSON(w, map[string]any{
		"object": "list",
		"data": []map[string]any{{
			"id":       s.settings.PublicModelID,
			"object":   "model",
			"created":  created,
			"owned_by": "onec-ai",
		}},
	})
}

type chatCompletionRequest struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	} `json:"messages"`
	Stream  bool `json:"stream"`
	Metadata map[string]any `json:"metadata"`
}

func contentToText(c any) string {
	switch v := c.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					parts = append(parts, t)
				}
			} else if s, ok := item.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	}
	if s, ok := c.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", c)
}

func (s *Server) extractInstruction(req *chatCompletionRequest) string {
	var system, user []string
	for _, m := range req.Messages {
		text := strings.TrimSpace(contentToText(m.Content))
		if text == "" {
			continue
		}
		switch m.Role {
		case "system":
			system = append(system, text)
		case "user":
			user = append(user, text)
		}
	}
	userLast := ""
	if len(user) > 0 {
		userLast = user[len(user)-1]
	}
	preface := strings.Join(system, "\n\n")
	if preface != "" {
		return preface + "\n\n" + userLast
	}
	return userLast
}

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	if !s.authGuard(r) {
		writeJSONStatus(w, 401, errorBody("Invalid or missing API key", "authentication_error", 401))
		return
	}
	var req chatCompletionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONStatus(w, 400, errorBody("invalid request body", "invalid_request_error", 400))
		return
	}
	instruction := s.extractInstruction(&req)
	if strings.TrimSpace(instruction) == "" {
		writeJSONStatus(w, 400, errorBody("messages must include at least one user message", "invalid_request_error", 400))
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
	var err2 error
	if convID == "" {
		convID, err2 = s.client.GetOrCreateSession(true, "")
		if err2 != nil {
			writeJSONStatus(w, 502, errorBody(err2.Error(), "bad_gateway", 502))
			return
		}
	} else {
		s.client.AddSession(convID)
	}

	if req.Stream {
		s.streamCompletion(w, r, convID, instruction, model)
		return
	}
	s.nonStreamCompletion(w, convID, instruction, model)
}

func (s *Server) nonStreamCompletion(w http.ResponseWriter, convID, instruction, model string) {
	finalText, err := s.runNonStream(convID, instruction)
	if err != nil {
		writeJSONStatus(w, 502, errorBody(err.Error(), "bad_gateway", 502))
		return
	}
	id := "chatcmpl-" + randHex()
	writeJSON(w, map[string]any{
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
	})
}

func (s *Server) streamCompletion(w http.ResponseWriter, r *http.Request, convID, instruction, model string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONStatus(w, 500, errorBody("streaming unsupported", "internal_error", 500))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-1C-Conversation-Id", convID)

	err := s.runStream(r.Context(), convID, instruction, model, func(obj map[string]any) {
		b, _ := json.Marshal(obj)
		s.writeChunk(w, flusher, "data: "+string(b)+"\n\n")
	})
	if err != nil {
		b, _ := json.Marshal(chunkObjError(model))
		s.writeChunk(w, flusher, "data: "+string(b)+"\n\n")
	}
	s.writeDone(w, flusher)
}

// runNonStream collects the final assistant text for a non-streaming request.
func (s *Server) runNonStream(convID, instruction string) (string, error) {
	finalText := ""
	ctx := context.Background()
	for ev := range s.client.IterMessageStream(ctx, convID, instruction, nil, onec.IterOptions{}) {
		if ev.Error != "" {
			return "", fmt.Errorf("%s", ev.Error)
		}
		if ev.Text != "" {
			finalText = ev.Text
		}
	}
	return finalText, nil
}

// runStream streams OpenAI-style chunk objects via emit. It returns an error if
// the upstream stream fails; individual tool annotations are surfaced as chunks.
func (s *Server) runStream(ctx context.Context, convID, instruction, model string, emit func(obj map[string]any)) error {
	id := "chatcmpl-" + randHex()
	created := time.Now().Unix()
	emit(chunkObj(id, model, created, map[string]any{"role": "assistant"}, ""))

	for ev := range s.client.IterMessageStream(ctx, convID, instruction, nil, onec.IterOptions{}) {
		if ev.Error != "" {
			return fmt.Errorf("%s", ev.Error)
		}
		if ev.ToolCall != nil {
			emit(chunkObj(id, model, created, nil, formatToolCallAnnotation(ev.ToolCall)))
			continue
		}
		if ev.ToolResult != nil {
			emit(chunkObj(id, model, created, nil, formatToolResultAnnotation(ev.ToolResult)))
			continue
		}
		if ev.Text != "" {
			emit(chunkObj(id, model, created, nil, ev.Text))
		}
	}
	emit(finishChunkObj(id, model, created))
	return nil
}

func chunkObjError(model string) map[string]any {
	return map[string]any{
		"id":      "chatcmpl-" + randHex(),
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]any{{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
	}
}

// --- SSE helpers ---

func chunkObj(id, model string, created int64, role map[string]any, content string) map[string]any {
	delta := map[string]any{}
	if role != nil {
		delta["role"] = "assistant"
	}
	if content != "" {
		delta["content"] = content
	}
	return map[string]any{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": created,
		"model":   model,
		"choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": nil}},
	}
}

func finishChunkObj(id, model string, created int64) map[string]any {
	return map[string]any{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": created,
		"model":   model,
		"choices": []map[string]any{{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
	}
}

func chunk(id, model string, created int64, role map[string]any, content string) string {
	b, _ := json.Marshal(chunkObj(id, model, created, role, content))
	return "data: " + string(b) + "\n\n"
}

func finishChunk(id, model string, created int64) string {
	b, _ := json.Marshal(finishChunkObj(id, model, created))
	return "data: " + string(b) + "\n\n"
}

func (s *Server) writeChunk(w http.ResponseWriter, f http.Flusher, data string) {
	_, _ = w.Write([]byte(data))
	f.Flush()
}

func (s *Server) writeDone(w http.ResponseWriter, f http.Flusher) {
	_, _ = w.Write([]byte("data: [DONE]\n\n"))
	f.Flush()
}

func formatToolCallAnnotation(tc *onec.ToolCallEvent) string {
	return fmt.Sprintf("\n> 🔧 **%s**\n> %s\n\n", tc.ToolName, quoteMD(tc.RequestMarkdown))
}

func formatToolResultAnnotation(tr *onec.ToolResultEvent) string {
	lines := []string{fmt.Sprintf("> *%s*:", tr.ToolName)}
	if md := strings.TrimSpace(tr.ResponseMarkdown); md != "" {
		lines = append(lines, quoteMD(md))
	}
	for _, d := range tr.ResponseDetails {
		if s := fmt.Sprintf("%v", d); s != "" {
			lines = append(lines, "> "+s)
		}
	}
	return strings.Join(lines, "\n") + "\n\n"
}

func quoteMD(text string) string {
	if text == "" {
		return ""
	}
	var sb strings.Builder
	for _, line := range strings.Split(text, "\n") {
		sb.WriteString("> ")
		sb.WriteString(line)
		sb.WriteString("\n")
	}
	return sb.String()
}
