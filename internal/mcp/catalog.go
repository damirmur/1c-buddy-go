package mcp

// ToolDefinition is a static description of a public MCP tool.
type ToolDefinition struct {
	Name        string
	Description  string
	InputSchema  map[string]any
	Aliases      []string
}

func buildToolDefinitions() []ToolDefinition {
	minLen := 4
	maxLen := 100000
	sslDesc := "Версия Библиотеки Стандартных Подсистем (БСП)."
	configDesc := "Конфигурация 1С (например: Бухгалтерия предприятия, ERP, Управление торговлей)."

	projectContext := map[string]any{
		"ssl_version": map[string]any{
			"type": "string", "description": sslDesc,
		},
		"configuration": map[string]any{
			"type": "string", "description": configDesc,
		},
	}

	defs := []ToolDefinition{
		{
			Name: "ask_1c_ai",
			Description: "Задать общий вопрос по платформе 1С:Предприятие и получить ответ, " +
				"объяснение или практическую рекомендацию. Используй для общих вопросов " +
				"по функциональности платформы, подходам к разработке и типовым сценариям, " +
				"когда не нужен отдельный специализированный поиск по документации или ИТС.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"question": map[string]any{
						"type": "string",
						"description": "Вопрос или задача на русском языке. Старайся формулировать конкретно.",
						"minLength": minLen, "maxLength": maxLen,
					},
					"programming_language": map[string]any{
						"type": "string",
						"description": "Язык, если вопрос связан с кодом или синтаксисом.",
						"enum": []any{"", "BSL", "SQL", "JSON", "HTTP"}, "default": "",
					},
					"ssl_version": projectContext["ssl_version"],
					"configuration": projectContext["configuration"],
				},
				"required": []any{"question"},
			},
		},
		{
			Name: "explain_1c_syntax",
			Description: "Объяснить конкретный элемент синтаксиса, объект или тип платформы 1С " +
				"с примерами использования. Используй, когда нужно понять, как работает " +
				"конкретный метод, объект, коллекция или конструкция языка.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"syntax_element": map[string]any{
						"type": "string",
						"description": "Название элемента, который нужно объяснить, например HTTPЗапрос, ТаблицаЗначений или Запрос.",
						"minLength": minLen, "maxLength": maxLen,
					},
					"context": map[string]any{
						"type": "string", "default": "", "minLength": 0, "maxLength": maxLen,
						"description": "Дополнительный контекст использования, если он важен для ответа.",
					},
					"ssl_version": projectContext["ssl_version"],
					"configuration": projectContext["configuration"],
				},
				"required": []any{"syntax_element"},
			},
		},
		{
			Name: "check_1c_code",
			Description: "Проверить присланный BSL/1C код. Используй check_type='syntax' для " +
				"быстрой синтаксической проверки конкретного фрагмента и check_type='review' " +
				"для code review, поиска ошибок и замечаний по качеству кода. " +
				"Проверка syntax выполняется без глобального контекста, поэтому возможны " +
				"ложные срабатывания по необъявленным переменным и методам.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code": map[string]any{
						"type": "string",
						"description": "Проверяемый фрагмент кода 1С.",
						"minLength": minLen, "maxLength": maxLen,
					},
					"check_type": map[string]any{
						"type": "string",
						"description": "syntax — синтаксическая проверка; review — code review. Значения logic/performance сохранены для обратной совместимости и обрабатываются как review.",
						"enum": []any{"syntax", "review", "logic", "performance"}, "default": "syntax",
					},
					"extended": map[string]any{
						"type": "boolean",
						"description": "Только для syntax: включить обогащение стандартами 1С.", "default": false,
					},
				},
				"required": []any{"code"},
			},
		},
		{
			Name: "modify_1c_code",
			Description: "Изменить код 1С по явному заданию пользователя: исправить ошибку, " +
				"сделать рефакторинг или добавить функциональность. В instruction " +
				"опиши, какие изменения нужны и что ожидается на выходе. Если есть " +
				"исходный код, передай его в параметре code.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"instruction": map[string]any{
						"type": "string",
						"description": "Четкое описание задачи на русском языке: что нужно изменить и какой результат ожидается.",
						"minLength": minLen, "maxLength": maxLen,
					},
					"code": map[string]any{
						"type": "string", "default": "", "minLength": 0, "maxLength": maxLen,
						"description": "Исходный код 1С, который нужно изменить.",
					},
				},
				"required": []any{"instruction"},
			},
		},
		{
			Name: "search_1c_documentation",
			Description: "Поиск по документации платформы 1С:Предприятие. Используй, когда вопрос " +
				"касается функциональности самой платформы: объектов, методов, свойств, " +
				"синтаксиса и параметров, а также перед написанием кода, если нужна точная " +
				"документация по элементу платформы.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type": "string",
						"description": "Поисковый запрос для embedding-поиска. Для общих тем лучше писать 'Общая информация о ...' или 'Список всех ...'.",
						"minLength": minLen, "maxLength": maxLen,
					},
					"version": map[string]any{
						"type": "string", "default": "v8.5.1", "maxLength": maxLen,
						"description": "Версия документации платформы в формате v8.x.x или v8.x.x.x.",
					},
				},
				"required": []any{"query"},
			},
			Aliases: []string{"Search_1C_Documentation"},
		},
		{
			Name: "search_its",
			Description: "Поиск по базе знаний ИТС. Используй для стандартов и правил разработки " +
				"на 1С, методических материалов, практических примеров, вопросов по " +
				"конкретным конфигурациям и продуктам 1С, а также по EDT и Конфигуратору.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type": "string",
						"description": "Поисковый запрос для embedding-поиска по ИТС.",
						"minLength": minLen, "maxLength": maxLen,
					},
					"ssl_version": projectContext["ssl_version"],
					"configuration": projectContext["configuration"],
				},
				"required": []any{"query"},
			},
			Aliases: []string{"Search_ITS"},
		},
		{
			Name: "fetch_its",
			Description: "Получить содержимое документа, каталога или базы ИТС по id. Обычно " +
				"используется после search_its, когда уже найден нужный документ, либо " +
				"для исследования структуры ИТС с id='root'.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{
						"type": "string", "default": "root", "minLength": 1, "maxLength": maxLen,
						"description": "Идентификатор документа, каталога или базы ИТС: root, superior, v8std или строка вида its-...-hdoc/hdir.",
					},
				},
				"required": []any{},
			},
			Aliases: []string{"Fetch_ITS"},
		},
		{
			Name: "diff_1c_documentation_versions",
			Description: "Сравнить документацию платформы 1С между двумя версиями. Используй, " +
				"когда спрашивают об изменениях между версиями платформы.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"version_a": map[string]any{
						"type": "string", "minLength": 2, "maxLength": maxLen,
						"description": "Более ранняя версия в формате v8.3.27 или v8.3.27.189.",
					},
					"version_b": map[string]any{
						"type": "string", "minLength": 2, "maxLength": maxLen,
						"description": "Более поздняя версия в формате v8.3.27 или v8.3.27.189.",
					},
					"query": map[string]any{
						"type": "string", "default": "", "maxLength": maxLen,
						"description": "Необязательная предметная область сравнения, например 'HTTP соединение'.",
					},
				},
				"required": []any{"version_a", "version_b"},
			},
			Aliases: []string{"Diff_1C_Documentation_Versions"},
		},
	}
	return defs
}

func resolveToolName(name string) (string, bool) {
	for _, d := range buildToolDefinitions() {
		if d.Name == name {
			return d.Name, true
		}
		for _, a := range d.Aliases {
			if a == name {
				return d.Name, true
			}
		}
	}
	return "", false
}
