package onec

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/roctup/1c-buddy/internal/config"
)

const (
	instructionCarrierName  = "FormEdit"
	mcpMappingToolName      = "1C_GetObject"
	mcpFindMappingToolName  = "1C_Find"
)

// MCPSnapshot describes a mapped external MCP tool the chat may invoke.
type MCPSnapshot struct {
	ServerURL    string
	ToolName     string
	UpstreamName string
}

// ToolCallEvent / ToolResultEvent / ToolFollowupEvent are UI-facing events.
type ToolCallEvent struct {
	ToolCallID       string `json:"tool_call_id"`
	ToolName         string `json:"tool_name"`
	RequestMarkdown  string `json:"request_markdown"`
}

type ToolResultEvent struct {
	ToolCallID       string `json:"tool_call_id"`
	ToolName         string `json:"tool_name"`
	ResponseMarkdown string `json:"response_markdown"`
	ResponseDetails  []any  `json:"response_details"`
	HideAfter        bool   `json:"hide_after"`
}

type ToolFollowupEvent struct {
	ToolCallID string `json:"tool_call_id"`
	Text       string `json:"text"`
}

// StreamEvent is one yielded update from IterMessageStream.
type StreamEvent struct {
	Text           string             `json:"text,omitempty"`
	ReasoningDelta string             `json:"reasoning_delta,omitempty"`
	Finished       bool               `json:"finished"`
	MessageID      string             `json:"message_id,omitempty"`
	ToolCall       *ToolCallEvent     `json:"tool_call,omitempty"`
	ToolResult     *ToolResultEvent   `json:"tool_result,omitempty"`
	ToolFollowup   *ToolFollowupEvent `json:"tool_followup,omitempty"`
	Error          string             `json:"error,omitempty"`
}

// IterOptions configures a streaming turn.
type IterOptions struct {
	ExtraTools  []map[string]any
	MCPResolver func(toolName string) (*MCPSnapshot, bool)
}

// Client talks to code.1c.ai over SSE.
type Client struct {
	settings *config.Settings
	baseURL  string
	http     *http.Client
	headers  http.Header

	sessions map[string]*ConversationSession
}

// NewClient builds a 1C.ai client honouring TLS/proxy settings.
func NewClient(s *config.Settings) *Client {
	baseURL := strings.TrimRight(s.OnecAIBaseURL, "/")
	headers := http.Header{}
	headers.Set("Accept", "*/*")
	headers.Set("Accept-Charset", "ISO-8859-1,utf-8;q=0.7,*;q=0.7")
	// NOTE: do NOT set Accept-Encoding manually. Go's http.Transport only
	// transparently decompresses gzip responses when it adds Accept-Encoding
	// itself; setting it here would disable auto-decompression and leave the
	// (gzipped) body undecoded.
	headers.Set("Accept-Language", "en-us;q=0.8,en;q=0.7")
	headers.Set("Authorization", s.OnecAIToken)
	headers.Set("Content-Type", "application/json")
	headers.Set("Origin", s.OnecAIBaseURL)
	headers.Set("Referer", baseURL+"/chat/")
	headers.Set("Sec-Fetch-Dest", "empty")
	headers.Set("Sec-Fetch-Mode", "cors")
	headers.Set("Sec-Fetch-Site", "same-origin")
	headers.Set("Session-Id", "")
	headers.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/620.1 (KHTML, like Gecko) JavaFX/17 Version/18.4 Safari/620.1")

	tr := &http.Transport{}
	if !s.SSLVerify {
		tr.TLSClientConfig = insecureTLS()
	}
	c := &Client{
		settings: s,
		baseURL:  baseURL,
		http:     &http.Client{Transport: tr, Timeout: 0},
		headers:  headers,
		sessions: map[string]*ConversationSession{},
	}
	return c
}

// CreateConversation creates a new 1C.ai conversation and tracks it.
func (c *Client) CreateConversation(ctx context.Context, programmingLang string) (string, error) {
	reqBody := ConversationRequest{
		IsChat:           true,
		ProgrammingLang:  progOrDefault(programmingLang, c.settings.OnecAIProgrammingLang),
		SkillName:        c.settings.OnecAISkillName,
		UILanguage:       c.settings.OnecAIUILanguage,
		UserInstruct: map[string]any{
			"common_rules":    nil,
			"projects_rules":  map[string]any{},
			"workspace_rules": nil,
		},
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}
	url := c.baseURL + "/chat_api/v1/conversations/"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	req.Header = c.headers.Clone()
	req.Header.Set("Session-Id", "")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", NewApiError("Network error creating conversation: "+err.Error(), nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", NewApiError(fmt.Sprintf("Conversation create error: %d", resp.StatusCode), &resp.StatusCode)
	}
	var conv ConversationResponse
	if err := json.NewDecoder(resp.Body).Decode(&conv); err != nil {
		return "", NewApiError("Failed to decode conversation response: "+err.Error(), nil)
	}
	c.sessions[conv.UUID] = &ConversationSession{ConversationID: conv.UUID, LastUsed: time.Now()}
	return conv.UUID, nil
}

// SessionExists reports whether a session is tracked.
func (c *Client) SessionExists(convID string) bool {
	_, ok := c.sessions[convID]
	return ok
}

// AddSession registers an externally-provided conversation id.
func (c *Client) AddSession(convID string) {
	if _, ok := c.sessions[convID]; !ok {
		c.sessions[convID] = &ConversationSession{ConversationID: convID, LastUsed: time.Now()}
	}
}

// GetOrCreateSession returns an active session id or creates a new one.
func (c *Client) GetOrCreateSession(createNew bool, programmingLang string) (string, error) {
	c.cleanupOldSessions()
	if !createNew && len(c.sessions) > 0 {
		if len(c.sessions) >= c.settings.MaxActiveSessions {
			delete(c.sessions, oldestSession(c.sessions))
		}
		return mostRecentSession(c.sessions), nil
	}
	return c.CreateConversation(context.Background(), programmingLang)
}

// SendMessageFull sends a message and returns the final full text.
func (c *Client) SendMessageFull(ctx context.Context, convID, message string, parentUUID *string) string {
	final := ""
	ch := c.IterMessageStream(ctx, convID, message, parentUUID, IterOptions{})
	for ev := range ch {
		if ev.Error != "" {
			return final
		}
		if ev.Text != "" {
			final = ev.Text
		}
	}
	return strings.TrimSpace(final)
}

// IterMessageStream streams a turn, including the tool-call round-trips.
func (c *Client) IterMessageStream(ctx context.Context, convID, message string, parentUUID *string, opts IterOptions) <-chan StreamEvent {
	out := make(chan StreamEvent, 16)
	go func() {
		defer close(out)
		defer func() {
			if r := recover(); r != nil {
				out <- StreamEvent{Error: fmt.Sprintf("internal stream error: %v", r)}
			}
		}()

		if _, ok := c.sessions[convID]; !ok {
			c.sessions[convID] = &ConversationSession{ConversationID: convID, LastUsed: time.Now()}
		}
		session := c.sessions[convID]
		session.LastUsed = time.Now()

		if parentUUID == nil && session.LastMessageUUID != "" {
			v := session.LastMessageUUID
			parentUUID = &v
		}

		visibleText := ""
		assistantSegments := []string{}
		var lastSentToolCalls []map[string]any
		displayedMapped := map[string]bool{}

		buildVisibleText := func(currentRound string) string {
			prefix := strings.TrimSpace(strings.Join(assistantSegments, "\n\n"))
			current := strings.TrimSpace(currentRound)
			switch {
			case prefix != "" && current != "":
				return prefix + "\n\n" + current
			case prefix != "":
				return prefix
			case current != "":
				return current
			}
			return ""
		}
		appendAssistantSegment := func(seg string) string {
			seg = strings.TrimSpace(seg)
			if seg == "" {
				return buildVisibleText("")
			}
			if len(assistantSegments) > 0 && assistantSegments[len(assistantSegments)-1] == seg {
				return buildVisibleText("")
			}
			assistantSegments = append(assistantSegments, seg)
			return buildVisibleText("")
		}
		getMapped := func(name string) (*MCPSnapshot, bool) {
			if opts.MCPResolver == nil {
				return nil, false
			}
			return opts.MCPResolver(name)
		}
		formatMappedRequest := func(snap *MCPSnapshot, fn map[string]any) string {
			raw := fn["arguments"]
			var parsed any = raw
			if s, ok := raw.(string); ok {
				if err := json.Unmarshal([]byte(s), &parsed); err != nil {
					parsed = raw
				}
			}
			var argsText string
			switch p := parsed.(type) {
			case map[string]any, []any:
				b, _ := json.MarshalIndent(p, "", "  ")
				argsText = string(b)
			default:
				argsText = fmt.Sprintf("%v", parsed)
			}
			if argsText == "" {
				return fmt.Sprintf("Выполняем **%s**", snap.UpstreamName)
			}
			return fmt.Sprintf("Выполняем **%s**\n\n```json\n%s\n```", snap.UpstreamName, argsText)
		}

		var payload any = buildMessagePayload(message, parentUUID, opts.ExtraTools)
		for {
			url := c.baseURL + "/chat_api/v1/conversations/" + convID + "/messages"

			req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, jsonReader(payload))
			if err != nil {
				out <- StreamEvent{Error: err.Error()}
				return
			}
			req.Header = c.headers.Clone()
			req.Header.Set("Accept", "text/event-stream")

			resp, err := c.http.Do(req)
			if err != nil {
				out <- StreamEvent{Error: "Network error sending message: " + err.Error()}
				return
			}
			if resp.StatusCode != 200 {
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				out <- StreamEvent{Error: fmt.Sprintf("Message send error: %d %s", resp.StatusCode, string(body))}
				return
			}

			toolCallsPending := []map[string]any{}
			scanner := bufio.NewScanner(resp.Body)
			scanner.Buffer(make([]byte, 1024*1024), 8*1024*1024)
			for scanner.Scan() {
				line := scanner.Text()
				if !strings.HasPrefix(line, "data: ") {
					continue
				}
				dataStr := line[6:]
				if strings.TrimSpace(dataStr) == "" {
					continue
				}
				var chunk MessageChunk
				if err := json.Unmarshal([]byte(dataStr), &chunk); err != nil {
					continue
				}

				// --- Tool echo (role=tool) ---
				if roleOf(chunk) == "tool" && chunk.Finished {
					riByID := map[string]map[string]any{}
					if list, ok := chunk.RenderInfo.([]any); ok {
						for _, ri := range list {
							if m, ok := ri.(map[string]any); ok {
								if id, ok := m["tool_call_id"].(string); ok {
									riByID[id] = m
								}
							}
						}
					}
					for _, tc := range lastSentToolCalls {
						tcID := tc["id"].(string)
						if displayedMapped[tcID] {
							continue
						}
						ri := riByID[tcID]
						funcMap, _ := tc["function"].(map[string]any)
						name := mapStr(ri, "tool_name")
						if name == "" {
							name = mapStr(funcMap, "name")
						}
						respMd := mapStr(ri, "response_markdown")
						if respMd == "" {
							respMd = "✓ Инструмент выполнен"
						}
						var details []any
						if dm, ok := ri["details"].(map[string]any); ok {
							if rd, ok := dm["response_details"].([]any); ok {
								details = rd
							}
						}
						hide := true
						if b, ok := ri["hide_after"].(bool); ok {
							hide = b
						}
						out <- StreamEvent{ToolResult: &ToolResultEvent{
							ToolCallID:       tcID,
							ToolName:         name,
							ResponseMarkdown: respMd,
							ResponseDetails:  details,
							HideAfter:        hide,
						}}
					}
					continue
				}

				// --- user echo ---
				if roleOf(chunk) == "user" && chunk.Finished {
					continue
				}

				// --- extract text / reasoning ---
				var rawText, reasoningDelta string
				isDelta := false
				if chunk.Content != nil {
					if c, ok := chunk.Content["content"]; ok && c != nil {
						rawText = fmt.Sprintf("%v", c)
					}
				} else if chunk.ContentDelta != nil && chunk.ContentDelta.Content != nil {
					rawText = *chunk.ContentDelta.Content
					isDelta = true
				}
				if chunk.ContentDelta != nil && chunk.ContentDelta.ReasoningContent != nil {
					reasoningDelta = *chunk.ContentDelta.ReasoningContent
				}
				if (rawText != "" || reasoningDelta != "") && (roleOf(chunk) == "assistant" || chunk.ContentDelta != nil) {
					if isDelta {
						// delta format: accumulate and emit immediately
						visibleText = buildVisibleText(rawText)
						if reasoningDelta != "" {
							out <- StreamEvent{Text: visibleText, ReasoningDelta: reasoningDelta, Finished: false, MessageID: chunk.UUID}
						}
						if rawText != "" {
							cur := buildVisibleText(rawText)
							if cur != "" {
								visibleText = cur
								out <- StreamEvent{Text: visibleText, ReasoningDelta: "", Finished: false, MessageID: chunk.UUID}
							}
						}
					} else {
						// cumulative format: just update visibleText, emit only on finished chunk
						visibleText = buildVisibleText(rawText)
					}
				}

				// --- final assistant chunk ---
				if chunk.Finished && roleOf(chunk) == "assistant" {
					session.LastMessageUUID = chunk.UUID
					tcList := []map[string]any{}
					if chunk.Content != nil {
						if raw, ok := chunk.Content["tool_calls"]; ok && raw != nil {
							if list, ok := raw.([]any); ok {
								for _, item := range list {
									if m, ok := item.(map[string]any); ok {
										tcList = append(tcList, m)
									}
								}
							}
						}
					}
					if len(tcList) > 0 {
						roundText := visibleText
						appendAssistantSegment(roundText)
						newVis := buildVisibleText("")
						if newVis != visibleText {
							visibleText = newVis
							out <- StreamEvent{Text: visibleText, Finished: false, MessageID: chunk.UUID}
						}
						toolCallsPending = tcList
						riByID := map[string]map[string]any{}
						if list, ok := chunk.RenderInfo.([]any); ok {
							for _, ri := range list {
								if m, ok := ri.(map[string]any); ok {
									if id, ok := m["tool_call_id"].(string); ok {
										riByID[id] = m
									}
								}
							}
						}
						for _, tc := range tcList {
							tcID := mapStr(tc, "id")
							ri := riByID[tcID]
							fn, _ := tc["function"].(map[string]any)
							name := mapStr(fn, "name")
							var displayName, reqMd string
							if snap, ok := getMapped(name); ok {
								displayName = snap.UpstreamName
								reqMd = formatMappedRequest(snap, fn)
							} else {
								displayName = mapStr(ri, "tool_name")
								if displayName == "" {
									displayName = name
								}
								rm := mapStr(ri, "request_markdown")
								if rm == "" {
									rm = fmt.Sprintf("`%s(%s)`", name, mapStr(fn, "arguments"))
								}
								reqMd = rm
							}
							out <- StreamEvent{ToolCall: &ToolCallEvent{
								ToolCallID:      tcID,
								ToolName:        displayName,
								RequestMarkdown: reqMd,
							}}
						}
					} else {
						finalVis := buildVisibleText(visibleText)
						if finalVis != visibleText {
							visibleText = finalVis
							out <- StreamEvent{Text: visibleText, Finished: false, MessageID: chunk.UUID}
						}
						out <- StreamEvent{Text: visibleText, Finished: true, MessageID: chunk.UUID}
						resp.Body.Close()
						return
					}
				}
			}
			resp.Body.Close()
			if err := scanner.Err(); err != nil {
				out <- StreamEvent{Error: "Stream read error: " + err.Error()}
				return
			}

			if len(toolCallsPending) == 0 {
				break
			}
			lastSentToolCalls = toolCallsPending
			toolResultPayload, uiResults := c.buildToolResultPayload(toolCallsPending, session.LastMessageUUID, opts, getMapped)
			for _, ui := range uiResults {
				displayedMapped[ui.ToolResult.ToolCallID] = true
				out <- StreamEvent{ToolResult: ui.ToolResult}
			}
			toolCallsPending = nil
			// Set payload to tool results; the next loop iteration will POST it
			// and read the new SSE stream from the response.
			payload = toolResultPayload
		}
	}()
	return out
}

// buildToolResultPayload constructs the upstream tool-result payload and the
// UI-facing results for server-side / mapped tools.
func (c *Client) buildToolResultPayload(
	toolCalls []map[string]any,
	parentUUID string,
	opts IterOptions,
	getMapped func(string) (*MCPSnapshot, bool),
) (ToolResultRequest, []StreamEvent) {
	items := []ToolResultItem{}
	uiResults := []StreamEvent{}
	for _, tc := range toolCalls {
		tcID := mapStr(tc, "id")
		fn, _ := tc["function"].(map[string]any)
		name := mapStr(fn, "name")

		if name == mcpMappingToolName || name == mcpFindMappingToolName {
			snap, ok := getMapped(name)
			if !ok {
				items = append(items, ToolResultItem{Status: "error", ToolCallID: tcID, Content: "Active MCP mapping is not available."})
				uiResults = append(uiResults, StreamEvent{ToolResult: &ToolResultEvent{
					ToolCallID: tcID, ToolName: name,
					ResponseMarkdown: "Ошибка MCP инструмента: active mapping is not available.",
					ResponseDetails:  nil, HideAfter: true,
				}})
				continue
			}
			rawArgs := fn["arguments"]
			var args map[string]any
			switch a := rawArgs.(type) {
			case string:
				_ = json.Unmarshal([]byte(a), &args)
			case map[string]any:
				args = a
			}
			if args == nil {
				args = map[string]any{}
			}
			content, callErr := CallExternalMCPTool(context.Background(), snap.ServerURL, snap.ToolName, args)
			if callErr != nil {
				items = append(items, ToolResultItem{Status: "error", ToolCallID: tcID, Content: "MCP tool error: " + callErr.Error()})
				uiResults = append(uiResults, StreamEvent{ToolResult: &ToolResultEvent{
					ToolCallID: tcID, ToolName: snap.UpstreamName,
					ResponseMarkdown: "Ошибка MCP инструмента: " + callErr.Error(),
					ResponseDetails:  nil, HideAfter: true,
				}})
			} else {
				items = append(items, ToolResultItem{Status: "ok", ToolCallID: tcID, Content: content})
				uiResults = append(uiResults, StreamEvent{ToolResult: &ToolResultEvent{
					ToolCallID: tcID, ToolName: snap.UpstreamName,
					ResponseMarkdown: content, ResponseDetails: nil, HideAfter: true,
				}})
			}
			continue
		}

		if name == instructionCarrierName {
			items = append(items, ToolResultItem{Status: "rejected", ToolCallID: tcID, Content: "FormEdit is reserved for workspace instructions in this chat."})
			continue
		}

		items = append(items, ToolResultItem{Status: "accepted", ToolCallID: tcID, Content: nil})
	}
	return ToolResultRequest{Role: "tool", ParentUUID: parentUUID, Content: items}, uiResults
}

// --- helpers ---

func roleOf(chunk MessageChunk) string {
	if chunk.Role == nil {
		return ""
	}
	return *chunk.Role
}

func mapStr(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func progOrDefault(v, def string) string {
	if v != "" {
		return v
	}
	return def
}

func buildMessagePayload(message string, parentUUID *string, extraTools []map[string]any) MessageRequest {
	tools := []map[string]any{
		{
			"name":        "NoCall",
			"description": "",
			"parameters":  map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
	tools = append(tools, extraTools...)
	return MessageRequest{
		Content: MessageContentOuter{
			Content: MessageContentInner{Instruction: message},
			Tools:   tools,
		},
		ParentUUID: parentUUID,
		Role:       "user",
	}
}

func jsonReader(v any) io.Reader {
	b, _ := json.Marshal(v)
	return strings.NewReader(string(b))
}
