package llm

import (
	"context"
	"slices"
	"sync"
)

// LLM is a client for one model on one provider. Create one with [New]. It is
// safe for concurrent use.
type LLM struct {
	provider  llmProvider
	models    []string
	mu        sync.RWMutex
	effort    Effort
	modelInfo ModelInfo
}

// New creates an [LLM] for the provider named in cfg. It returns
// [ErrMissingProvider] or [ErrMissingModel] when those fields are empty,
// [ErrUnsupportedProvider] for an unknown provider, and [ErrInvalidEffort] for
// an unknown Config.Effort. An empty Config.Effort means [EffortOff]. New asks
// the provider for the model's info, using ctx, and returns the provider's
// error when that fails, such as [ErrModelNotFound] or
// [ErrMissingContextLength].
func New(ctx context.Context, cfg Config) (*LLM, error) {
	if cfg.Provider == "" {
		return nil, ErrMissingProvider
	}

	if cfg.Model == "" {
		return nil, ErrMissingModel
	}

	effort, err := cfg.Effort.validated()
	if err != nil {
		return nil, err
	}

	provider, err := newProvider(cfg)
	if err != nil {
		return nil, err
	}

	info, err := provider.modelInfo(ctx, cfg.Model)
	if err != nil {
		return nil, err
	}

	return &LLM{
		provider:  provider,
		models:    availableModels(cfg),
		effort:    effort,
		modelInfo: *info,
	}, nil
}

func availableModels(cfg Config) []string {
	if slices.Contains(cfg.Models, cfg.Model) {
		return slices.Clone(cfg.Models)
	}

	return append([]string{cfg.Model}, cfg.Models...)
}

// Chat sends messages to the model, offering it tools, and returns its reply.
func (l *LLM) Chat(ctx context.Context, messages []Message, tools []Tool) (*AssistantMessage, error) {
	l.mu.RLock()
	model, effort := l.modelInfo.Name, l.effort
	l.mu.RUnlock()

	return l.provider.chat(ctx, model, effort, messages, tools)
}

// ModelInfo returns the provider, id, context window and [Capabilities] of the
// model the client uses. [New] and [LLM.ChangeModel] fetch it, so ModelInfo sends no
// request. Each call returns a new copy.
func (l *LLM) ModelInfo() *ModelInfo {
	l.mu.RLock()
	defer l.mu.RUnlock()

	info := l.modelInfo

	return &info
}

// CurrentModel returns the model the client uses now.
func (l *LLM) CurrentModel() string {
	l.mu.RLock()
	defer l.mu.RUnlock()

	return l.modelInfo.Name
}

// AvailableModels returns the models the client can switch between:
// Config.Models plus Config.Model, which is always included.
func (l *LLM) AvailableModels() []string {
	return slices.Clone(l.models)
}

// ChangeModel switches the client to model, which must be in
// [LLM.AvailableModels]. It returns [ErrMissingModel] when model is empty and
// [ErrModelNotFound] when it is not available. It asks the provider for the new
// model's info, using ctx, and returns it. When that fails, it returns the
// provider's error and keeps the current model. Requests already in flight
// finish with the model they started with.
func (l *LLM) ChangeModel(ctx context.Context, model string) (*ModelInfo, error) {
	if model == "" {
		return nil, ErrMissingModel
	}

	if !slices.Contains(l.models, model) {
		return nil, ErrModelNotFound
	}

	info, err := l.provider.modelInfo(ctx, model)
	if err != nil {
		return nil, err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.modelInfo = *info

	return info, nil
}

// Effort returns the reasoning effort the client applies to requests.
func (l *LLM) Effort() Effort {
	l.mu.RLock()
	defer l.mu.RUnlock()

	return l.effort
}

// ChangeEffort sets the reasoning effort for later requests. An empty e means
// [EffortOff], as in [New]. It returns [ErrInvalidEffort], changing nothing,
// when e is not a known [Effort]. Requests already in flight finish with the
// effort they started with.
func (l *LLM) ChangeEffort(e Effort) error {
	effort, err := e.validated()
	if err != nil {
		return err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.effort = effort

	return nil
}
