package mcp

import (
	"crypto/tls"
	"encoding/json"
)

var tlsConfig = &tls.Config{InsecureSkipVerify: true}

// ApiError represents an upstream failure within the MCP layer.
type ApiError struct {
	Message    string
	StatusCode int
}

func (e *ApiError) Error() string { return e.Message }

func progOr(v, def string) string {
	if v != "" {
		return v
	}
	return def
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func strOr(v any, def string) string {
	if s, ok := v.(string); ok {
		return s
	}
	return def
}

func messagePayload(instruction string, parentUUID *string) map[string]any {
	tools := []map[string]any{{
		"name":        "NoCall",
		"description": "",
		"parameters":  map[string]any{"type": "object", "properties": map[string]any{}},
	}}
	return map[string]any{
		"content": map[string]any{
			"content": map[string]any{"instruction": instruction},
			"tools":   tools,
		},
		"parent_uuid": parentUUID,
		"role":        "user",
	}
}

func exactToolPostInstruction(toolName string) string {
	switch toolName {
	case "mcp__syntax-checker__validate":
		return "\nПосле результата инструмента ОБЯЗАТЕЛЬНО верни только итог проверки в простом тексте.\n" +
			"Не возвращай JSON, markdown-блоки, пояснения о своих действиях и служебные комментарии.\n" +
			"Если есть ошибки, перечисли их кратко списком.\n" +
			"Если ошибок нет, напиши: \"Синтаксических ошибок не найдено\".\n"
	case "mcp__knowledge-hub__Search_Documentation":
		return "\nПосле результата инструмента ОБЯЗАТЕЛЬНО верни обычным текстом содержательный ответ по найденной информации.\n" +
			"Сформулируй полезную сводку по теме пользовательского запроса на основе найденных результатов.\n"
	case "mcp__knowledge-hub__Search_ITS":
		return "\nПосле результата инструмента ОБЯЗАТЕЛЬНО верни обычным текстом содержательный развернутый ответ.\n" +
			"ОБЯЗАТЕЛЬНО укажи id вида its-*** ВСЕХ найденных документов.\n"
	case "mcp__knowledge-hub__Fetch_ITS":
		return "\nПосле результата инструмента ОБЯЗАТЕЛЬНО верни обычным текстом содержательный ПОДРОБНЫЙ развернутый ответ.\n"
	default:
		return ""
	}
}

func extractDetails(m map[string]any) any {
	if dm, ok := m["details"].(map[string]any); ok {
		if rd, ok := dm["response_details"]; ok {
			return rd
		}
	}
	return []any{}
}

func toToolCallList(raw []any) ([]map[string]any, bool) {
	out := []map[string]any{}
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out, len(out) > 0
}

func mergeResult(dst, src map[string]any) {
	if v, ok := src["assistant_uuid"].(string); ok && v != "" {
		dst["assistant_uuid"] = v
	}
	if v, ok := src["final_text"].(string); ok && v != "" {
		dst["final_text"] = v
	}
	if v, ok := src["full_text"].(string); ok && v != "" {
		dst["full_text"] = v
	}
	if tc, ok := src["tool_calls"].([]map[string]any); ok {
		dst["tool_calls"] = tc
	}
	if tr, ok := src["tool_results"].([]map[string]any); ok {
		existing, _ := dst["tool_results"].([]map[string]any)
		dst["tool_results"] = append(existing, tr...)
	}
	if tf, ok := src["tool_followups"].([]map[string]any); ok {
		existing, _ := dst["tool_followups"].([]map[string]any)
		dst["tool_followups"] = append(existing, tf...)
	}
}

func extractTaskResultText(toolCalls any) string {
	list, ok := toolCalls.([]map[string]any)
	if !ok {
		return ""
	}
	for _, tc := range list {
		fn, ok := tc["function"].(map[string]any)
		if !ok || fn["name"] != "TaskResult" {
			continue
		}
		var args map[string]any
		switch a := fn["arguments"].(type) {
		case string:
			_ = json.Unmarshal([]byte(a), &args)
		case map[string]any:
			args = a
		}
		if args != nil {
			if r, ok := args["result"].(string); ok && r != "" {
				return r
			}
		}
	}
	return ""
}
