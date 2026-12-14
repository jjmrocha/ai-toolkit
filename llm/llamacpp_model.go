package llm

type llamaCppChatRequest struct {
	Model           string                `json:"model"`
	Messages        []llamaCppMessage     `json:"messages"`
	MaxTokens       int                   `json:"max_tokens,omitempty"`
	ReasoningEffort string                `json:"reasoning_effort"`
	Stream          bool                  `json:"stream"`
	StreamOptions   llamaCppStreamOptions `json:"stream_options"`
}

type llamaCppStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type llamaCppMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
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
	Content string `json:"content"`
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
