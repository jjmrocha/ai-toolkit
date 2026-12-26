package decision

import "context"

// Provider identifies a decision backend.
type Provider string

// ProviderOpenRouter selects the OpenRouter backend (https://openrouter.ai).
const ProviderOpenRouter Provider = "openrouter"

// ProviderOllama selects an Ollama server, local or remote
// (https://ollama.com). It ignores Config.APIKey.
const ProviderOllama Provider = "ollama"

// ProviderLlamaCpp selects a running llama.cpp server
// (https://github.com/ggml-org/llama.cpp). Set Config.APIKey only if the server
// was started with an API key.
const ProviderLlamaCpp Provider = "llamacpp"

type decisionProvider interface {
	ask(ctx context.Context, model string, req Request) (*Response, error)
}
