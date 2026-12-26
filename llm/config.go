package llm

// Config configures an [LLM]. The model and the reasoning effort are not part
// of it, because each [ChatRequest] names its own.
type Config struct {
	// Provider selects the LLM backend. Required.
	Provider Provider
	// BaseURL overrides the provider's default endpoint. Optional.
	BaseURL string
	// APIKey authenticates requests to the provider. Required for OpenRouter
	// and Anthropic. For llama.cpp, set it only if the server was started with
	// an API key. Ollama ignores it.
	APIKey string `json:"-"`
	// MaxTokens limits the tokens the model generates per reply. Zero means no
	// limit is sent, except to Anthropic, which requires one and gets 64000.
	MaxTokens int
}
