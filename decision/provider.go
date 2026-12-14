package decision

import "context"

// Provider identifies a decision backend.
type Provider string

// ProviderOpenRouter selects the OpenRouter backend (https://openrouter.ai).
const ProviderOpenRouter Provider = "openrouter"

// ProviderOllama selects a local Ollama server (https://ollama.com). It needs
// no API key: Config.APIKey is ignored.
const ProviderOllama Provider = "ollama"

// ProviderLlamaCpp selects a running llama.cpp server
// (https://github.com/ggml-org/llama.cpp). Config.APIKey is optional: set it for
// a server that was started with an API key.
const ProviderLlamaCpp Provider = "llamacpp"

type decisionProvider interface {
	ask(ctx context.Context, model string, req Request) (*Response, error)
}
