package llm

import "context"

// Provider identifies a supported LLM backend.
type Provider string

const (
	// ProviderOpenRouter selects the OpenRouter backend (https://openrouter.ai).
	ProviderOpenRouter Provider = "openrouter"
	// ProviderOllama selects an Ollama server, local or remote (https://ollama.com).
	ProviderOllama Provider = "ollama"
	// ProviderAnthropic selects the Anthropic backend (https://www.anthropic.com).
	ProviderAnthropic Provider = "anthropic"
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
	default:
		return nil, ErrUnsupportedProvider
	}
}
