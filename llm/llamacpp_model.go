package llm

type llamaCppChatRequest struct {
	Model           string                `json:"model"`
	Messages        []llamaCppMessage     `json:"messages"`
	Tools           []llamaCppTool        `json:"tools,omitempty"`
	MaxTokens       int                   `json:"max_tokens,omitempty"`
	ReasoningEffort string                `json:"reasoning_effort,omitempty"`
	Stream          bool                  `json:"stream"`
	StreamOptions   llamaCppStreamOptions `json:"stream_options"`
}

type llamaCppStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type llamaCppMessage struct {
	Role       string             `json:"role"`
	Content    string             `json:"content"`
	ToolCalls  []llamaCppToolCall `json:"tool_calls,omitempty"`
	ToolCallID string             `json:"tool_call_id,omitempty"`
}

type llamaCppToolCall struct {
	ID       string                   `json:"id"`
	Type     string                   `json:"type"`
	Function llamaCppToolCallFunction `json:"function"`
}

type llamaCppToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type llamaCppTool struct {
	Type     string               `json:"type"`
	Function llamaCppToolFunction `json:"function"`
}

type llamaCppToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type llamaCppStreamChunk struct {
	Choices []llamaCppStreamChoice `json:"choices"`
	Usage   *llamaCppUsage         `json:"usage"`
	Error   *llamaCppError         `json:"error"`
}

type llamaCppStreamChoice struct {
	Delta        llamaCppStreamDelta `json:"delta"`
	FinishReason string              `json:"finish_reason"`
}

type llamaCppStreamDelta struct {
	Content   string                   `json:"content"`
	ToolCalls []llamaCppStreamToolCall `json:"tool_calls"`
}

type llamaCppStreamToolCall struct {
	Index    int                      `json:"index"`
	ID       string                   `json:"id"`
	Function llamaCppToolCallFunction `json:"function"`
}

type llamaCppUsage struct {
	PromptTokens        int                         `json:"prompt_tokens"`
	CompletionTokens    int                         `json:"completion_tokens"`
	TotalTokens         int                         `json:"total_tokens"`
	PromptTokensDetails llamaCppPromptTokensDetails `json:"prompt_tokens_details"`
}

type llamaCppPromptTokensDetails struct {
	CachedTokens int `json:"cached_tokens"`
}

type llamaCppError struct {
	Message string `json:"message"`
}

type llamaCppPropsResponse struct {
	DefaultGenerationSettings llamaCppGenerationSettings `json:"default_generation_settings"`
	ChatTemplate              string                     `json:"chat_template"`
	ChatTemplateCaps          llamaCppChatTemplateCaps   `json:"chat_template_caps"`
	Modalities                llamaCppModalities         `json:"modalities"`
}

type llamaCppChatTemplateCaps struct {
	SupportsTools         bool     `json:"supports_tools"`
	ReasoningEffortLevels []string `json:"reasoning_effort_levels"`
}

type llamaCppModalities struct {
	Vision bool `json:"vision"`
}

type llamaCppGenerationSettings struct {
	ContextSize int `json:"n_ctx"`
}
