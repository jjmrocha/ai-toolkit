package llm

type ollamaChatRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Tools    []ollamaTool    `json:"tools,omitempty"`
	Stream   bool            `json:"stream"`
	Options  *ollamaOptions  `json:"options,omitempty"`
	Think    any             `json:"think,omitempty"`
}

type ollamaOptions struct {
	NumPredict int `json:"num_predict,omitempty"`
}

type ollamaMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
	ToolName  string           `json:"tool_name,omitempty"`
}

type ollamaToolCall struct {
	Function ollamaToolCallFunction `json:"function"`
}

type ollamaToolCallFunction struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type ollamaTool struct {
	Type     string             `json:"type"`
	Function ollamaToolFunction `json:"function"`
}

type ollamaToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type ollamaChatResponse struct {
	Message               ollamaResponseMessage `json:"message"`
	Done                  bool                  `json:"done"`
	DoneReason            string                `json:"done_reason"`
	PromptEvalCount       int                   `json:"prompt_eval_count"`
	PromptEvalCachedCount int                   `json:"prompt_eval_cached_count"`
	EvalCount             int                   `json:"eval_count"`
	Error                 string                `json:"error,omitempty"`
}

type ollamaResponseMessage struct {
	Content   string           `json:"content"`
	ToolCalls []ollamaToolCall `json:"tool_calls"`
}

type ollamaShowRequest struct {
	Model string `json:"model"`
}

type ollamaShowResponse struct {
	ModelInfo            map[string]any     `json:"model_info"`
	ServingContextLength int                `json:"serving_context_length"`
	Capabilities         []string           `json:"capabilities"`
	Thinking             ollamaShowThinking `json:"thinking"`
	Error                string             `json:"error,omitempty"`
}

type ollamaShowThinking struct {
	Values []any `json:"values"`
}
