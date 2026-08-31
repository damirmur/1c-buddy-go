package mcp

import (
	"fmt"
	"strings"
)

// ToolInputError is returned for invalid tool arguments (user-facing Russian text).
type ToolInputError struct {
	Message string
}

func (e *ToolInputError) Error() string { return e.Message }

// ToolNotFoundError is returned for an unknown tool name.
type ToolNotFoundError struct {
	ToolName string
}

func (e *ToolNotFoundError) Error() string { return e.ToolName }

var emptyRequiredMessages = map[string]string{
	"ask_1c_ai":                       "Ошибка: Вопрос не может быть пустым",
	"explain_1c_syntax":               "Ошибка: Элемент синтаксиса не может быть пустым",
	"check_1c_code":                   "Ошибка: Код для проверки не может быть пустым",
	"modify_1c_code":                  "Ошибка: instruction не может быть пустым",
	"search_1c_documentation":         "Ошибка: query не может быть пустым",
	"search_its":                     "Ошибка: query не может быть пустым",
	"diff_1c_documentation_versions":  "Ошибка: version_a и version_b обязательны",
}

func emptyRequiredMessage(tool, field string) string {
	if m, ok := emptyRequiredMessages[tool+"."+field]; ok {
		return m
	}
	if m, ok := emptyRequiredMessages[tool]; ok {
		return m
	}
	return fmt.Sprintf("Ошибка: %s не может быть пустым", field)
}

func typeMessage(field string, typ string) string {
	if typ == "boolean" {
		return fmt.Sprintf("Ошибка: %s должно быть логическим значением (true или false)", field)
	}
	return fmt.Sprintf("Ошибка: %s должно быть строкой", field)
}

func defaultFor(spec map[string]any) any {
	if d, ok := spec["default"]; ok {
		return d
	}
	if typ, _ := spec["type"].(string); typ == "string" {
		return ""
	}
	return false
}

func validateArguments(schema map[string]any, arguments map[string]any, tool string) (map[string]any, error) {
	properties, _ := schema["properties"].(map[string]any)
	required := []string{}
	if r, ok := schema["required"].([]any); ok {
		for _, x := range r {
			if s, ok := x.(string); ok {
				required = append(required, s)
			}
		}
	}
	reqSet := map[string]bool{}
	for _, f := range required {
		reqSet[f] = true
	}
	normalized := map[string]any{}

	for field, spec := range properties {
		specMap, _ := spec.(map[string]any)
		raw, present := arguments[field]
		if !present {
			if reqSet[field] {
				return nil, &ToolInputError{Message: emptyRequiredMessage(tool, field)}
			}
			normalized[field] = defaultFor(specMap)
			continue
		}
		if raw == nil {
			if reqSet[field] {
				return nil, &ToolInputError{Message: emptyRequiredMessage(tool, field)}
			}
			return nil, &ToolInputError{Message: typeMessage(field, strOr(specMap["type"], "string"))}
		}
		typ, _ := specMap["type"].(string)
		if typ == "boolean" {
			b, ok := raw.(bool)
			if !ok {
				return nil, &ToolInputError{Message: typeMessage(field, typ)}
			}
			normalized[field] = b
			continue
		}
		s, ok := raw.(string)
		if !ok {
			return nil, &ToolInputError{Message: typeMessage(field, typ)}
		}
		value := strings.TrimSpace(s)
		if value == "" {
			if reqSet[field] {
				return nil, &ToolInputError{Message: emptyRequiredMessage(tool, field)}
			}
			normalized[field] = defaultFor(specMap)
			continue
		}
		if enum, ok := specMap["enum"].([]any); ok {
			found := false
			for _, e := range enum {
				if es, ok := e.(string); ok && es == value {
					found = true
				}
			}
			if !found {
				allowed := ""
				for i, e := range enum {
					if i > 0 {
						allowed += ", "
					}
					allowed += "'" + fmt.Sprintf("%v", e) + "'"
				}
				return nil, &ToolInputError{Message: fmt.Sprintf("Ошибка: %s должно быть одним из: %s", field, allowed)}
			}
		}
		if mn, ok := specMap["minLength"].(float64); ok && float64(len([]rune(value))) < mn {
			return nil, &ToolInputError{Message: fmt.Sprintf("Ошибка: %s короче минимальной длины %d", field, int(mn))}
		}
		if mx, ok := specMap["maxLength"].(float64); ok && float64(len([]rune(value))) > mx {
			return nil, &ToolInputError{Message: fmt.Sprintf("Ошибка: %s длиннее максимальной длины %d", field, int(mx))}
		}
		normalized[field] = value
	}
	return normalized, nil
}
