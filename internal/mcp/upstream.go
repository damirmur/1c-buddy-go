package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/roctup/1c-buddy/internal/config"
)

// McpUpstreamClient is the MCP-only 1C.ai client.
type McpUpstreamClient struct {
	settings  *config.Settings
	baseURL   string
	http      *http.Client
	headers   http.Header
	lastUUID  map[string]string
}

func NewMcpUpstreamClient(s *config.Settings) *McpUpstreamClient {
	baseURL := strings.TrimRight(s.OnecAIBaseURL, "/")
	h := http.Header{}
	h.Set("Accept", "*/*")
	h.Set("Accept-Charset", "ISO-8859-1,utf-8;q=0.7,*;q=0.7")
	h.Set("Accept-Encoding", "gzip, inflate")
	h.Set("Accept-Language", "en-us;q=0.8,en;q=0.7")
	h.Set("Authorization", s.OnecAIToken)
	h.Set("Content-Type", "application/json")
	h.Set("Origin", s.OnecAIBaseURL)
	h.Set("Referer", baseURL+"/chat/")
	h.Set("Sec-Fetch-Dest", "empty")
	h.Set("Sec-Fetch-Mode", "cors")
	h.Set("Sec-Fetch-Site", "same-origin")
	h.Set("Session-Id", "")
	h.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/620.1 (KHTML, like Gecko) JavaFX/17 Version/18.4 Safari/620.1")
	tr := &http.Transport{}
	if !s.SSLVerify {
		tr.TLSClientConfig = tlsConfig
	}
	return &McpUpstreamClient{
		settings: s,
		baseURL:  baseURL,
		http:     &http.Client{Transport: tr, Timeout: 0},
		headers:  h,
		lastUUID: map[string]string{},
	}
}

func (c *McpUpstreamClient) CreateConversation(programmingLang string) (string, error) {
	body := map[string]any{
		"is_chat":             true,
		"programming_language": progOr(programmingLang, c.settings.OnecAIProgrammingLang),
		"skill_name":          c.settings.OnecAISkillName,
		"ui_language":         c.settings.OnecAIUILanguage,
		"user_instruct": map[string]any{
			"common_rules":    nil,
			"projects_rules":  map[string]any{},
			"workspace_rules": nil,
		},
	}
	b, _ := json.Marshal(body)
	url := c.baseURL + "/chat_api/v1/conversations/"
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, url, bytes.NewReader(b))
	req.Header = c.headers.Clone()
	req.Header.Set("Session-Id", "")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", &ApiError{Message: "Network error creating conversation: " + err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", &ApiError{Message: fmt.Sprintf("Conversation create error: %d", resp.StatusCode), StatusCode: resp.StatusCode}
	}
	var conv struct {
		UUID string `json:"uuid"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&conv); err != nil {
		return "", &ApiError{Message: "decode error: " + err.Error()}
	}
	c.lastUUID[conv.UUID] = ""
	return conv.UUID, nil
}

func (c *McpUpstreamClient) CallPrompt(convID, instruction string) (map[string]any, error) {
	result, err := c.collectStream(convID, messagePayload(instruction, nil))
	if err != nil {
		return nil, err
	}
	for {
		tcList, _ := result["tool_calls"].([]map[string]any)
		assistantUUID, _ := result["assistant_uuid"].(string)
		if len(tcList) == 0 || assistantUUID == "" {
			return result, nil
		}
		next := tcList[len(tcList)-1]
		nextResult, err := c.respondToToolCall(convID, assistantUUID, next)
		if err != nil {
			return result, nil
		}
		mergeResult(result, nextResult)
	}
}

func (c *McpUpstreamClient) CallTask(convID, instruction, skill string) (map[string]any, error) {
	result, err := c.CallPrompt(convID, instruction)
	if err != nil {
		return nil, err
	}
	if taskText := extractTaskResultText(result["tool_calls"]); taskText != "" {
		result["final_text"] = taskText
		if cur, ok := result["full_text"].(string); !ok || cur == "" {
			result["full_text"] = taskText
		}
		result["tool_calls"] = []map[string]any{}
	}
	return result, nil
}

func (c *McpUpstreamClient) CallExactTool(convID, toolName string, arguments map[string]any) (map[string]any, error) {
	parent := c.lastUUID[convID]
	if parent == "" {
		// bootstrap to obtain an assistant parent uuid
		boot, err := c.collectStream(convID, messagePayload("Ответь одним словом: Готово.", nil))
		if err != nil {
			return nil, err
		}
		parent, _ = boot["assistant_uuid"].(string)
		if parent == "" {
			return nil, &ApiError{Message: "Unable to obtain assistant parent UUID for MCP tool call"}
		}
		c.lastUUID[convID] = parent
	}

	postInstruction := exactToolPostInstruction(toolName)
	hidden := "Внутренняя инструкция.\n" +
		fmt.Sprintf("Нужно вернуть ровно один tool call для %s.\n", toolName) +
		"Не используй другие инструменты.\n" +
		"Сохрани все символы в аргументах без изменений.\n" +
		fmt.Sprintf("Используй ровно эти JSON-аргументы: %s\n", mustJSON(arguments)) +
		"Не отвечай обычным текстом до tool call.\n" + postInstruction

	res, err := c.collectStream(convID, messagePayload(hidden, &parent))
	if err != nil {
		return nil, err
	}
	tcList, _ := res["tool_calls"].([]map[string]any)
	if len(tcList) == 0 {
		return nil, &ApiError{Message: fmt.Sprintf("Unable to obtain upstream tool call for %s", toolName)}
	}
	first := tcList[0]
	fn, _ := first["function"].(map[string]any)
	if fn["name"] != toolName {
		return nil, &ApiError{Message: fmt.Sprintf("Unexpected upstream tool call for %s", toolName)}
	}
	tcID, _ := first["id"].(string)
	ack := map[string]any{
		"role": "tool",
		"parent_uuid": res["assistant_uuid"],
		"content": []map[string]any{{
			"status":       "accepted",
			"tool_call_id": tcID,
			"content":      nil,
		}},
	}
	return c.collectStream(convID, ack)
}

func (c *McpUpstreamClient) respondToToolCall(convID, assistantUUID string, toolCall map[string]any) (map[string]any, error) {
	tcID, _ := toolCall["id"].(string)
	ack := map[string]any{
		"role":        "tool",
		"parent_uuid": assistantUUID,
		"content": []map[string]any{{
			"status":       "accepted",
			"tool_call_id": tcID,
			"content":      nil,
		}},
	}
	return c.collectStream(convID, ack)
}

func (c *McpUpstreamClient) collectStream(convID string, payload map[string]any) (map[string]any, error) {
	result := map[string]any{
		"assistant_uuid": nil,
		"final_text":     "",
		"full_text":      "",
		"tool_calls":     []map[string]any{},
		"tool_results":   []map[string]any{},
		"tool_followups": []map[string]any{},
	}
	url := c.baseURL + "/chat_api/v1/conversations/" + convID + "/messages"
	b, _ := json.Marshal(payload)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, url, bytes.NewReader(b))
	req.Header = c.headers.Clone()
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &ApiError{Message: "Network error sending message: " + err.Error()}
	}
	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, &ApiError{Message: fmt.Sprintf("Message send error: %d %s", resp.StatusCode, string(body)), StatusCode: resp.StatusCode}
	}
	defer resp.Body.Close()

	accumulated := ""
	var lastToolCallID string
	var currentAssistantUUID string
	assistantSegments := []string{}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 1024*1024), 8*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimSpace(line[6:])
		if data == "" {
			continue
		}
		var chunk map[string]any
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		role, _ := chunk["role"].(string)
		finished, _ := chunk["finished"].(bool)

		if role == "tool" && finished {
			if list, ok := chunk["render_info"].([]any); ok {
				for _, ri := range list {
					m, ok := ri.(map[string]any)
					if !ok {
						continue
					}
					toolResults, _ := result["tool_results"].([]map[string]any)
					toolResults = append(toolResults, map[string]any{
						"tool_call_id":    m["tool_call_id"],
						"tool_name":       m["tool_name"],
						"response_markdown": m["response_markdown"],
						"response_details": extractDetails(m),
						"hide_after":       m["hide_after"],
					})
					result["tool_results"] = toolResults
				}
			}
			continue
		}

		var rawText string
		if content, ok := chunk["content"].(map[string]any); ok {
			if ct, ok := content["content"].(string); ok {
				rawText = ct
				accumulated = ct
			}
			if tc, ok := content["tool_calls"].([]any); ok && len(tc) > 0 {
				if list, _ := toToolCallList(tc); len(list) > 0 {
					result["tool_calls"] = list
					lastToolCallID = strOr(list[len(list)-1]["id"], lastToolCallID)
				}
			}
		} else if cd, ok := chunk["content_delta"].(map[string]any); ok {
			if ct, ok := cd["content"].(string); ok {
				rawText = ct
				accumulated += ct
			}
		}

		if rawText != "" {
			result["full_text"] = accumulated
		}
		if finished && role == "assistant" {
			uuid, _ := chunk["uuid"].(string)
			if uuid != "" {
				currentAssistantUUID = uuid
				c.lastUUID[convID] = uuid
			}
			result["assistant_uuid"] = currentAssistantUUID
			result["final_text"] = strings.TrimSpace(accumulated)
			if list := result["tool_calls"].([]map[string]any); len(list) > 0 {
				assistantSegments = append(assistantSegments, accumulated)
				accumulated = ""
			} else {
				result["full_text"] = accumulated
			}
		}
	}
	if cur, ok := result["full_text"].(string); ok && cur == "" {
		result["full_text"] = accumulated
	}
	if fa, ok := result["assistant_uuid"].(string); !ok || fa == "" {
		result["assistant_uuid"] = currentAssistantUUID
	}
	if lastToolCallID != "" {
		if ft, ok := result["full_text"].(string); ok && ft != "" && len(result["tool_results"].([]map[string]any)) > 0 {
			followups, _ := result["tool_followups"].([]map[string]any)
			followups = append(followups, map[string]any{"tool_call_id": lastToolCallID, "text": ft})
			result["tool_followups"] = followups
		}
	}
	return result, nil
}
