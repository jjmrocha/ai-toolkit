package llm

import (
	"context"
	"slices"

	"github.com/jjmrocha/go-algo/cache"
)

const modelInfoCapacity = 16

// LLM is a client for one provider. Create one with [New]. One LLM serves every
// model of the provider, because each [ChatRequest] names its own model and
// effort. It is safe for concurrent use.
type LLM struct {
	provider  llmProvider
	modelInfo *cache.LRUProvider[string, ModelInfo]
}

// New creates an [LLM] for the provider named in cfg. It sends no request. It
// returns [ErrMissingProvider] when Config.Provider is empty,
// [ErrUnsupportedProvider] when the provider is unknown, and [ErrMissingAPIKey]
// when the provider needs an API key and Config.APIKey is empty.
func New(cfg Config) (*LLM, error) {
	if cfg.Provider == "" {
		return nil, ErrMissingProvider
	}

	provider, err := newProvider(cfg)
	if err != nil {
		return nil, err
	}

	return newLLM(provider)
}

func newLLM(provider llmProvider) (*LLM, error) {
	lookup := func(ctx context.Context, model string) (ModelInfo, error) {
		info, err := provider.modelInfo(context.WithoutCancel(ctx), model)
		if err != nil {
			return ModelInfo{}, err
		}

		return *info, nil
	}

	cache, err := cache.NewLRUWithProvider(lookup, cache.WithCapacity(modelInfoCapacity))
	if err != nil {
		return nil, err
	}

	return &LLM{provider: provider, modelInfo: cache}, nil
}

// Chat sends request to the model and returns the complete reply. It returns
// [ErrMissingModel] when request.Model is empty, [ErrInvalidEffort] when
// request.Effort is unknown, or the provider's error.
//
// Chat retries up to 5 times when the provider limits the rate or answers with
// a server error. It fails when the reply takes more than 5 minutes to start,
// or sends no data for 5 minutes. Use ctx to set a shorter limit.
//
// On [ProviderLlamaCpp], Chat first asks the server for the model's reasoning
// levels, so it returns [ErrModelNotFound] when the server does not have the
// model.
func (l *LLM) Chat(ctx context.Context, request ChatRequest) (*AssistantMessage, error) {
	if request.Model == "" {
		return nil, ErrMissingModel
	}

	effort, err := request.Effort.Normalize()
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

// ModelInfo returns the details of model. It asks the provider and remembers
// the answer for the 16 models used last. Errors are not remembered.
//
// It returns [ErrMissingModel] when model is empty, [ErrModelNotFound] when the
// provider does not offer the model, [ErrMissingContextLength] when the
// provider reports no context window, the provider's error, or the error of ctx
// when ctx ends first.
//
// On [ProviderLlamaCpp], the request makes the server load the model, which can
// take a while. A server started with one fixed model ignores the id and
// returns the details of that model.
func (l *LLM) ModelInfo(ctx context.Context, model string) (ModelInfo, error) {
	if model == "" {
		return ModelInfo{}, ErrMissingModel
	}

	info, err := l.modelInfo.GetWithContext(ctx, model)
	if err != nil {
		return ModelInfo{}, err
	}

	info.Capabilities.Efforts = slices.Clone(info.Capabilities.Efforts)

	return info, nil
}
