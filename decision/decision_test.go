package decision

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeProvider struct {
	askFunc func(context.Context, string, Request) (*Response, error)
}

func (f fakeProvider) ask(ctx context.Context, model string, req Request) (*Response, error) {
	return f.askFunc(ctx, model, req)
}

type embeddedYesNo struct {
	YesNo
}

func TestNew(t *testing.T) {
	errorCases := []struct {
		name        string
		cfg         Config
		expectedErr error
	}{
		{
			name:        "missing provider",
			cfg:         Config{Model: "typesafe/jev-1.13"},
			expectedErr: ErrMissingProvider,
		},
		{
			name:        "missing model",
			cfg:         Config{Provider: ProviderOpenRouter},
			expectedErr: ErrMissingModel,
		},
		{
			name:        "unsupported provider",
			cfg:         Config{Provider: "bogus", Model: "typesafe/jev-1.13"},
			expectedErr: ErrUnsupportedProvider,
		},
		{
			name:        "provider construction error propagates",
			cfg:         Config{Provider: ProviderOpenRouter, Model: "typesafe/jev-1.13"},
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

	t.Run("valid openrouter config returns a configured Decision", func(t *testing.T) {
		// given
		cfg := Config{Provider: ProviderOpenRouter, Model: "typesafe/jev-1.13", APIKey: "sk-test"}
		// when
		result, err := New(cfg)
		// then
		require.NoError(t, err)
		assert.Equal(t, "typesafe/jev-1.13", result.CurrentModel())
	})

	t.Run("valid ollama config without api key returns a configured Decision", func(t *testing.T) {
		// given
		cfg := Config{Provider: ProviderOllama, Model: "nimble"}
		// when
		result, err := New(cfg)
		// then
		require.NoError(t, err)
		assert.Equal(t, "nimble", result.CurrentModel())
	})

	t.Run("valid llama.cpp config without api key returns a configured Decision", func(t *testing.T) {
		// given
		cfg := Config{Provider: ProviderLlamaCpp, Model: "kev-4b"}
		// when
		result, err := New(cfg)
		// then
		require.NoError(t, err)
		assert.Equal(t, "kev-4b", result.CurrentModel())
	})
}

func TestDecisionAsk(t *testing.T) {
	t.Run("delegates to the provider and returns its result", func(t *testing.T) {
		// given
		expected := &Response{}
		var (
			gotModel   string
			gotRequest Request
		)
		c := &Decision{model: "typesafe/jev-1.13", provider: fakeProvider{
			askFunc: func(_ context.Context, model string, req Request) (*Response, error) {
				gotModel, gotRequest = model, req
				return expected, nil
			},
		}}
		request := Request{
			State:     "Payouts have been failing for 3 days",
			Questions: map[string]Question{"is_urgent": YesNo{Instructions: "Does this convey urgency?"}},
		}
		// when
		result, err := c.Ask(t.Context(), request)
		// then
		require.NoError(t, err)
		assert.Same(t, expected, result)
		assert.Equal(t, "typesafe/jev-1.13", gotModel)
		assert.Equal(t, request, gotRequest)
	})

	t.Run("times the provider call", func(t *testing.T) {
		// given
		c := &Decision{provider: fakeProvider{
			askFunc: func(context.Context, string, Request) (*Response, error) {
				time.Sleep(time.Millisecond)
				return &Response{Stats: Stats{PromptTokens: 296}}, nil
			},
		}}
		request := Request{Questions: map[string]Question{"q": YesNo{Instructions: "Is it?"}}}
		// when
		result, err := c.Ask(t.Context(), request)
		// then
		require.NoError(t, err)
		assert.Equal(t, 296, result.Stats.PromptTokens)
		assert.GreaterOrEqual(t, result.Stats.Duration, time.Millisecond)
	})

	t.Run("rejects a request without questions", func(t *testing.T) {
		// given
		c := &Decision{provider: fakeProvider{
			askFunc: func(context.Context, string, Request) (*Response, error) {
				return nil, errors.New("provider must not be called")
			},
		}}
		// when
		result, err := c.Ask(t.Context(), Request{State: "anything"})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrNoQuestions)
	})

	t.Run("rejects an invalid question", func(t *testing.T) {
		testCases := []struct {
			name     string
			question Question
		}{
			{name: "only yes described", question: YesNo{Instructions: "Is it?", True: "It is"}},
			{name: "only no described", question: YesNo{Instructions: "Is it?", False: "It is not"}},
			{name: "pointer question", question: &YesNo{Instructions: "Is it?"}},
			{name: "caller type embedding a question", question: embeddedYesNo{YesNo{Instructions: "Is it?"}}},
			{name: "choice without options", question: Choice{Instructions: "Which one?"}},
			{name: "score without levels", question: Score{Instructions: "How much?"}},
			{name: "choice with one option", question: Choice{Instructions: "Which one?", Options: map[string]string{"only": ""}}},
			{name: "score with one level", question: Score{Instructions: "How much?", Levels: []string{"some"}}},
			{name: "nil question", question: nil},
			{name: "nil pointer question", question: (*YesNo)(nil)},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				// given
				c := &Decision{provider: fakeProvider{
					askFunc: func(context.Context, string, Request) (*Response, error) {
						return nil, errors.New("provider must not be called")
					},
				}}
				request := Request{Questions: map[string]Question{"q": testCase.question}}
				// when
				result, err := c.Ask(t.Context(), request)
				// then
				assert.Nil(t, result)
				assert.ErrorIs(t, err, ErrInvalidQuestion)
			})
		}
	})

	t.Run("propagates the provider error", func(t *testing.T) {
		// given
		expectedErr := errors.New("boom")
		c := &Decision{provider: fakeProvider{
			askFunc: func(context.Context, string, Request) (*Response, error) {
				return nil, expectedErr
			},
		}}
		request := Request{Questions: map[string]Question{"q": YesNo{Instructions: "Is it?"}}}
		// when
		result, err := c.Ask(t.Context(), request)
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, expectedErr)
	})
}

func TestDecisionCurrentModel(t *testing.T) {
	t.Run("returns the model the client uses", func(t *testing.T) {
		// given
		c := &Decision{model: "typesafe/jev-1.13"}
		// when
		result := c.CurrentModel()
		// then
		assert.Equal(t, "typesafe/jev-1.13", result)
	})
}
