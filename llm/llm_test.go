package llm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	errorCases := []struct {
		name        string
		cfg         Config
		expectedErr error
	}{
		{
			name:        "missing provider",
			cfg:         Config{},
			expectedErr: ErrMissingProvider,
		},
		{
			name:        "unsupported provider",
			cfg:         Config{Provider: "bogus"},
			expectedErr: ErrUnsupportedProvider,
		},
		{
			name:        "provider construction error propagates",
			cfg:         Config{Provider: ProviderOpenRouter},
			expectedErr: ErrMissingAPIKey,
		},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result, err := New(tc.cfg)
			// then
			assert.Nil(t, result)
			assert.ErrorIs(t, err, tc.expectedErr)
		})
	}

	t.Run("creates a llama.cpp client without an API key", func(t *testing.T) {
		// when
		result, err := New(Config{Provider: ProviderLlamaCpp})
		// then
		require.NoError(t, err)
		assert.IsType(t, &llamaCpp{}, result.provider)
	})

	t.Run("sends no request to the provider", func(t *testing.T) {
		// given
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			requests++
		}))
		t.Cleanup(server.Close)
		cfg := Config{Provider: ProviderOllama, BaseURL: server.URL}
		// when
		result, err := New(cfg)
		// then
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Zero(t, requests)
	})
}

func TestLLMChat(t *testing.T) {
	t.Run("sends the request's model, effort, messages and tools to the provider", func(t *testing.T) {
		// given
		var (
			gotModel    string
			gotEffort   Effort
			gotMessages []Message
			gotTools    []Tool
		)
		messages := []Message{UserMessage{Content: "hi"}}
		tools := []Tool{{Name: "read"}}
		llm := &LLM{provider: fakeProvider{
			chatFunc: func(_ context.Context, model string, effort Effort, messages []Message, tools []Tool) (*AssistantMessage, error) {
				gotModel, gotEffort, gotMessages, gotTools = model, effort, messages, tools
				return &AssistantMessage{}, nil
			},
		}}
		// when
		_, err := llm.Chat(t.Context(), ChatRequest{Model: "m1", Effort: EffortMax, Messages: messages, Tools: tools})
		// then
		require.NoError(t, err)
		assert.Equal(t, "m1", gotModel)
		assert.Equal(t, EffortMax, gotEffort)
		assert.Equal(t, messages, gotMessages)
		assert.Equal(t, tools, gotTools)
	})

	t.Run("returns the reply with the model and effort the request named", func(t *testing.T) {
		// given
		expected := &AssistantMessage{Content: "hello", Model: "m1", Effort: EffortLow}
		llm := &LLM{provider: fakeProvider{
			chatFunc: func(context.Context, string, Effort, []Message, []Tool) (*AssistantMessage, error) {
				return &AssistantMessage{Content: "hello"}, nil
			},
		}}
		// when
		result, err := llm.Chat(t.Context(), ChatRequest{Model: "m1", Effort: EffortLow})
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
	})

	t.Run("treats an empty effort as EffortOff", func(t *testing.T) {
		// given
		var gotEffort Effort
		llm := &LLM{provider: fakeProvider{
			chatFunc: func(_ context.Context, _ string, effort Effort, _ []Message, _ []Tool) (*AssistantMessage, error) {
				gotEffort = effort
				return &AssistantMessage{}, nil
			},
		}}
		// when
		result, err := llm.Chat(t.Context(), ChatRequest{Model: "m1"})
		// then
		require.NoError(t, err)
		assert.Equal(t, EffortOff, gotEffort)
		assert.Equal(t, EffortOff, result.Effort)
	})

	errorCases := []struct {
		name        string
		request     ChatRequest
		expectedErr error
	}{
		{
			name:        "missing model",
			request:     ChatRequest{Effort: EffortLow},
			expectedErr: ErrMissingModel,
		},
		{
			name:        "unknown effort",
			request:     ChatRequest{Model: "m1", Effort: "ultra"},
			expectedErr: ErrInvalidEffort,
		},
	}

	for _, tc := range errorCases {
		t.Run(tc.name+" is rejected without a request", func(t *testing.T) {
			// given
			requests := 0
			llm := &LLM{provider: fakeProvider{
				chatFunc: func(context.Context, string, Effort, []Message, []Tool) (*AssistantMessage, error) {
					requests++
					return &AssistantMessage{}, nil
				},
			}}
			// when
			result, err := llm.Chat(t.Context(), tc.request)
			// then
			assert.Nil(t, result)
			assert.ErrorIs(t, err, tc.expectedErr)
			assert.Zero(t, requests)
		})
	}

	t.Run("propagates the provider error", func(t *testing.T) {
		// given
		expectedErr := errors.New("boom")
		llm := &LLM{provider: fakeProvider{
			chatFunc: func(context.Context, string, Effort, []Message, []Tool) (*AssistantMessage, error) {
				return nil, expectedErr
			},
		}}
		// when
		result, err := llm.Chat(t.Context(), ChatRequest{Model: "m1"})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, expectedErr)
	})
}

func TestLLMModelInfo(t *testing.T) {
	t.Run("returns the info the provider reports", func(t *testing.T) {
		// given
		expected := ModelInfo{Name: "m1", ContextSize: 2000, Capabilities: Capabilities{Tools: true}}
		llm := mustNewLLM(t, fakeProvider{
			modelInfoFunc: func(_ context.Context, model string) (*ModelInfo, error) {
				return &ModelInfo{Name: model, ContextSize: 2000, Capabilities: Capabilities{Tools: true}}, nil
			},
		})
		// when
		result, err := llm.ModelInfo(t.Context(), "m1")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
	})

	t.Run("reads the info from a real provider response", func(t *testing.T) {
		// given
		expected := ModelInfo{Provider: ProviderOllama, Name: "llama3.2", ContextSize: 8192, Capabilities: Capabilities{Efforts: []Effort{EffortOff}}}
		url := newModelInfoServer(t, `{"model_info":{"general.architecture":"llama","llama.context_length":8192}}`)
		llm, err := New(Config{Provider: ProviderOllama, BaseURL: url})
		require.NoError(t, err)
		// when
		result, err := llm.ModelInfo(t.Context(), "llama3.2")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
	})

	t.Run("returns ErrMissingModel for an empty id", func(t *testing.T) {
		// given
		llm := mustNewLLM(t, fakeProvider{
			modelInfoFunc: func(_ context.Context, model string) (*ModelInfo, error) {
				return &ModelInfo{Name: model}, nil
			},
		})
		// when
		result, err := llm.ModelInfo(t.Context(), "")
		// then
		assert.Empty(t, result)
		assert.ErrorIs(t, err, ErrMissingModel)
	})

	t.Run("returns the provider error when a lookup fails", func(t *testing.T) {
		// given
		url := newModelInfoServer(t, `{"data":[{"id":"openai/gpt-4o","context_length":128000}]}`)
		llm, err := New(Config{Provider: ProviderOpenRouter, APIKey: "sk-test", BaseURL: url})
		require.NoError(t, err)
		// when
		result, err := llm.ModelInfo(t.Context(), "unknown/model")
		// then
		assert.Empty(t, result)
		assert.ErrorIs(t, err, ErrModelNotFound)
		assert.ErrorContains(t, err, "unknown/model")
	})

	t.Run("sends no request for a model looked up before", func(t *testing.T) {
		// given
		var calls atomic.Int32
		llm := mustNewLLM(t, fakeProvider{
			modelInfoFunc: func(_ context.Context, model string) (*ModelInfo, error) {
				calls.Add(1)
				return &ModelInfo{Name: model, ContextSize: 1000}, nil
			},
		})
		_, err := llm.ModelInfo(t.Context(), "m1")
		require.NoError(t, err)
		expected := ModelInfo{Name: "m1", ContextSize: 1000}
		// when
		result, err := llm.ModelInfo(t.Context(), "m1")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
		assert.Equal(t, int32(1), calls.Load())
	})

	t.Run("keeps the cached efforts when a caller changes the returned ones", func(t *testing.T) {
		// given
		llm := mustNewLLM(t, fakeProvider{
			modelInfoFunc: func(_ context.Context, model string) (*ModelInfo, error) {
				return &ModelInfo{Name: model, ContextSize: 1000, Capabilities: Capabilities{Efforts: []Effort{EffortOff, EffortMax}}}, nil
			},
		})
		first, err := llm.ModelInfo(t.Context(), "m1")
		require.NoError(t, err)
		first.Capabilities.Efforts[0] = EffortLow
		expected := []Effort{EffortOff, EffortMax}
		// when
		result, err := llm.ModelInfo(t.Context(), "m1")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result.Capabilities.Efforts)
	})

	t.Run("asks the provider again after a failed lookup", func(t *testing.T) {
		// given
		var calls atomic.Int32
		llm := mustNewLLM(t, fakeProvider{
			modelInfoFunc: func(_ context.Context, model string) (*ModelInfo, error) {
				if calls.Add(1) == 1 {
					return nil, ErrModelNotFound
				}
				return &ModelInfo{Name: model}, nil
			},
		})
		_, err := llm.ModelInfo(t.Context(), "m1")
		require.ErrorIs(t, err, ErrModelNotFound)
		expected := ModelInfo{Name: "m1"}
		// when
		result, err := llm.ModelInfo(t.Context(), "m1")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
		assert.Equal(t, int32(2), calls.Load())
	})

	t.Run("shares one request between concurrent lookups of the same model", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// given
			var calls atomic.Int32
			release := make(chan struct{})
			llm := mustNewLLM(t, fakeProvider{
				modelInfoFunc: func(_ context.Context, model string) (*ModelInfo, error) {
					calls.Add(1)
					<-release
					return &ModelInfo{Name: model}, nil
				},
			})
			var wg sync.WaitGroup
			for range 2 {
				wg.Go(func() {
					_, err := llm.ModelInfo(t.Context(), "m1")
					assert.NoError(t, err)
				})
			}
			synctest.Wait()
			// when
			close(release)
			wg.Wait()
			// then
			assert.Equal(t, int32(1), calls.Load())
		})
	})

	t.Run("still answers the other callers when the first one gives up", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// given
			release := make(chan struct{})
			llm := mustNewLLM(t, fakeProvider{
				modelInfoFunc: func(ctx context.Context, model string) (*ModelInfo, error) {
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-release:
						return &ModelInfo{Name: model}, nil
					}
				},
			})
			firstCtx, cancelFirst := context.WithCancel(t.Context())
			defer cancelFirst()
			var firstErr, secondErr error
			var result ModelInfo
			var wg sync.WaitGroup
			wg.Go(func() { _, firstErr = llm.ModelInfo(firstCtx, "m1") })
			synctest.Wait()
			wg.Go(func() { result, secondErr = llm.ModelInfo(t.Context(), "m1") })
			synctest.Wait()
			// when
			cancelFirst()
			synctest.Wait()
			close(release)
			wg.Wait()
			// then
			require.ErrorIs(t, firstErr, context.Canceled)
			require.NoError(t, secondErr)
			expected := ModelInfo{Name: "m1"}
			assert.Equal(t, expected, result)
		})
	})

	t.Run("returns the context's error when the caller gives up", func(t *testing.T) {
		// given
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		llm := mustNewLLM(t, fakeProvider{
			modelInfoFunc: func(_ context.Context, model string) (*ModelInfo, error) {
				<-release
				return &ModelInfo{Name: model}, nil
			},
		})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		// when
		result, err := llm.ModelInfo(ctx, "m1")
		// then
		assert.Empty(t, result)
		assert.ErrorIs(t, err, context.Canceled)
	})
}

func mustNewLLM(t testing.TB, provider llmProvider) *LLM {
	t.Helper()

	llm, err := newLLM(provider)
	require.NoError(t, err)

	return llm
}

type fakeProvider struct {
	chatFunc      func(context.Context, string, Effort, []Message, []Tool) (*AssistantMessage, error)
	modelInfoFunc func(context.Context, string) (*ModelInfo, error)
}

func (f fakeProvider) chat(ctx context.Context, model string, effort Effort, messages []Message, tools []Tool) (*AssistantMessage, error) {
	return f.chatFunc(ctx, model, effort, messages, tools)
}

func (f fakeProvider) modelInfo(ctx context.Context, model string) (*ModelInfo, error) {
	return f.modelInfoFunc(ctx, model)
}

func newModelInfoServer(t testing.TB, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, body)
	}))
	t.Cleanup(server.Close)

	return server.URL
}
