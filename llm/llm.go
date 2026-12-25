package llm

import (
	"context"
	"slices"

	"github.com/jjmrocha/go-algo/cache"
)

const modelInfoCapacity = 16

// LLM is a client for one provider. It holds no model or reasoning effort:
// each [ChatRequest] names its own. Create one with [New]. It is safe for
// concurrent use.
type LLM struct {
	provider  llmProvider
	modelInfo *cache.LRUProvider[string, ModelInfo]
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

// Chat sends request.Messages to request.Model, with request.Effort and
// request.Tools, and returns its reply. The reply's Model and Effort hold the
// values the request named, with an empty effort turned into [EffortOff]. It
// returns [ErrMissingModel] when request.Model is empty and [ErrInvalidEffort]
// for an unknown effort, without sending a request, or the provider's error.
//
// Chat retries a request up to 5 times when the provider limits the rate or
// answers with a server error. It fails when a reply takes more than 5 minutes to start, or
// stops sending data for 5 minutes. Use ctx to set a shorter limit.
//
// On [ProviderLlamaCpp] each call first asks the server for the model's
// details, to choose the reasoning level that matches the effort, so it can
// return the same errors as [LLM.ModelInfo].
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

// ModelInfo asks the provider for the provider, id, context window and
// [Capabilities] of model. Only an id not looked up before sends a request, and
// concurrent lookups of one id share it. It returns [ErrMissingModel] for an
// empty id, the provider's error, such as [ErrModelNotFound] or
// [ErrMissingContextLength], which names the model, or ctx's error when ctx ends
// first. Errors are not kept, so a later call asks again.
//
// On [ProviderLlamaCpp] the request makes the server load the model, which can
// take a while. A server started with one fixed model ignores the id and returns
// the details of that model.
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
