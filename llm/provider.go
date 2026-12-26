package llm

import "context"

// Provider identifies a supported LLM backend.
type Provider string

const (
	// ProviderOpenRouter selects the OpenRouter backend (https://openrouter.ai).
	ProviderOpenRouter Provider = "openrouter"
	// ProviderOllama selects an Ollama server, local or remote (https://ollama.com).
	ProviderOllama Provider = "ollama"
	// ProviderAnthropic selects the Anthropic backend
	// (https://www.anthropic.com). It works only with models that support
	// adaptive thinking. [LLM.Chat] fails with older ones, such as Claude Haiku
	// 4.5 and Claude Opus 4.5.
	ProviderAnthropic Provider = "anthropic"
	// ProviderLlamaCpp selects a running llama.cpp server
	// (https://github.com/ggml-org/llama.cpp).
	ProviderLlamaCpp Provider = "llamacpp"
)

type llmProvider interface {
	chat(ctx context.Context, model string, effort Effort, messages []Message, tools []Tool) (*AssistantMessage, error)
	modelInfo(ctx context.Context, model string) (*ModelInfo, error)
}

func newProvider(cfg Config) (llmProvider, error) {
	switch cfg.Provider {
	case ProviderOpenRouter:
		return newOpenRouter(cfg)
	case ProviderOllama:
		return newOllama(cfg), nil
	case ProviderAnthropic:
		return newAnthropic(cfg)
	case ProviderLlamaCpp:
		return newLlamaCpp(cfg), nil
	default:
		return nil, ErrUnsupportedProvider
	}
}
