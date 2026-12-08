package llm

import (
	"context"
)

// LLM is a client for one provider. It holds no model or reasoning effort:
// each [ChatRequest] names its own. Create one with [New]. It is safe for
// concurrent use.
type LLM struct {
	provider llmProvider
}

// New creates an [LLM] for the provider named in cfg. It returns
// [ErrMissingProvider] when Config.Provider is empty and
// [ErrUnsupportedProvider] for an unknown provider, or the provider's own
// error, such as [ErrMissingAPIKey]. New sends no request.
func New(cfg Config) (*LLM, error) {
	if cfg.Provider == "" {
		return nil, ErrMissingProvider
	}

	provider, err := newProvider(cfg)
	if err != nil {
		return nil, err
	}

	return &LLM{provider: provider}, nil
}

// Chat sends request.Messages to request.Model, with request.Effort and
// request.Tools, and returns its reply. The reply's Model and Effort hold the
// values the request named, with an empty effort turned into [EffortOff]. It
// returns [ErrMissingModel] when request.Model is empty and [ErrInvalidEffort]
// for an unknown effort, without sending a request, or the provider's error.
func (l *LLM) Chat(ctx context.Context, request ChatRequest) (*AssistantMessage, error) {
	if request.Model == "" {
		return nil, ErrMissingModel
	}

	effort, err := request.Effort.validated()
	if err != nil {
		return nil, err
	}

	reply, err := l.provider.chat(ctx, request.Model, effort, request.Messages, request.Tools)
	if err != nil {
		return nil, err
	}

	reply.Model, reply.Effort = request.Model, effort

	return reply, nil
}

// ModelInfo asks the provider for the provider, id, context window and
// [Capabilities] of each model in models, and returns them keyed by model id.
// An empty models returns an empty map. It returns [ErrMissingModel] for an
// empty id, or the provider's error, such as [ErrModelNotFound] or
// [ErrMissingContextLength], which names the model. The map is then nil.
func (l *LLM) ModelInfo(ctx context.Context, models []string) (map[string]*ModelInfo, error) {
	infos := make(map[string]*ModelInfo, len(models))

	for _, model := range models {
		if model == "" {
			return nil, ErrMissingModel
		}

		info, err := l.provider.modelInfo(ctx, model)
		if err != nil {
			return nil, err
		}

		infos[model] = info
	}

	return infos, nil
}
