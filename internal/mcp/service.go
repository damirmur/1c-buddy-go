package mcp

import (
	"strings"
)

// ToolExecutionResult is the output of a single tool run.
type ToolExecutionResult struct {
	Text                string
	Title               string
	ConversationID      string
	CanonicalToolName   string
}

// McpToolService runs public MCP tools against 1C.ai.
type McpToolService struct {
	client *McpUpstreamClient
}

func NewMcpToolService(client *McpUpstreamClient) *McpToolService {
	return &McpToolService{client: client}
}

func (s *McpToolService) Execute(toolName string, arguments map[string]any) (*ToolExecutionResult, error) {
	canonical, ok := resolveToolName(toolName)
	if !ok {
		return nil, &ToolNotFoundError{ToolName: toolName}
	}
	def := findDefinition(canonical)
	args, err := validateArguments(def.InputSchema, arguments, canonical)
	if err != nil {
		return nil, err
	}
	switch canonical {
	case "ask_1c_ai":
		return s.runAsk(args)
	case "explain_1c_syntax":
		return s.runExplain(args)
	case "check_1c_code":
		return s.runCheck(args)
	case "modify_1c_code":
		return s.runModify(args)
	case "search_1c_documentation":
		return s.runSearchDocumentation(args)
	case "search_its":
		return s.runSearchITS(args)
	case "fetch_its":
		return s.runFetchITS(args)
	case "diff_1c_documentation_versions":
		return s.runDiff(args)
	}
	return nil, &ToolNotFoundError{ToolName: toolName}
}

func (s *McpToolService) newConversation() (string, error) {
	return s.client.CreateConversation("")
}

func (s *McpToolService) useDirectMode() bool {
	return strings.EqualFold(strings.TrimSpace(s.client.settings.MCPToolCallMode), "direct")
}

func (s *McpToolService) defaultSSL() string {
	return strings.TrimSpace(s.client.settings.DefaultSSLVersion)
}

func (s *McpToolService) defaultConfig() string {
	return strings.TrimSpace(s.client.settings.Default1CConfiguration)
}

func (s *McpToolService) projectContext(args map[string]any) (config, ssl string) {
	config = strings.TrimSpace(strOr(args["configuration"], ""))
	if config == "" {
		config = s.defaultConfig()
	}
	ssl = strings.TrimSpace(strOr(args["ssl_version"], ""))
	if ssl == "" {
		ssl = s.defaultSSL()
	}
	return
}

func sanitize(t string) string { return t }

func (s *McpToolService) runAsk(args map[string]any) (*ToolExecutionResult, error) {
	question := args["question"].(string)
	config, ssl := s.projectContext(args)
	hint := buildContextHint(config, ssl)
	if hint != "" {
		question += "\n\n" + hint
	}
	convID, err := s.newConversation()
	if err != nil {
		return nil, err
	}
	var text string
	if s.useDirectMode() {
		res, err := s.client.CallTask(convID, question, "custom")
		if err != nil {
			return nil, err
		}
		text = sanitize(extractTaskText(res))
	} else {
		res, err := s.client.CallPrompt(convID, question)
		if err != nil {
			return nil, err
		}
		text = sanitize(extractStandardText(res))
	}
	return &ToolExecutionResult{Text: text, Title: "Ответ от 1С.ai", ConversationID: convID, CanonicalToolName: "ask_1c_ai"}, nil
}

func (s *McpToolService) runExplain(args map[string]any) (*ToolExecutionResult, error) {
	syntax := args["syntax_element"].(string)
	context := strOr(args["context"], "")
	config, ssl := s.projectContext(args)
	q := "Объясни синтаксис и использование: " + syntax
	if context != "" {
		q += " в контексте: " + context
	}
	hint := buildContextHint(config, ssl)
	if hint != "" {
		q += "\n\n" + hint
	}
	convID, err := s.newConversation()
	if err != nil {
		return nil, err
	}
	var text string
	if s.useDirectMode() {
		res, err := s.client.CallTask(convID, q, "explain")
		if err != nil {
			return nil, err
		}
		text = sanitize(extractTaskText(res))
	} else {
		res, err := s.client.CallPrompt(convID, q)
		if err != nil {
			return nil, err
		}
		text = sanitize(extractStandardText(res))
	}
	return &ToolExecutionResult{Text: text, Title: "Объяснение синтаксиса '" + syntax + "'", ConversationID: convID, CanonicalToolName: "explain_1c_syntax"}, nil
}

func (s *McpToolService) runCheck(args map[string]any) (*ToolExecutionResult, error) {
	code := args["code"].(string)
	checkType := strOr(args["check_type"], "syntax")
	extended, _ := args["extended"].(bool)
	normalized := checkType
	if normalized == "logic" || normalized == "performance" {
		normalized = "review"
	}
	convID, err := s.newConversation()
	if err != nil {
		return nil, err
	}
	var text, title string
	if s.useDirectMode() && normalized == "syntax" {
		res, err := s.client.CallExactTool(convID, "mcp__syntax-checker__validate", map[string]any{"code": code, "extended": extended})
		if err != nil {
			return nil, err
		}
		text = sanitize(extractToolText(res, true))
		title = "Проверка кода на синтаксис"
	} else if s.useDirectMode() {
		res, err := s.client.CallTask(convID, buildCheckReviewPrompt(code), "review")
		if err != nil {
			return nil, err
		}
		text = sanitize(extractTaskText(res))
		title = "Проверка кода review"
	} else {
		prompt := buildCheckSyntaxPrompt(code, extended)
		if normalized != "syntax" {
			prompt = buildCheckReviewPrompt(code)
		}
		res, err := s.client.CallPrompt(convID, prompt)
		if err != nil {
			return nil, err
		}
		text = sanitize(extractStandardText(res))
		title = "Проверка кода на синтаксис"
		if normalized != "syntax" {
			title = "Проверка кода review"
		}
	}
	return &ToolExecutionResult{Text: text, Title: title, ConversationID: convID, CanonicalToolName: "check_1c_code"}, nil
}

func (s *McpToolService) runModify(args map[string]any) (*ToolExecutionResult, error) {
	instruction := args["instruction"].(string)
	code := strOr(args["code"], "")
	convID, err := s.newConversation()
	if err != nil {
		return nil, err
	}
	prompt := buildModifyPrompt(instruction, code)
	var text string
	if s.useDirectMode() {
		res, err := s.client.CallTask(convID, prompt, "modify")
		if err != nil {
			return nil, err
		}
		text = sanitize(extractTaskText(res))
	} else {
		res, err := s.client.CallPrompt(convID, prompt)
		if err != nil {
			return nil, err
		}
		text = sanitize(extractStandardText(res))
	}
	return &ToolExecutionResult{Text: text, Title: "Изменение кода", ConversationID: convID, CanonicalToolName: "modify_1c_code"}, nil
}

func (s *McpToolService) runSearchDocumentation(args map[string]any) (*ToolExecutionResult, error) {
	query := args["query"].(string)
	version := strOr(args["version"], "v8.5.1")
	convID, err := s.newConversation()
	if err != nil {
		return nil, err
	}
	var text string
	if s.useDirectMode() {
		res, err := s.client.CallExactTool(convID, "mcp__knowledge-hub__Search_Documentation", map[string]any{"query": query, "version": version})
		if err != nil {
			return nil, err
		}
		text = sanitize(extractToolText(res, true))
	} else {
		res, err := s.client.CallPrompt(convID, buildSearchDocumentationPrompt(query, version))
		if err != nil {
			return nil, err
		}
		text = sanitize(extractStandardText(res))
	}
	return &ToolExecutionResult{Text: text, Title: "", ConversationID: convID, CanonicalToolName: "search_1c_documentation"}, nil
}

func (s *McpToolService) runSearchITS(args map[string]any) (*ToolExecutionResult, error) {
	query := args["query"].(string)
	config, ssl := s.projectContext(args)
	convID, err := s.newConversation()
	if err != nil {
		return nil, err
	}
	var text string
	if s.useDirectMode() {
		prefix := buildContextPrefix(config, ssl)
		searchQuery := query
		if prefix != "" {
			searchQuery = prefix + " " + query
		}
		res, err := s.client.CallExactTool(convID, "mcp__knowledge-hub__Search_ITS", map[string]any{"query": searchQuery})
		if err != nil {
			return nil, err
		}
		text = sanitize(extractToolText(res, true))
	} else {
		hint := buildContextHint(config, ssl)
		res, err := s.client.CallPrompt(convID, buildSearchITSPrompt(query, hint))
		if err != nil {
			return nil, err
		}
		text = sanitize(extractStandardText(res))
	}
	return &ToolExecutionResult{Text: text, Title: "", ConversationID: convID, CanonicalToolName: "search_its"}, nil
}

func (s *McpToolService) runFetchITS(args map[string]any) (*ToolExecutionResult, error) {
	itemID := strOr(args["id"], "root")
	convID, err := s.newConversation()
	if err != nil {
		return nil, err
	}
	var text string
	if s.useDirectMode() {
		res, err := s.client.CallExactTool(convID, "mcp__knowledge-hub__Fetch_ITS", map[string]any{"id": itemID})
		if err != nil {
			return nil, err
		}
		text = sanitize(extractToolText(res, true))
	} else {
		res, err := s.client.CallPrompt(convID, buildFetchITSPrompt(itemID))
		if err != nil {
			return nil, err
		}
		text = sanitize(extractStandardText(res))
	}
	return &ToolExecutionResult{Text: text, Title: "", ConversationID: convID, CanonicalToolName: "fetch_its"}, nil
}

func (s *McpToolService) runDiff(args map[string]any) (*ToolExecutionResult, error) {
	versionA := args["version_a"].(string)
	versionB := args["version_b"].(string)
	query := strOr(args["query"], "")
	convID, err := s.newConversation()
	if err != nil {
		return nil, err
	}
	var text string
	if s.useDirectMode() {
		directArgs := map[string]any{"version_a": versionA, "version_b": versionB}
		if query != "" {
			directArgs["query"] = query
		}
		res, err := s.client.CallExactTool(convID, "mcp__knowledge-hub__Diff_Documentation_Versions", directArgs)
		if err != nil {
			return nil, err
		}
		text = sanitize(extractToolText(res, true))
	} else {
		res, err := s.client.CallPrompt(convID, buildDiffPrompt(versionA, versionB, query))
		if err != nil {
			return nil, err
		}
		text = sanitize(extractStandardText(res))
	}
	return &ToolExecutionResult{Text: text, Title: "", ConversationID: convID, CanonicalToolName: "diff_1c_documentation_versions"}, nil
}

// --- extraction ---

func extractToolText(result map[string]any, includeDetails bool) string {
	full, _ := result["full_text"].(string)
	full = strings.TrimSpace(full)
	var blocks []string
	if tr, ok := result["tool_results"].([]map[string]any); ok {
		for _, item := range tr {
			md, _ := item["response_markdown"].(string)
			md = strings.TrimSpace(md)
			if md != "" && md != "✓ Инструмент выполнен" {
				blocks = append(blocks, md)
			}
			if includeDetails {
				if d, ok := item["response_details"].([]any); ok {
					for _, x := range d {
						if s := strings.TrimSpace(strOr(x, "")); s != "" {
							blocks = append(blocks, s)
						}
					}
				}
			}
		}
	}
	if full != "" {
		blocks = append(blocks, full)
	} else {
		if tfs, ok := result["tool_followups"].([]map[string]any); ok && len(tfs) > 0 {
			blocks = append(blocks, strings.TrimSpace(strOr(tfs[len(tfs)-1]["text"], "")))
		} else if ft := result["final_text"].(string); strings.TrimSpace(ft) != "" {
			blocks = append(blocks, strings.TrimSpace(ft))
		}
	}
	return strings.Join(blocks, "\n")
}

func extractStandardText(result map[string]any) string {
	full, _ := result["full_text"].(string)
	if strings.TrimSpace(full) != "" {
		return full
	}
	if ft := result["final_text"].(string); strings.TrimSpace(ft) != "" {
		return ft
	}
	if tfs, ok := result["tool_followups"].([]map[string]any); ok && len(tfs) > 0 {
		return strings.TrimSpace(strOr(tfs[len(tfs)-1]["text"], ""))
	}
	return ""
}

func extractTaskText(result map[string]any) string {
	ft, _ := result["final_text"].(string)
	if strings.TrimSpace(ft) != "" {
		return ft
	}
	if tfs, ok := result["tool_followups"].([]map[string]any); ok && len(tfs) > 0 {
		return strings.TrimSpace(strOr(tfs[len(tfs)-1]["text"], ""))
	}
	full, _ := result["full_text"].(string)
	return strings.TrimSpace(full)
}

// --- prompt builders ---

func buildContextHint(config, ssl string) string {
	var parts []string
	if config != "" {
		parts = append(parts, "конфигурация "+config)
	}
	if ssl != "" {
		parts = append(parts, "версия БСП "+ssl)
	}
	if len(parts) == 0 {
		return ""
	}
	return "Контекст проекта: " + strings.Join(parts, ", ") + "."
}

func buildContextPrefix(config, ssl string) string {
	var parts []string
	if config != "" {
		parts = append(parts, config)
	}
	if ssl != "" {
		parts = append(parts, "БСП "+ssl)
	}
	return strings.Join(parts, " ")
}

func buildCheckReviewPrompt(code string) string {
	return "Проведи code review этого кода 1С. Найди ошибки, нарушения стандартов, " +
		"риски и предложи исправленный вариант.\n\nКод:\n```bsl\n" + code + "\n```"
}

func buildModifyPrompt(instruction, code string) string {
	base := "Измени этот код 1С по заданию пользователя. Верни итоговый измененный код " +
		"и кратко перечисли, что именно было изменено.\n\n" + "Задание:\n" + strings.TrimSpace(instruction)
	tail := "\n\nОБЯЗАТЕЛЬНО выполни синтаксическую проверку измененного кода с помощью " +
		"инструмента mcp__syntax-checker__validate перед отправкой результата."
	if strings.TrimSpace(code) != "" {
		return base + "\n\nКод:\n```bsl\n" + code + "\n```" + tail
	}
	return base + tail
}

func buildCheckSyntaxPrompt(code string, extended bool) string {
	suffix := ""
	if extended {
		suffix = " Используй расширенную проверку со стандартами 1С."
	}
	return "Проверь этот код 1С на синтаксические ошибки перед отправкой пользователю." + suffix +
		"\n\nКод:\n```bsl\n" + code + "\n```"
}

func buildSearchDocumentationPrompt(query, version string) string {
	return "Найди информацию в документации платформы 1С:Предприятие. " +
		"Используй документацию версии " + version + ". " +
		"Верни краткий, но информативный ответ по найденным данным.\n\nЗапрос: " + query
}

func buildSearchITSPrompt(query, hint string) string {
	if hint != "" {
		hint = hint + "\n"
	}
	return "Выполни поиск в базе знаний ИТС по этому запросу. " +
		"Верни фактический результат и обязательно сохрани ссылки на источники.\n" +
		hint + "\nЗапрос: " + query
}

func buildFetchITSPrompt(itemID string) string {
	return "Получить содержимое документа, каталога или базы ИТС по идентификатору.\n\nid: " + itemID
}

func buildDiffPrompt(versionA, versionB, query string) string {
	scope := ""
	if query != "" {
		scope = "\nПредметная область: " + query
	}
	return "Сравни документацию платформы 1С между двумя версиями и верни различия.\n\n" +
		"Более ранняя версия: " + versionA + "\nБолее поздняя версия: " + versionB + scope
}

func findDefinition(name string) ToolDefinition {
	for _, d := range buildToolDefinitions() {
		if d.Name == name {
			return d
		}
	}
	return ToolDefinition{}
}
