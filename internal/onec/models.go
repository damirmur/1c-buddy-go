package onec

import "time"

// ConversationRequest is the body for POST /chat_api/v1/conversations/
type ConversationRequest struct {
	IsChat             bool              `json:"is_chat"`
	ProgrammingLang   string            `json:"programming_language"`
	SkillName         string            `json:"skill_name"`
	UILanguage        string            `json:"ui_language"`
	UserInstruct      map[string]any    `json:"user_instruct"`
}

// ConversationResponse is the create-conversation response.
type ConversationResponse struct {
	UUID string `json:"uuid"`
}

// MessageContentInner / Outer model the message body.
type MessageContentInner struct {
	Instruction string `json:"instruction"`
}

type MessageContentOuter struct {
	Content MessageContentInner `json:"content"`
	Tools   []map[string]any    `json:"tools"`
}

// MessageRequest is the body for POST .../messages (user turn).
type MessageRequest struct {
	Content    MessageContentOuter `json:"content"`
	ParentUUID *string             `json:"parent_uuid"`
	Role       string              `json:"role"`
}

// ContentDelta models the streaming delta payload.
type ContentDelta struct {
	Content          *string `json:"content"`
	ReasoningContent *string `json:"reasoning_content"`
	ToolCalls        any     `json:"tool_calls"`
}

// MessageChunk is a single SSE `data:` object from 1C.ai.
type MessageChunk struct {
	UUID       string         `json:"uuid"`
	Role       *string        `json:"role"`
	Content    map[string]any `json:"content"`
	ContentDelta *ContentDelta `json:"content_delta"`
	ParentUUID *string        `json:"parent_uuid"`
	Finished   bool           `json:"finished"`
	RenderInfo any            `json:"render_info"`
}

// ConversationSession is the in-memory per-conversation state.
type ConversationSession struct {
	ConversationID   string
	LastUsed         time.Time
	MessagesCount    int
	LastMessageUUID  string
}

// ToolCallItem describes a single tool call from content.tool_calls.
type ToolCallItem struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Function map[string]any `json:"function"`
}

// ToolResultItem is one element of the role=tool result payload.
type ToolResultItem struct {
	Status      string `json:"status"`
	ToolCallID  string `json:"tool_call_id"`
	Content     any    `json:"content"`
}

// ToolResultRequest is the body for POST .../messages (tool result turn).
type ToolResultRequest struct {
	Role       string           `json:"role"`
	ParentUUID string           `json:"parent_uuid"`
	Content    []ToolResultItem `json:"content"`
}

// ApiError represents an upstream failure.
type ApiError struct {
	Message    string
	StatusCode *int
	Data       map[string]any
}

func (e *ApiError) Error() string { return e.Message }

// NewApiError builds an ApiError with an optional status code.
func NewApiError(message string, statusCode *int) *ApiError {
	return &ApiError{Message: message, StatusCode: statusCode}
}
