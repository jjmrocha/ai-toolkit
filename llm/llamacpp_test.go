package llm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLlamaCpp(t *testing.T) {
	t.Run("applies the default base URL when none is provided", func(t *testing.T) {
		// when
		result := newLlamaCpp(Config{})
		// then
		assert.Equal(t, llamaCppBaseURL, result.client.BaseURL)
	})
}

func TestLlamaCppChat(t *testing.T) {
	messages := []Message{
		SystemMessage{Content: "You are concise."},
		UserMessage{Content: "What is the capital of Portugal?"},
	}

	requestCases := []struct {
		name         string
		maxTokens    int
		effort       Effort
		props        string
		expectedBody map[string]any
	}{
		{
			name:   "asks for a streamed reply with token usage, no reasoning and no token limit",
			effort: EffortOff,
			props:  "{}",
			expectedBody: map[string]any{
				"model": "lfm3-omni-2b",
				"messages": []any{
					map[string]any{"role": "system", "content": "You are concise."},
					map[string]any{"role": "user", "content": "What is the capital of Portugal?"},
				},
				"reasoning_effort": "none",
				"stream":           true,
				"stream_options":   map[string]any{"include_usage": true},
			},
		},
		{
			name:      "sends the token limit and the template's middle level for medium effort",
			maxTokens: 256,
			effort:    EffortMedium,
			props:     `{"chat_template_caps":{"reasoning_effort_levels":["low","high","xhigh"],"reasoning_effort_rejected":["minimal","medium"]}}`,
			expectedBody: map[string]any{
				"model": "lfm3-omni-2b",
				"messages": []any{
					map[string]any{"role": "system", "content": "You are concise."},
					map[string]any{"role": "user", "content": "What is the capital of Portugal?"},
				},
				"max_tokens":       float64(256),
				"reasoning_effort": "high",
				"stream":           true,
				"stream_options":   map[string]any{"include_usage": true},
			},
		},
		{
			name:   "sends no reasoning effort when the template has no levels",
			effort: EffortMax,
			props:  `{"chat_template":"{%- if enable_thinking -%}<think>{%- endif -%}"}`,
			expectedBody: map[string]any{
				"model": "lfm3-omni-2b",
				"messages": []any{
					map[string]any{"role": "system", "content": "You are concise."},
					map[string]any{"role": "user", "content": "What is the capital of Portugal?"},
				},
				"stream":         true,
				"stream_options": map[string]any{"include_usage": true},
			},
		},
	}

	for _, tc := range requestCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			var (
				gotMethod string
				gotPath   string
				gotBody   []byte
			)
			l := newTestLlamaCppChat(t, Config{MaxTokens: tc.maxTokens}, tc.props, func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotPath = r.URL.Path
				gotBody, _ = io.ReadAll(r.Body)
				writeSSE(t, w, `[DONE]`)
			})
			// when
			_, err := l.chat(t.Context(), "lfm3-omni-2b", tc.effort, messages, nil)
			// then
			require.NoError(t, err)
			assert.Equal(t, http.MethodPost, gotMethod)
			assert.Equal(t, "/v1/chat/completions", gotPath)

			var body map[string]any
			require.NoError(t, json.Unmarshal(gotBody, &body))
			assert.Equal(t, tc.expectedBody, body)
		})
	}

	authCases := []struct {
		name     string
		apiKey   string
		expected string
	}{
		{name: "sends the API key as a bearer token when one is set", apiKey: "sk-test", expected: "Bearer sk-test"},
		{name: "sends no authorization header when no API key is set", apiKey: "", expected: ""},
	}

	for _, tc := range authCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			gotAuth := "not called"
			l := newTestLlamaCppChat(t, Config{APIKey: tc.apiKey}, "{}", func(w http.ResponseWriter, r *http.Request) {
				gotAuth = r.Header.Get("Authorization")
				writeSSE(t, w, `[DONE]`)
			})
			// when
			_, err := l.chat(t.Context(), "lfm3-omni-2b", EffortOff, messages, nil)
			// then
			require.NoError(t, err)
			assert.Equal(t, tc.expected, gotAuth)
		})
	}

	t.Run("joins the streamed text and takes the stop reason and usage from the stream", func(t *testing.T) {
		// given
		l := newTestLlamaCppChat(t, Config{}, "{}", func(w http.ResponseWriter, _ *http.Request) {
			writeSSE(t, w,
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"role":"assistant","content":null}}]}`,
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"content":"Lis"}}]}`,
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"content":"bon."}}]}`,
				`{"choices":[{"finish_reason":"stop","index":0,"delta":{}}]}`,
				`{"choices":[],"usage":{"completion_tokens":10,"prompt_tokens":26,"total_tokens":36,"prompt_tokens_details":{"cached_tokens":22}}}`,
				`[DONE]`,
			)
		})
		expected := &AssistantMessage{
			Content:    "Lisbon.",
			StopReason: "stop",
			Stats: Stats{
				PromptTokens:    26,
				OutputTokens:    10,
				TotalTokens:     36,
				CacheReadTokens: 22,
			},
		}
		// when
		result, err := l.chat(t.Context(), "lfm3-omni-2b", EffortOff, messages, nil)
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
	})

	t.Run("leaves the reasoning text out of the reply", func(t *testing.T) {
		// given
		l := newTestLlamaCppChat(t, Config{}, "{}", func(w http.ResponseWriter, _ *http.Request) {
			writeSSE(t, w,
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"reasoning_content":"The user asks about Portugal."}}]}`,
				`{"choices":[{"finish_reason":"stop","index":0,"delta":{"content":"Lisbon."}}]}`,
				`[DONE]`,
			)
		})
		// when
		result, err := l.chat(t.Context(), "lfm3-omni-2b", EffortOff, messages, nil)
		// then
		require.NoError(t, err)
		assert.Equal(t, "Lisbon.", result.Content)
	})

	t.Run("sends the tools, the earlier calls and their results, even an empty result", func(t *testing.T) {
		// given
		var gotBody []byte
		l := newTestLlamaCppChat(t, Config{}, "{}", func(w http.ResponseWriter, r *http.Request) {
			gotBody, _ = io.ReadAll(r.Body)
			writeSSE(t, w, `[DONE]`)
		})
		conversation := []Message{
			UserMessage{Content: "Delete notes.txt"},
			AssistantMessage{ToolCalls: []ToolCall{{ID: "call_1", Name: "delete_file", Arguments: map[string]any{"path": "notes.txt"}}}},
			ToolMessage{ToolCallID: "call_1", ToolName: "delete_file", Content: ""},
		}
		tools := []Tool{{Name: "delete_file", Description: "Delete a file", Schema: map[string]any{"type": "object"}}}
		expectedMessages := []any{
			map[string]any{"role": "user", "content": "Delete notes.txt"},
			map[string]any{
				"role":    "assistant",
				"content": "",
				"tool_calls": []any{
					map[string]any{
						"id":       "call_1",
						"type":     "function",
						"function": map[string]any{"name": "delete_file", "arguments": `{"path":"notes.txt"}`},
					},
				},
			},
			map[string]any{"role": "tool", "content": "", "tool_call_id": "call_1"},
		}
		expectedTools := []any{
			map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        "delete_file",
					"description": "Delete a file",
					"parameters":  map[string]any{"type": "object"},
				},
			},
		}
		// when
		_, err := l.chat(t.Context(), "lfm3-omni-2b", EffortOff, conversation, tools)
		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(gotBody, &body))
		assert.Equal(t, expectedMessages, body["messages"])
		assert.Equal(t, expectedTools, body["tools"])
	})

	t.Run("joins tool calls from their pieces by index", func(t *testing.T) {
		// given
		l := newTestLlamaCppChat(t, Config{}, "{}", func(w http.ResponseWriter, _ *http.Request) {
			writeSSE(t, w,
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"role":"assistant","content":null}}]}`,
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"tool_calls":[{"index":0,"id":"zDR3ozug","type":"function","function":{"name":"get_weather","arguments":"{"}}]}}]}`,
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"city\":\"Lisbon\"}"}}]}}]}`,
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"tool_calls":[{"index":1,"id":"6Uujmv7X","type":"function","function":{"name":"get_time","arguments":"{}"}}]}}]}`,
				`{"choices":[{"finish_reason":"tool_calls","index":0,"delta":{}}]}`,
				`[DONE]`,
			)
		})
		expected := &AssistantMessage{
			ToolCalls: []ToolCall{
				{ID: "zDR3ozug", Name: "get_weather", Arguments: map[string]any{"city": "Lisbon"}},
				{ID: "6Uujmv7X", Name: "get_time", Arguments: map[string]any{}},
			},
			StopReason: "tool_calls",
		}
		// when
		result, err := l.chat(t.Context(), "lfm3-omni-2b", EffortOff, messages, nil)
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
	})

	t.Run("returns the server's message on an error status", func(t *testing.T) {
		// given
		l := newTestLlamaCppChat(t, Config{}, "{}", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(t, w, `{"error":{"code":400,"message":"model 'lfm3-omni-2b' not found","type":"invalid_request_error"}}`)
		})
		// when
		result, err := l.chat(t.Context(), "lfm3-omni-2b", EffortOff, messages, nil)
		// then
		assert.Nil(t, result)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "llamacpp: unexpected status 400")
		assert.Contains(t, err.Error(), "model 'lfm3-omni-2b' not found")
	})

	t.Run("returns ErrModelNotFound without sending the chat when the model's properties are missing", func(t *testing.T) {
		// given
		chatSent := false
		l := newTestLlamaCpp(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/props" {
				chatSent = true
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(t, w, `{"error":{"code":400,"message":"model 'lfm3-omni-2b' not found","type":"invalid_request_error"}}`)
		})
		// when
		result, err := l.chat(t.Context(), "lfm3-omni-2b", EffortMedium, messages, nil)
		// then
		assert.Nil(t, result)
		require.ErrorIs(t, err, ErrModelNotFound)
		assert.False(t, chatSent)
	})

	streamErrorCases := []struct {
		name     string
		events   []string
		expected string
	}{
		{
			name: "returns an error when the server reports one mid-stream",
			events: []string{
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"content":"Lis"}}]}`,
				`{"error":{"code":500,"message":"failed to decode","type":"server_error"}}`,
			},
			expected: "llamacpp: api error: failed to decode",
		},
		{
			name:     "returns an error when a chunk is not valid JSON",
			events:   []string{`{"choices":`, `[DONE]`},
			expected: "llamacpp: reading stream",
		},
		{
			name:     "returns an error when the stream ends before done",
			events:   []string{`{"choices":[{"finish_reason":null,"index":0,"delta":{"content":"Lis"}}]}`},
			expected: "llamacpp: stream ended before done",
		},
		{
			name: "returns an error when the token limit cuts the tool call arguments short",
			events: []string{
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"tool_calls":[{"index":0,"id":"zDR3ozug","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Lis"}}]}}]}`,
				`{"choices":[{"finish_reason":"length","index":0,"delta":{}}]}`,
				`[DONE]`,
			},
			expected: "llamacpp: decoding tool call arguments",
		},
		{
			name: "returns an error when a tool call index skips ahead",
			events: []string{
				`{"choices":[{"finish_reason":null,"index":0,"delta":{"tool_calls":[{"index":3,"id":"zDR3ozug","type":"function","function":{"name":"get_weather","arguments":"{}"}}]}}]}`,
				`[DONE]`,
			},
			expected: "llamacpp: tool call index 3 out of order",
		},
	}

	for _, tc := range streamErrorCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			l := newTestLlamaCppChat(t, Config{}, "{}", func(w http.ResponseWriter, _ *http.Request) {
				writeSSE(t, w, tc.events...)
			})
			// when
			result, err := l.chat(t.Context(), "lfm3-omni-2b", EffortOff, messages, nil)
			// then
			assert.Nil(t, result)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.expected)
		})
	}
}

func TestLlamaCppModelInfo(t *testing.T) {
	t.Run("asks the server for the properties of the model, with the API key", func(t *testing.T) {
		// given
		var (
			gotMethod string
			gotPath   string
			gotModel  string
			gotAuth   string
		)
		l := newTestLlamaCpp(t, Config{APIKey: "sk-test"}, func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotModel = r.URL.Query().Get("model")
			gotAuth = r.Header.Get("Authorization")
			writeJSON(t, w, `{"default_generation_settings":{"n_ctx":65536}}`)
		})
		// when
		_, err := l.modelInfo(t.Context(), "ggml-org/LFM3-Omni-2B-GGUF:Q8_0")
		// then
		require.NoError(t, err)
		assert.Equal(t, http.MethodGet, gotMethod)
		assert.Equal(t, "/props", gotPath)
		assert.Equal(t, "ggml-org/LFM3-Omni-2B-GGUF:Q8_0", gotModel)
		assert.Equal(t, "Bearer sk-test", gotAuth)
	})

	t.Run("returns the model's name, the context size the server uses and the capabilities", func(t *testing.T) {
		// given
		l := newTestLlamaCpp(t, Config{}, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, `{
				"default_generation_settings": {"n_ctx": 65536},
				"total_slots": 4,
				"modalities": {"vision": true, "video": true, "audio": true},
				"chat_template": "{{- 'Reasoning: ' + reasoning_effort -}}",
				"chat_template_caps": {"supports_tools": true, "reasoning_effort_levels": ["low", "medium", "high"], "reasoning_effort_rejected": []}
			}`)
		})
		expected := &ModelInfo{
			Provider:     ProviderLlamaCpp,
			Name:         "lfm3-omni-2b",
			ContextSize:  65536,
			Capabilities: Capabilities{Tools: true, Efforts: []Effort{EffortLow, EffortMedium, EffortMax}, Images: true},
		}
		// when
		result, err := l.modelInfo(t.Context(), "lfm3-omni-2b")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
	})

	sentinelCases := []struct {
		name     string
		status   int
		body     string
		expected error
	}{
		{
			name:     "returns ErrModelNotFound for a model the server does not have",
			status:   http.StatusBadRequest,
			body:     `{"error":{"code":400,"message":"model 'lfm3-omni-2b' not found","type":"invalid_request_error"}}`,
			expected: ErrModelNotFound,
		},
		{
			name:     "returns ErrMissingContextLength when the server reports no context size",
			status:   http.StatusOK,
			body:     `{"default_generation_settings":{}}`,
			expected: ErrMissingContextLength,
		},
	}

	for _, tc := range sentinelCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			l := newTestLlamaCpp(t, Config{}, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				writeJSON(t, w, tc.body)
			})
			// when
			result, err := l.modelInfo(t.Context(), "lfm3-omni-2b")
			// then
			assert.Nil(t, result)
			assert.ErrorIs(t, err, tc.expected)
			assert.ErrorContains(t, err, "lfm3-omni-2b")
		})
	}

	t.Run("returns the server's message when the model exists but is not loaded", func(t *testing.T) {
		// given
		l := newTestLlamaCpp(t, Config{}, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(t, w, `{"error":{"code":400,"message":"model is not loaded","type":"invalid_request_error"}}`)
		})
		// when
		result, err := l.modelInfo(t.Context(), "lfm3-omni-2b")
		// then
		assert.Nil(t, result)
		assert.NotErrorIs(t, err, ErrModelNotFound)
		assert.ErrorContains(t, err, "model is not loaded")
	})
}

func newTestLlamaCpp(t testing.TB, cfg Config, handler http.HandlerFunc) *llamaCpp {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	cfg.BaseURL = server.URL

	return newLlamaCpp(cfg)
}

func newTestLlamaCppChat(t testing.TB, cfg Config, props string, handler http.HandlerFunc) *llamaCpp {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /props", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, props)
	})
	mux.HandleFunc("POST /v1/chat/completions", handler)

	return newTestLlamaCpp(t, cfg, mux.ServeHTTP)
}
