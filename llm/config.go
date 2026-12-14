package llm

// Config configures an [LLM]. Provider is required. APIKey is required for
// OpenRouter and Anthropic, not for Ollama or llama.cpp. The model and the
// reasoning effort are not part of it: each [ChatRequest] names its own.
type Config struct {
	// Provider selects the LLM backend. Required.
	Provider Provider
	// BaseURL overrides the provider's default endpoint. Optional.
	BaseURL string
	// APIKey authenticates requests to the provider. Required for OpenRouter and
	// Anthropic, and optional for llama.cpp: set it for a server that was started
	// with an API key. Unused by Ollama.
	APIKey string `json:"-"`
	// MaxTokens caps the tokens generated per response. When zero, OpenRouter,
	// Ollama and llama.cpp send no cap, and Anthropic, which requires one, uses its
	// own default.
	MaxTokens int
}
