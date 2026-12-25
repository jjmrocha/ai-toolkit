package agent

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/skills"
	"github.com/jjmrocha/ai-toolkit/tools"
	"github.com/jjmrocha/go-algo/fn"
	"github.com/jjmrocha/go-algo/token"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testModel = "test-model"

type fakeLLM struct {
	replies   []*llm.AssistantMessage
	chatErr   error
	info      *llm.ModelInfo
	sizes     map[string]int
	infoErr   error
	lookups   []string
	chatCalls int
	calls     [][]llm.Message
	toolLists [][]llm.Tool
	requests  []llm.ChatRequest
}

func (f *fakeLLM) Chat(_ context.Context, request llm.ChatRequest) (*llm.AssistantMessage, error) {
	if f.chatErr != nil {
		return nil, f.chatErr
	}
	f.requests = append(f.requests, request)
	f.calls = append(f.calls, request.Messages)
	f.toolLists = append(f.toolLists, request.Tools)
	reply := f.replies[f.chatCalls]
	f.chatCalls++
	return reply, nil
}

func (f *fakeLLM) ModelInfo(_ context.Context, model string) (llm.ModelInfo, error) {
	f.lookups = append(f.lookups, model)
	if f.infoErr != nil {
		return llm.ModelInfo{}, f.infoErr
	}
	info := llm.ModelInfo{}
	if f.info != nil {
		info = *f.info
	}
	info.Name = model
	if size, ok := f.sizes[model]; ok {
		info.ContextSize = size
	}
	return info, nil
}

func agentWithLLM(t testing.TB, client LLM, fb Feedback, cfg Config) *Agent {
	t.Helper()

	cfg.Model = cmp.Or(cfg.Model, testModel)
	agt, err := New(t.Context(), cfg, client)
	require.NoError(t, err)
	agt.SetFeedback(fb)

	return agt
}

func skillCollection(t *testing.T) *skills.Collection {
	t.Helper()

	path := t.TempDir()
	content := "---\nname: git-release\ndescription: Draft release notes\n---\n\nDo the thing.\n"
	require.NoError(t, os.WriteFile(filepath.Join(path, "SKILL.md"), []byte(content), 0o600))

	collection := skills.NewCollection()
	require.NoError(t, collection.Add(path))

	return collection
}

func toolNames(toolBox *tools.ToolBox) []string {
	names := make([]string, 0)
	for _, tool := range toolBox.Tools() {
		names = append(names, tool.Name)
	}

	return names
}

func systemContent(t *testing.T, messages []llm.Message) string {
	t.Helper()

	system, ok := messages[0].(llm.SystemMessage)
	require.True(t, ok)

	return system.Content
}

type toolReturn struct {
	callID  string
	tool    string
	result  string
	err     error
	elapsed time.Duration
}

type recordingFeedback struct {
	mu            sync.Mutex
	events        []string
	toolEvents    []string
	callIDs       []string
	tools         []string
	toolArgs      []map[string]any
	returns       []toolReturn
	stats         []int
	cached        []int
	interim       []string
	compactionErr error
	resumedIDs    []string
}

func (f *recordingFeedback) ToolCalled(callID, toolName string, args map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.callIDs = append(f.callIDs, callID)
	f.tools = append(f.tools, toolName)
	f.toolArgs = append(f.toolArgs, args)
	f.events = append(f.events, "ToolCalled")
	f.toolEvents = append(f.toolEvents, "called "+callID)
}

func (f *recordingFeedback) ToolReturned(callID, toolName string, result string, err error, elapsed time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.returns = append(f.returns, toolReturn{callID: callID, tool: toolName, result: result, err: err, elapsed: elapsed})
	f.events = append(f.events, "ToolReturned")
	f.toolEvents = append(f.toolEvents, "returned "+callID)
}
func (f *recordingFeedback) InterimTextReceived(content string) {
	f.interim = append(f.interim, content)
	f.events = append(f.events, "InterimTextReceived")
}
func (f *recordingFeedback) TokensUsed(totalTokens, cacheReadTokens int) {
	f.stats = append(f.stats, totalTokens)
	f.cached = append(f.cached, cacheReadTokens)
	f.events = append(f.events, "TokensUsed")
}
func (f *recordingFeedback) ContextCompacted() { f.events = append(f.events, "ContextCompacted") }
func (f *recordingFeedback) ContextCompactionFailed(err error) {
	f.compactionErr = err
	f.events = append(f.events, "ContextCompactionFailed")
}
func (f *recordingFeedback) SessionReset()   { f.events = append(f.events, "SessionReset") }
func (f *recordingFeedback) SessionStarted() { f.events = append(f.events, "SessionStarted") }
func (f *recordingFeedback) SessionClosed()  { f.events = append(f.events, "SessionClosed") }
func (f *recordingFeedback) SessionResumed(sessionID string) {
	f.resumedIDs = append(f.resumedIDs, sessionID)
	f.events = append(f.events, "SessionResumed")
}

func twoReviewsLLM() *fakeLLM {
	return &fakeLLM{
		replies: []*llm.AssistantMessage{
			{ToolCalls: []llm.ToolCall{
				{ID: "call-1", Name: "review", Arguments: map[string]any{"package": "agent"}},
				{ID: "call-2", Name: "review", Arguments: map[string]any{"package": "llm"}},
			}},
			{Content: "done"},
		},
		info: &llm.ModelInfo{ContextSize: 1000},
	}
}

func meetingToolBox(t testing.TB, work time.Duration) *tools.ToolBox {
	t.Helper()

	var started sync.WaitGroup
	started.Add(2)

	bothStarted := make(chan struct{})
	go func() {
		started.Wait()
		close(bothStarted)
	}()

	tb := tools.NewToolBox()
	require.NoError(t, tb.Add(llm.Tool{Name: "review"}, func(context.Context, map[string]any) (string, error) {
		started.Done()

		select {
		case <-bothStarted:
			time.Sleep(work)
			return "ok", nil
		case <-time.After(time.Second):
			return "", errors.New("the other call did not start")
		}
	}))

	return tb
}

func mustNewTestAgent(t testing.TB, cfg Config, fb Feedback) *Agent {
	t.Helper()

	cfg.Model = cmp.Or(cfg.Model, testModel)
	agt, err := New(t.Context(), cfg, &fakeLLM{})
	if err != nil {
		t.Fatalf("New(%+v): unexpected error: %v", cfg, err)
	}

	agt.SetFeedback(fb)

	return agt
}

func TestNew(t *testing.T) {
	t.Run("propagates ErrNoLLM when llm is nil", func(t *testing.T) {
		// when
		result, err := New(t.Context(), Config{Model: testModel}, nil)
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrNoLLM)
	})

	t.Run("returns ErrInvalidThreshold when the percent is negative", func(t *testing.T) {
		// when
		result, err := New(t.Context(), Config{Model: testModel, CompactionThresholdPercent: -1}, &fakeLLM{})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrInvalidThreshold)
	})

	t.Run("returns ErrInvalidThreshold when the percent exceeds one hundred", func(t *testing.T) {
		// when
		result, err := New(t.Context(), Config{Model: testModel, CompactionThresholdPercent: 101}, &fakeLLM{})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrInvalidThreshold)
	})

	t.Run("uses 85 percent when the threshold percent is zero", func(t *testing.T) {
		// when
		result, err := New(t.Context(), Config{Model: testModel}, &fakeLLM{})
		// then
		require.NoError(t, err)
		assert.Equal(t, 85, result.config.CompactionThresholdPercent)
	})

	t.Run("succeeds for percents within range", func(t *testing.T) {
		for _, pct := range []int{0, 50, 100} {
			// when
			result, err := New(t.Context(), Config{Model: testModel, CompactionThresholdPercent: pct}, &fakeLLM{})
			// then
			require.NoError(t, err, "pct=%d", pct)
			assert.NotNil(t, result, "pct=%d", pct)
		}
	})

	t.Run("runs on any Model, not only an llm.LLM", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "hello"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		agt, err := New(t.Context(), Config{Model: testModel}, fake)
		require.NoError(t, err)
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "hello", result.Content)
	})
	t.Run("starts with the configured model and effort", func(t *testing.T) {
		// given
		expected := &llm.ModelInfo{Name: "m1", ContextSize: 1000}
		fake := &fakeLLM{info: &llm.ModelInfo{ContextSize: 1000}}
		// when
		result, err := New(t.Context(), Config{Model: "m1", Effort: llm.EffortMax}, fake)
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result.ModelInfo())
		assert.Equal(t, llm.EffortMax, result.Effort())
	})

	t.Run("treats an empty effort as EffortOff", func(t *testing.T) {
		// when
		result, err := New(t.Context(), Config{Model: testModel}, &fakeLLM{})
		// then
		require.NoError(t, err)
		assert.Equal(t, llm.EffortOff, result.Effort())
	})

	errorCases := []struct {
		name        string
		cfg         Config
		fake        *fakeLLM
		expectedErr error
	}{
		{
			name:        "returns ErrMissingModel when the model is empty",
			cfg:         Config{},
			fake:        &fakeLLM{},
			expectedErr: llm.ErrMissingModel,
		},
		{
			name:        "returns ErrInvalidEffort for an unknown effort",
			cfg:         Config{Model: testModel, Effort: "ultra"},
			fake:        &fakeLLM{},
			expectedErr: llm.ErrInvalidEffort,
		},
		{
			name:        "returns the lookup error when the model is unknown",
			cfg:         Config{Model: "unknown"},
			fake:        &fakeLLM{infoErr: llm.ErrModelNotFound},
			expectedErr: llm.ErrModelNotFound,
		},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result, err := New(t.Context(), tc.cfg, tc.fake)
			// then
			assert.Nil(t, result)
			assert.ErrorIs(t, err, tc.expectedErr)
		})
	}
}

func TestModelInfo(t *testing.T) {
	t.Run("returns the details of the current model", func(t *testing.T) {
		// given
		expected := &llm.ModelInfo{Provider: llm.ProviderOllama, Name: testModel, ContextSize: 1000}
		fake := &fakeLLM{info: &llm.ModelInfo{Provider: llm.ProviderOllama, ContextSize: 1000}}
		agt := agentWithLLM(t, fake, NopFeedback{}, Config{})
		// when
		result := agt.ModelInfo()
		// then
		assert.Equal(t, expected, result)
	})

	t.Run("returns a copy the caller cannot use to change the details", func(t *testing.T) {
		// given
		expected := &llm.ModelInfo{Name: testModel, ContextSize: 1000}
		agt := agentWithLLM(t, &fakeLLM{info: &llm.ModelInfo{ContextSize: 1000}}, NopFeedback{}, Config{})
		agt.ModelInfo().ContextSize = 1
		// when
		result := agt.ModelInfo()
		// then
		assert.Equal(t, expected, result)
	})

	t.Run("keeps the agent's efforts when the caller changes the returned ones", func(t *testing.T) {
		// given
		info := &llm.ModelInfo{Capabilities: llm.Capabilities{Efforts: []llm.Effort{llm.EffortOff, llm.EffortMax}}}
		agt := agentWithLLM(t, &fakeLLM{info: info}, &recordingFeedback{}, Config{})
		agt.ModelInfo().Capabilities.Efforts[0] = llm.EffortLow
		// when
		result := agt.ModelInfo()
		// then
		expected := []llm.Effort{llm.EffortOff, llm.EffortMax}
		assert.Equal(t, expected, result.Capabilities.Efforts)
	})
}

func TestEffort(t *testing.T) {
	t.Run("returns the current effort", func(t *testing.T) {
		// given
		agt := agentWithLLM(t, &fakeLLM{}, NopFeedback{}, Config{Effort: llm.EffortLow})
		// when
		result := agt.Effort()
		// then
		assert.Equal(t, llm.EffortLow, result)
	})
}

func TestChangeModel(t *testing.T) {
	t.Run("returns the new model's details and uses it from the next turn", func(t *testing.T) {
		// given
		expected := &llm.ModelInfo{Name: "m2", ContextSize: 2000}
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		agt := agentWithLLM(t, fake, NopFeedback{}, Config{Model: "m1"})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		fake.info = &llm.ModelInfo{ContextSize: 2000}
		// when
		result, err := agt.ChangeModel(t.Context(), "m2")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
		assert.Equal(t, expected, agt.ModelInfo())
		_, err = agt.Process(t.Context(), "hi")
		require.NoError(t, err)
		assert.Equal(t, "m2", fake.requests[0].Model)
	})

	t.Run("keeps the current model when the lookup fails", func(t *testing.T) {
		// given
		expected := &llm.ModelInfo{Name: "m1"}
		fake := &fakeLLM{}
		agt := agentWithLLM(t, fake, NopFeedback{}, Config{Model: "m1"})
		fake.infoErr = llm.ErrModelNotFound
		// when
		result, err := agt.ChangeModel(t.Context(), "unknown")
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, llm.ErrModelNotFound)
		assert.Equal(t, expected, agt.ModelInfo())
	})

	t.Run("returns ErrMissingModel and keeps the current model when the model is empty", func(t *testing.T) {
		// given
		expected := &llm.ModelInfo{Name: "m1"}
		agt := agentWithLLM(t, &fakeLLM{}, NopFeedback{}, Config{Model: "m1"})
		// when
		result, err := agt.ChangeModel(t.Context(), "")
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, llm.ErrMissingModel)
		assert.Equal(t, expected, agt.ModelInfo())
	})
}

func TestChangeEffort(t *testing.T) {
	t.Run("uses the new effort from the next turn", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		agt := agentWithLLM(t, fake, NopFeedback{}, Config{Effort: llm.EffortLow})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		err := agt.ChangeEffort(llm.EffortMax)
		// then
		require.NoError(t, err)
		assert.Equal(t, llm.EffortMax, agt.Effort())
		_, err = agt.Process(t.Context(), "hi")
		require.NoError(t, err)
		assert.Equal(t, llm.EffortMax, fake.requests[0].Effort)
	})

	t.Run("treats an empty effort as EffortOff", func(t *testing.T) {
		// given
		agt := agentWithLLM(t, &fakeLLM{}, NopFeedback{}, Config{Effort: llm.EffortMax})
		// when
		err := agt.ChangeEffort("")
		// then
		require.NoError(t, err)
		assert.Equal(t, llm.EffortOff, agt.Effort())
	})

	t.Run("returns ErrInvalidEffort and keeps the current effort", func(t *testing.T) {
		// given
		agt := agentWithLLM(t, &fakeLLM{}, NopFeedback{}, Config{Effort: llm.EffortLow})
		// when
		err := agt.ChangeEffort("ultra")
		// then
		assert.ErrorIs(t, err, llm.ErrInvalidEffort)
		assert.Equal(t, llm.EffortLow, agt.Effort())
	})
}

func TestStartSession(t *testing.T) {
	t.Run("fires the SessionStarted event", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		agt := mustNewTestAgent(t, Config{}, fb)
		// when
		agt.StartSession(SessionConfig{Prompt: "be terse"})
		// then
		assert.Equal(t, []string{"SessionStarted"}, fb.events)
	})

	t.Run("fires the SessionResumed event with the session id when it restores turns", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		agt := mustNewTestAgent(t, Config{}, fb)
		restored := []llm.Message{
			llm.UserMessage{Content: "hi"},
			llm.AssistantMessage{Content: "hello"},
		}
		// when
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: restored, ID: "saved"})
		// then
		assert.Equal(t, []string{"SessionResumed"}, fb.events)
		assert.Equal(t, []string{"saved"}, fb.resumedIDs)
	})

	t.Run("fires the SessionStarted event when the restored messages are all system messages", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		agt := mustNewTestAgent(t, Config{}, fb)
		restored := []llm.Message{
			llm.SystemMessage{Content: "old prompt"},
		}
		// when
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: restored})
		// then
		assert.Equal(t, []string{"SessionStarted"}, fb.events)
	})

	t.Run("offers the session's tools to the model", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "hi"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		result := fake.toolLists[0]
		expected := []llm.Tool{{Name: "echo"}}
		assert.Equal(t, expected, result)
	})

	t.Run("offers no tools when the session has no ToolBox", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "hi"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Empty(t, fake.toolLists[0])
	})

	t.Run("replaces the previous session's tools", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "hi"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		first := tools.NewToolBox()
		require.NoError(t, first.Add(llm.Tool{Name: "first"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		second := tools.NewToolBox()
		require.NoError(t, second.Add(llm.Tool{Name: "second"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: first})
		// when
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: second})
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		result := fake.toolLists[0]
		expected := []llm.Tool{{Name: "second"}}
		assert.Equal(t, expected, result)
	})

	t.Run("adds the skill catalog to the system message", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "hi"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "be terse", Skills: skillCollection(t)})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		result := systemContent(t, fake.calls[0])
		assert.True(t, strings.HasPrefix(result, "be terse\n\n"))
		assert.Contains(t, result, "<name>git-release</name>")
	})

	t.Run("leaves the system message alone when the collection is empty", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "hi"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "be terse", Skills: skills.NewCollection()})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "be terse", systemContent(t, fake.calls[0]))
	})

	t.Run("registers the collection's tools in the session ToolBox", func(t *testing.T) {
		// given
		tb := tools.NewToolBox()
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		// when
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb, Skills: skillCollection(t)})
		// then
		result := toolNames(tb)
		expected := []string{"skill_load", "skill_load_file", "skill_execute_file"}
		assert.ElementsMatch(t, expected, result)
	})

	t.Run("offers the skill tools when the session has no ToolBox", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "hi"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", Skills: skillCollection(t)})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		var names []string
		for _, tool := range fake.toolLists[0] {
			names = append(names, tool.Name)
		}
		assert.ElementsMatch(t, []string{"skill_load", "skill_load_file", "skill_execute_file"}, names)
	})

	t.Run("unregisters the previous session's skills", func(t *testing.T) {
		// given
		tb := tools.NewToolBox()
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb, Skills: skillCollection(t)})
		// when
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// then
		assert.Empty(t, toolNames(tb))
	})

	t.Run("sends the restored messages after the system message", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "done"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		call := llm.ToolCall{ID: "c1", Name: "echo", Arguments: map[string]any{"text": "hi"}}
		restored := []llm.Message{
			llm.UserMessage{Content: "hi"},
			llm.AssistantMessage{ToolCalls: []llm.ToolCall{call}},
			llm.ToolMessage{ToolCallID: "c1", ToolName: "echo", Content: "hi"},
			llm.AssistantMessage{Content: "said hi"},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: restored})
		// when
		_, err := agt.Process(t.Context(), "again")
		// then
		require.NoError(t, err)
		result := fake.calls[0]
		expected := append([]llm.Message{llm.SystemMessage{Content: "sys"}}, restored...)
		expected = append(expected, llm.UserMessage{Content: "again"})
		assert.Equal(t, expected, result)
	})

	t.Run("replaces a restored system message with the new prompt", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "done"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		restored := []llm.Message{
			llm.SystemMessage{Content: "old prompt"},
			llm.UserMessage{Content: "hi"},
			llm.AssistantMessage{Content: "hello"},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "new prompt", Messages: restored})
		// when
		_, err := agt.Process(t.Context(), "")
		// then
		require.NoError(t, err)
		result := fake.calls[0]
		expected := []llm.Message{
			llm.SystemMessage{Content: "new prompt"},
			llm.UserMessage{Content: "hi"},
			llm.AssistantMessage{Content: "hello"},
		}
		assert.Equal(t, expected, result)
	})
}

func TestResetSession(t *testing.T) {
	t.Run("returns ErrNoSession before a session has started", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		agt := mustNewTestAgent(t, Config{}, fb)
		// when
		err := agt.ResetSession()
		// then
		assert.ErrorIs(t, err, ErrNoSession)
		assert.Empty(t, fb.events)
	})

	t.Run("succeeds and fires SessionReset after a session has started", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		agt := mustNewTestAgent(t, Config{}, fb)
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		err := agt.ResetSession()
		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"SessionStarted", "SessionReset"}, fb.events)
	})

	t.Run("discards the restored messages", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "done"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		restored := []llm.Message{
			llm.UserMessage{Content: "hi"},
			llm.AssistantMessage{Content: "hello"},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: restored})
		// when
		err := agt.ResetSession()
		// then
		require.NoError(t, err)
		_, err = agt.Process(t.Context(), "again")
		require.NoError(t, err)
		result := fake.calls[0]
		expected := []llm.Message{
			llm.SystemMessage{Content: "sys"},
			llm.UserMessage{Content: "again"},
		}
		assert.Equal(t, expected, result)
	})
}

func TestClose(t *testing.T) {
	t.Run("unregisters the session's skills", func(t *testing.T) {
		// given
		tb := tools.NewToolBox()
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb, Skills: skillCollection(t)})
		// when
		agt.Close()
		// then
		assert.Empty(t, toolNames(tb))
	})

	t.Run("fires the SessionClosed event", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		agt := mustNewTestAgent(t, Config{}, fb)
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		agt.Close()
		// then
		assert.Equal(t, []string{"SessionStarted", "SessionClosed"}, fb.events)
	})
}

func TestMessages(t *testing.T) {
	t.Run("returns nil before a session has started", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		// when
		result := agt.Messages()
		// then
		assert.Nil(t, result)
	})

	t.Run("returns the whole conversation after a round with a tool call", func(t *testing.T) {
		// given
		call := llm.ToolCall{ID: "c1", Name: "echo"}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{call}},
				{Content: "done"},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		_, err := agt.Process(t.Context(), "hi")
		require.NoError(t, err)
		// when
		result := agt.Messages()
		// then
		expected := []llm.Message{
			llm.SystemMessage{Content: "sys"},
			llm.UserMessage{Content: "hi"},
			llm.AssistantMessage{ToolCalls: []llm.ToolCall{call}},
			llm.ToolMessage{ToolCallID: "c1", ToolName: "echo", Content: "ok"},
			llm.AssistantMessage{Content: "done"},
		}
		assert.Equal(t, expected, result)
	})

	t.Run("returns a copy the caller can change freely", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "done"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		result := agt.Messages()
		result[0] = llm.SystemMessage{Content: "changed"}
		// then
		_, err := agt.Process(t.Context(), "hi")
		require.NoError(t, err)
		assert.Equal(t, "sys", systemContent(t, fake.calls[0]))
	})

	t.Run("returns nil after Close", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		agt.Close()
		// when
		result := agt.Messages()
		// then
		assert.Nil(t, result)
	})

	t.Run("resumes in another agent under its own prompt", func(t *testing.T) {
		// given
		first := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "hello"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		source := agentWithLLM(t, first, &recordingFeedback{}, Config{})
		source.StartSession(SessionConfig{Prompt: "old prompt"})
		_, err := source.Process(t.Context(), "hi")
		require.NoError(t, err)
		second := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "welcome back"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		target := agentWithLLM(t, second, &recordingFeedback{}, Config{})
		// when
		target.StartSession(SessionConfig{Prompt: "new prompt", Messages: source.Messages()})
		// then
		_, err = target.Process(t.Context(), "again")
		require.NoError(t, err)
		result := second.calls[0]
		expected := []llm.Message{
			llm.SystemMessage{Content: "new prompt"},
			llm.UserMessage{Content: "hi"},
			llm.AssistantMessage{Content: "hello"},
			llm.UserMessage{Content: "again"},
		}
		assert.Equal(t, expected, result)
	})
}

func TestSessionID(t *testing.T) {
	t.Run("returns empty before a session has started", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		// when
		result := agt.SessionID()
		// then
		assert.Empty(t, result)
	})

	t.Run("returns a new token after StartSession", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		result := agt.SessionID()
		// then
		assert.True(t, token.Valid(result))
	})

	t.Run("returns SessionConfig.ID when it is set", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		agt.StartSession(SessionConfig{Prompt: "sys", ID: "my-session"})
		// when
		result := agt.SessionID()
		// then
		assert.Equal(t, "my-session", result)
	})

	t.Run("returns a different id for each new session", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		previous := agt.SessionID()
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		result := agt.SessionID()
		// then
		assert.True(t, token.Valid(result))
		assert.NotEqual(t, previous, result)
	})

	t.Run("returns a new token after ResetSession", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		agt.StartSession(SessionConfig{Prompt: "sys", ID: "my-session"})
		require.NoError(t, agt.ResetSession())
		// when
		result := agt.SessionID()
		// then
		assert.True(t, token.Valid(result))
		assert.NotEqual(t, "my-session", result)
	})

	t.Run("stays empty when ResetSession has no session", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		require.ErrorIs(t, agt.ResetSession(), ErrNoSession)
		// when
		result := agt.SessionID()
		// then
		assert.Empty(t, result)
	})

	t.Run("returns empty after Close", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		agt.Close()
		// when
		result := agt.SessionID()
		// then
		assert.Empty(t, result)
	})
}

func failingCompactionAgent(t testing.TB, fb Feedback) *Agent {
	t.Helper()

	agt := agentWithLLM(t, &fakeLLM{chatErr: errors.New("boom")}, fb, Config{})
	agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
		llm.UserMessage{Content: "u1"}, llm.AssistantMessage{Content: "a1"},
		llm.UserMessage{Content: "u2"}, llm.AssistantMessage{Content: "a2"},
		llm.UserMessage{Content: "u3"}, llm.AssistantMessage{Content: "a3"},
	}})

	return agt
}

func TestSetFeedback(t *testing.T) {
	t.Run("routes later events to the new sink, not the old one", func(t *testing.T) {
		// given
		old := &recordingFeedback{}
		replacement := &recordingFeedback{}
		agt := mustNewTestAgent(t, Config{}, old)
		// when
		agt.SetFeedback(replacement)
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// then
		assert.Empty(t, old.events)
		assert.Equal(t, []string{"SessionStarted"}, replacement.events)
	})

	t.Run("keeps the existing sink when fb is nil", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		agt := mustNewTestAgent(t, Config{}, fb)
		// when
		agt.SetFeedback(nil)
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// then
		assert.Equal(t, []string{"SessionStarted"}, fb.events)
	})
}

func TestProcess(t *testing.T) {
	t.Run("names the agent's model and effort on every model call of the round", func(t *testing.T) {
		// given
		expected := []llm.ChatRequest{
			{Model: "m1", Effort: llm.EffortMedium},
			{Model: "m1", Effort: llm.EffortMedium},
		}
		fake := &fakeLLM{replies: []*llm.AssistantMessage{
			{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "missing"}}},
			{Content: "done"},
		}}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Model: "m1", Effort: llm.EffortMedium})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		result := fn.Map(fake.requests, func(r llm.ChatRequest) llm.ChatRequest {
			return llm.ChatRequest{Model: r.Model, Effort: r.Effort}
		})
		assert.Equal(t, expected, result)
	})

	t.Run("returns ErrNoSession when no session has started", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrNoSession)
	})

	t.Run("returns ErrNoSession after the session is closed", func(t *testing.T) {
		// given
		agt := mustNewTestAgent(t, Config{}, &recordingFeedback{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		agt.Close()
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrNoSession)
	})

	t.Run("returns the final reply with token usage", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "hello", Stats: llm.Stats{PromptTokens: 10, OutputTokens: 5, TotalTokens: 15}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "hello", result.Content)
		assert.Equal(t, 15, result.Metadata.TotalTokens)
		assert.Equal(t, 0, result.Metadata.Iterations)
	})

	t.Run("surfaces the model's stop reason in the metadata", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "cut short", StopReason: "max_tokens"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "max_tokens", result.Metadata.StopReason)
	})

	t.Run("reports the final reply's model and effort in the metadata", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "done", Model: "m1", Effort: llm.EffortLow}},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "m1", result.Metadata.Model)
		assert.Equal(t, llm.EffortLow, result.Metadata.Effort)
	})

	t.Run("copies the cache-read tokens into the metadata", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "hello", Stats: llm.Stats{PromptTokens: 100, CacheReadTokens: 80, TotalTokens: 110}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		expected := 80
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result.Metadata.CacheReadTokens)
	})

	t.Run("runs requested tools and feeds the results back", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo", Arguments: map[string]any{"text": "hi"}}}},
				{Content: "done", Stats: llm.Stats{TotalTokens: 20}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "done", result.Content)
		assert.Equal(t, 1, result.Metadata.ToolCalls)
		assert.Equal(t, 1, result.Metadata.Iterations)
		assert.Equal(t, []string{"echo"}, fb.tools)
		assert.Equal(t, []map[string]any{{"text": "hi"}}, fb.toolArgs)
	})

	t.Run("counts the tool calls of every iteration", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo"}, {ID: "c2", Name: "echo"}}},
				{ToolCalls: []llm.ToolCall{{ID: "c3", Name: "echo"}}},
				{Content: "done"},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, 3, result.Metadata.ToolCalls)
		assert.Equal(t, 2, result.Metadata.Iterations)
	})

	t.Run("fires TokensUsed for each response, the final one included", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo"}}, Stats: llm.Stats{PromptTokens: 10, OutputTokens: 5, TotalTokens: 15}},
				{ToolCalls: []llm.ToolCall{{ID: "c2", Name: "echo"}}, Stats: llm.Stats{PromptTokens: 20, OutputTokens: 10, TotalTokens: 30}},
				{Content: "done", Stats: llm.Stats{TotalTokens: 20}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, []int{15, 30, 20}, fb.stats)
		assert.Equal(t, []string{"SessionStarted", "TokensUsed", "ToolCalled", "ToolReturned", "TokensUsed", "ToolCalled", "ToolReturned", "TokensUsed"}, fb.events)
	})

	t.Run("passes each response's cache-read tokens to TokensUsed", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo"}}, Stats: llm.Stats{PromptTokens: 10, CacheReadTokens: 4, TotalTokens: 15}},
				{ToolCalls: []llm.ToolCall{{ID: "c2", Name: "echo"}}, Stats: llm.Stats{PromptTokens: 20, CacheReadTokens: 8, TotalTokens: 30}},
				{Content: "done", Stats: llm.Stats{CacheReadTokens: 2, TotalTokens: 20}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		expected := []int{4, 8, 2}
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, fb.cached)
	})

	t.Run("fires InterimTextReceived before TokensUsed for text sent with tool calls", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "Let me check", ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo"}}},
				{Content: "done"},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"Let me check"}, fb.interim)
		assert.Equal(t, []string{"SessionStarted", "InterimTextReceived", "TokensUsed", "ToolCalled", "ToolReturned", "TokensUsed"}, fb.events)
	})

	t.Run("does not fire InterimTextReceived when tool calls come without text", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo"}}},
				{Content: "done"},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Empty(t, fb.interim)
	})

	t.Run("does not fire InterimTextReceived for the final answer", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "done"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "done", result.Content)
		assert.Empty(t, fb.interim)
	})

	t.Run("fires ToolReturned with the tool's result after the call", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo", Arguments: map[string]any{"text": "hi"}}}},
				{Content: "done", Stats: llm.Stats{TotalTokens: 20}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) {
			return "ok", nil
		}))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		require.Len(t, fb.returns, 1)
		assert.Equal(t, "echo", fb.returns[0].tool)
		assert.Equal(t, "ok", fb.returns[0].result)
		assert.NoError(t, fb.returns[0].err)
		assert.Positive(t, fb.returns[0].elapsed)
	})

	t.Run("fires ToolReturned with the error and no result when the tool fails", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "boom"}}},
				{Content: "done", Stats: llm.Stats{TotalTokens: 20}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "boom"}, func(context.Context, map[string]any) (string, error) {
			return "", errors.New("nope")
		}))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		require.Len(t, fb.returns, 1)
		assert.Equal(t, "boom", fb.returns[0].tool)
		assert.Empty(t, fb.returns[0].result)
		assert.ErrorContains(t, fb.returns[0].err, "nope")
	})

	t.Run("fires ToolReturned after the ToolCalled with the same id", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{
					{ID: "c1", Name: "echo"},
					{ID: "c2", Name: "echo"},
				}},
				{Content: "done", Stats: llm.Stats{TotalTokens: 20}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) {
			return "ok", nil
		}))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		require.ElementsMatch(t, []string{"called c1", "returned c1", "called c2", "returned c2"}, fb.toolEvents)
		assert.Less(t, slices.Index(fb.toolEvents, "called c1"), slices.Index(fb.toolEvents, "returned c1"))
		assert.Less(t, slices.Index(fb.toolEvents, "called c2"), slices.Index(fb.toolEvents, "returned c2"))
	})

	t.Run("passes each tool call's id to ToolCalled and ToolReturned", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{
					{ID: "call-1", Name: "read_file", Arguments: map[string]any{"path": "go.mod"}},
					{ID: "call-2", Name: "read_file", Arguments: map[string]any{"path": "README.md"}},
				}},
				{Content: "done", Stats: llm.Stats{TotalTokens: 20}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "read_file"}, func(context.Context, map[string]any) (string, error) {
			return "content", nil
		}))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "read both files")
		// then
		require.NoError(t, err)
		expected := []string{"call-1", "call-2"}
		assert.ElementsMatch(t, expected, fb.callIDs)
		assert.ElementsMatch(t, expected, fn.Map(fb.returns, func(r toolReturn) string { return r.callID }))
	})

	t.Run("runs the tool calls of one response at the same time", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		agt := agentWithLLM(t, twoReviewsLLM(), fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: meetingToolBox(t, 0)})
		// when
		_, err := agt.Process(t.Context(), "review both packages")
		// then
		require.NoError(t, err)
		require.Len(t, fb.returns, 2)
		assert.NoError(t, fb.returns[0].err)
		assert.NoError(t, fb.returns[1].err)
	})

	t.Run("returns the tool results in call order when a later call finishes first", func(t *testing.T) {
		// given
		lastDone := make(chan struct{})
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "review"}, func(_ context.Context, args map[string]any) (string, error) {
			if args["package"] == "llm" {
				close(lastDone)
				return "llm is fine", nil
			}

			select {
			case <-lastDone:
				return "agent is fine", nil
			case <-time.After(time.Second):
				return "", errors.New("the other call did not finish")
			}
		}))
		agt := agentWithLLM(t, twoReviewsLLM(), &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "review both packages")
		// then
		require.NoError(t, err)
		expected := []llm.Message{
			llm.ToolMessage{ToolCallID: "call-1", ToolName: "review", Content: "agent is fine"},
			llm.ToolMessage{ToolCallID: "call-2", ToolName: "review", Content: "llm is fine"},
		}
		result := agt.Messages()
		require.Len(t, result, 6)
		assert.Equal(t, expected, result[3:5])
	})

	t.Run("reports ToolDuration as the time the round waited for tools", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		agt := agentWithLLM(t, twoReviewsLLM(), fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: meetingToolBox(t, 20*time.Millisecond)})
		// when
		result, err := agt.Process(t.Context(), "review both packages")
		// then
		require.NoError(t, err)
		require.Len(t, fb.returns, 2)
		assert.GreaterOrEqual(t, result.Metadata.ToolDuration, 20*time.Millisecond)
		assert.Less(t, result.Metadata.ToolDuration, fb.returns[0].elapsed+fb.returns[1].elapsed)
	})

	t.Run("returns ErrMaxIterations when the iteration cap is reached", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{Name: "echo"}}},
				{ToolCalls: []llm.ToolCall{{Name: "echo"}}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{MaxIterations: 2})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrMaxIterations)
	})

	t.Run("propagates an error from the model", func(t *testing.T) {
		// given
		fake := &fakeLLM{chatErr: errors.New("boom")}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		assert.Nil(t, result)
		assert.ErrorContains(t, err, "boom")
	})

	t.Run("replaces a message whose first model call failed", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "Madrid"}}, chatErr: errors.New("service unavailable")}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		_, err := agt.Process(t.Context(), "What is the capital of Spain?")
		require.Error(t, err)
		fake.chatErr = nil
		// when
		_, err = agt.Process(t.Context(), "What is the capital of Spain?")
		// then
		require.NoError(t, err)
		expected := []llm.Message{
			llm.SystemMessage{Content: "sys"},
			llm.UserMessage{Content: "What is the capital of Spain?"},
			llm.AssistantMessage{Content: "Madrid"},
		}
		assert.Equal(t, expected, agt.Messages())
	})

	t.Run("keeps a message whose first model call failed until the next one", func(t *testing.T) {
		// given
		fake := &fakeLLM{chatErr: errors.New("service unavailable")}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		_, err := agt.Process(t.Context(), "What is the capital of Spain?")
		// then
		require.Error(t, err)
		expected := []llm.Message{
			llm.SystemMessage{Content: "sys"},
			llm.UserMessage{Content: "What is the capital of Spain?"},
		}
		assert.Equal(t, expected, agt.Messages())
	})

	t.Run("sends the failed message again when the input is empty", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "Madrid"}}, chatErr: errors.New("service unavailable")}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		_, err := agt.Process(t.Context(), "What is the capital of Spain?")
		require.Error(t, err)
		fake.chatErr = nil
		// when
		_, err = agt.Process(t.Context(), "")
		// then
		require.NoError(t, err)
		expected := []llm.Message{
			llm.SystemMessage{Content: "sys"},
			llm.UserMessage{Content: "What is the capital of Spain?"},
		}
		assert.Equal(t, expected, fake.calls[0])
	})

	t.Run("continues the failed round when the input is empty", func(t *testing.T) {
		// given
		reply := llm.AssistantMessage{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "deploy"}}}
		fake := &fakeLLM{replies: []*llm.AssistantMessage{&reply, {Content: "done"}}}
		tb := tools.NewToolBox()
		deploys := 0
		deploy := func(context.Context, map[string]any) (string, error) {
			deploys++
			fake.chatErr = errors.New("decoding tool call arguments")
			return "deployed", nil
		}
		require.NoError(t, tb.Add(llm.Tool{Name: "deploy"}, deploy))
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		_, err := agt.Process(t.Context(), "Deploy it")
		require.Error(t, err)
		fake.chatErr = nil
		// when
		result, err := agt.Process(t.Context(), "")
		// then
		require.NoError(t, err)
		assert.Equal(t, "done", result.Content)
		assert.Equal(t, 1, deploys)
	})

	t.Run("keeps the round's messages when a later model call failed", func(t *testing.T) {
		// given
		reply := llm.AssistantMessage{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "deploy"}}}
		fake := &fakeLLM{replies: []*llm.AssistantMessage{&reply, {Content: "done"}}}
		tb := tools.NewToolBox()
		deploy := func(context.Context, map[string]any) (string, error) {
			fake.chatErr = errors.New("service unavailable")
			return "deployed", nil
		}
		require.NoError(t, tb.Add(llm.Tool{Name: "deploy"}, deploy))
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		_, err := agt.Process(t.Context(), "Deploy it")
		require.Error(t, err)
		fake.chatErr = nil
		// when
		_, err = agt.Process(t.Context(), "Is it deployed?")
		// then
		require.NoError(t, err)
		expected := []llm.Message{
			llm.SystemMessage{Content: "sys"},
			llm.UserMessage{Content: "Deploy it"},
			reply,
			llm.ToolMessage{ToolCallID: "c1", ToolName: "deploy", Content: "deployed"},
			llm.UserMessage{Content: "Is it deployed?"},
			llm.AssistantMessage{Content: "done"},
		}
		assert.Equal(t, expected, agt.Messages())
	})

	for name, restart := range map[string]func(*Agent){
		"StartSession": func(agt *Agent) { agt.StartSession(SessionConfig{Prompt: "sys"}) },
		"ResetSession": func(agt *Agent) { _ = agt.ResetSession() },
	} {
		t.Run("keeps the system message after a failed call and "+name, func(t *testing.T) {
			// given
			fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "hello"}}, chatErr: errors.New("service unavailable")}
			agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
			agt.StartSession(SessionConfig{Prompt: "sys"})
			_, err := agt.Process(t.Context(), "hi")
			require.Error(t, err)
			fake.chatErr = nil
			restart(agt)
			// when
			_, err = agt.Process(t.Context(), "hi again")
			// then
			require.NoError(t, err)
			expected := []llm.Message{
				llm.SystemMessage{Content: "sys"},
				llm.UserMessage{Content: "hi again"},
			}
			assert.Equal(t, expected, fake.calls[0])
		})
	}

	t.Run("compacts after a round that failed past the threshold", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "a1", Stats: llm.Stats{TotalTokens: 100}},
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "read"}}, Stats: llm.Stats{TotalTokens: 950}},
				{Content: "SUMMARY"},
				{Content: "done"},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		read := func(context.Context, map[string]any) (string, error) {
			fake.chatErr = errors.New("context length exceeded")
			return "a long file", nil
		}
		require.NoError(t, tb.Add(llm.Tool{Name: "read"}, read))
		agt := agentWithLLM(t, fake, fb, Config{CompactionThresholdPercent: 90})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		_, err := agt.Process(t.Context(), "u1")
		require.NoError(t, err)
		_, err = agt.Process(t.Context(), "u2")
		require.Error(t, err)
		fake.chatErr = nil
		// when
		result, err := agt.Process(t.Context(), "u3")
		// then
		require.NoError(t, err)
		assert.Equal(t, "done", result.Content)
		assert.Contains(t, fb.events, "ContextCompacted")
	})

	t.Run("returns the reply that crosses the threshold without compacting", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "a1", Stats: llm.Stats{TotalTokens: 100}},
				{Content: "a2", Stats: llm.Stats{TotalTokens: 100}},
				{Content: "a3", Stats: llm.Stats{TotalTokens: 950}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, fb, Config{CompactionThresholdPercent: 90})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		_, err := agt.Process(t.Context(), "u1")
		require.NoError(t, err)
		_, err = agt.Process(t.Context(), "u2")
		require.NoError(t, err)
		// when
		result, err := agt.Process(t.Context(), "u3")
		// then
		require.NoError(t, err)
		assert.Equal(t, "a3", result.Content)
		assert.NotContains(t, fb.events, "ContextCompacted")
		assert.Equal(t, 3, fake.chatCalls)
	})

	t.Run("compacts at the start of the round after a tool round crosses the threshold", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "a1", Stats: llm.Stats{TotalTokens: 100}},
				{Content: "a2", Stats: llm.Stats{TotalTokens: 100}},
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo"}}, Stats: llm.Stats{TotalTokens: 400}},
				{Content: "a3", Stats: llm.Stats{TotalTokens: 950}},
				{Content: "SUMMARY"},
				{Content: "done"},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		agt := agentWithLLM(t, fake, fb, Config{CompactionThresholdPercent: 90})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		_, err := agt.Process(t.Context(), "u1")
		require.NoError(t, err)
		_, err = agt.Process(t.Context(), "u2")
		require.NoError(t, err)
		_, err = agt.Process(t.Context(), "u3")
		require.NoError(t, err)
		// when
		result, err := agt.Process(t.Context(), "u4")
		// then
		require.NoError(t, err)
		assert.Equal(t, "done", result.Content)
		assert.Equal(t, []string{"echo"}, fb.tools)
		assert.Contains(t, fb.events, "ContextCompacted")
		assert.Equal(t, 6, fake.chatCalls)
	})

	t.Run("summarizes without repeating the system prompt", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "a1", Stats: llm.Stats{TotalTokens: 100}},
				{Content: "a2", Stats: llm.Stats{TotalTokens: 100}},
				{Content: "a3", Stats: llm.Stats{TotalTokens: 950}},
				{Content: "SUMMARY"},
				{Content: "a4"},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, fb, Config{CompactionThresholdPercent: 90})
		agt.StartSession(SessionConfig{Prompt: "the-session-prompt"})
		// when
		_, err1 := agt.Process(t.Context(), "u1")
		_, err2 := agt.Process(t.Context(), "u2")
		_, err3 := agt.Process(t.Context(), "u3")
		_, err4 := agt.Process(t.Context(), "u4")
		// then
		require.NoError(t, err1)
		require.NoError(t, err2)
		require.NoError(t, err3)
		require.NoError(t, err4)
		require.Contains(t, fb.events, "ContextCompacted")
		require.Len(t, fake.calls, 5)
		summaryCall := fake.calls[3]
		require.Len(t, summaryCall, 2)
		assert.Equal(t, llm.SystemMessage{Content: summarySystemPrompt}, summaryCall[0])
		transcript := summaryCall[1].(llm.UserMessage)
		assert.NotContains(t, transcript.Content, "the-session-prompt")
	})

	t.Run("feeds a failing tool's error back to the model and continues", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "boom"}}},
				{Content: "recovered", Stats: llm.Stats{TotalTokens: 5}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "boom"}, func(context.Context, map[string]any) (string, error) {
			return "", errors.New("kaboom")
		}))
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		result, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "recovered", result.Content)
		assert.Equal(t, 1, result.Metadata.ToolCalls)
		sent := fake.calls[1]
		toolMsg, ok := sent[len(sent)-1].(llm.ToolMessage)
		require.True(t, ok)
		assert.Equal(t, "c1", toolMsg.ToolCallID)
		assert.Contains(t, toolMsg.Content, "kaboom")
	})

	t.Run("compacts with the context window of the model set by ChangeModel", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "a1", Stats: llm.Stats{TotalTokens: 100}},
				{Content: "a2", Stats: llm.Stats{TotalTokens: 100}},
				{Content: "a3", Stats: llm.Stats{TotalTokens: 950}},
				{Content: "SUMMARY"},
				{Content: "a4"},
			},
			info: &llm.ModelInfo{ContextSize: 100000},
		}
		agt := agentWithLLM(t, fake, fb, Config{CompactionThresholdPercent: 90})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		_, err1 := agt.Process(t.Context(), "u1")
		_, err2 := agt.Process(t.Context(), "u2")
		_, err3 := agt.Process(t.Context(), "u3")
		require.NoError(t, err1)
		require.NoError(t, err2)
		require.NoError(t, err3)
		fake.info = &llm.ModelInfo{ContextSize: 1000}
		_, err := agt.ChangeModel(t.Context(), "small-model")
		require.NoError(t, err)
		// when
		_, err = agt.Process(t.Context(), "u4")
		// then
		require.NoError(t, err)
		assert.Contains(t, fb.events, "ContextCompacted")
	})

	t.Run("skips compaction when the context size is unknown", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "a3", Stats: llm.Stats{TotalTokens: 9999}},
				{Content: "a4"},
			},
			info: &llm.ModelInfo{ContextSize: 0},
		}
		fb := &recordingFeedback{}
		agt := agentWithLLM(t, fake, fb, Config{CompactionThresholdPercent: 1})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
			llm.UserMessage{Content: "u1"}, llm.AssistantMessage{Content: "a1"},
			llm.UserMessage{Content: "u2"}, llm.AssistantMessage{Content: "a2"},
		}})
		_, err := agt.Process(t.Context(), "u3")
		require.NoError(t, err)
		// when
		result, err := agt.Process(t.Context(), "u4")
		// then
		require.NoError(t, err)
		assert.Equal(t, "a4", result.Content)
		assert.NotContains(t, fb.events, "ContextCompacted")
		assert.Equal(t, 2, fake.chatCalls)
	})

	t.Run("sends the interceptor's text to the model as the user message", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		interceptor := func(_ context.Context, _ []llm.Message, userInput string) Interception {
			return Interception{Text: userInput + " with advice"}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		expected := llm.UserMessage{Content: "hi with advice"}
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		require.Len(t, fake.calls, 1)
		assert.Equal(t, expected, fake.calls[0][len(fake.calls[0])-1])
	})

	t.Run("sends the original text when the interceptor returns empty", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		interceptor := func(context.Context, []llm.Message, string) Interception { return Interception{} }
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		expected := llm.UserMessage{Content: "hi"}
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		require.Len(t, fake.calls, 1)
		assert.Equal(t, expected, fake.calls[0][len(fake.calls[0])-1])
	})

	t.Run("keeps the interceptor's text in the conversation", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		interceptor := func(_ context.Context, _ []llm.Message, userInput string) Interception {
			return Interception{Text: userInput + " with advice"}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		_, err := agt.Process(t.Context(), "hi")
		require.NoError(t, err)
		expected := llm.UserMessage{Content: "hi with advice"}
		// when
		result := agt.Messages()
		// then
		require.Len(t, result, 3)
		assert.Equal(t, expected, result[1])
	})

	t.Run("passes the user's text and the context to the interceptor", func(t *testing.T) {
		// given
		type ctxKey string
		key := ctxKey("k")
		ctx := context.WithValue(t.Context(), key, "v")
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		var gotInput string
		var gotValue any
		interceptor := func(ctx context.Context, _ []llm.Message, userInput string) Interception {
			gotInput = userInput
			gotValue = ctx.Value(key)
			return Interception{}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		_, err := agt.Process(ctx, "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "hi", gotInput)
		assert.Equal(t, "v", gotValue)
	})

	t.Run("passes the conversation before the new message to the interceptor", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "first"}, {Content: "second"}}}
		var result []llm.Message
		interceptor := func(_ context.Context, history []llm.Message, _ string) Interception {
			result = history
			return Interception{}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		_, err := agt.Process(t.Context(), "hi")
		require.NoError(t, err)
		expected := agt.Messages()
		// when
		_, err = agt.Process(t.Context(), "again")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
	})

	t.Run("keeps its own conversation when the interceptor changes the history", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		interceptor := func(_ context.Context, history []llm.Message, _ string) Interception {
			history[0] = llm.UserMessage{Content: "changed"}
			return Interception{}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		expected := agt.Messages()[0]
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, agt.Messages()[0])
	})

	t.Run("does not call the interceptor when the user text is empty", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		calls := 0
		interceptor := func(context.Context, []llm.Message, string) Interception {
			calls++
			return Interception{Text: "advice"}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		_, err := agt.Process(t.Context(), "")
		// then
		require.NoError(t, err)
		assert.Equal(t, 0, calls)
	})

	t.Run("calls the interceptor once per round, not once per model call", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo"}}},
				{Content: "done"},
			},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		calls := 0
		interceptor := func(context.Context, []llm.Message, string) Interception {
			calls++
			return Interception{}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		expected := 1
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		require.Equal(t, 2, fake.chatCalls)
		assert.Equal(t, expected, calls)
	})

	t.Run("uses the interceptor's model and effort for every model call of the round", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo"}}},
				{Content: "done"},
			},
		}
		tb := tools.NewToolBox()
		require.NoError(t, tb.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) { return "ok", nil }))
		interceptor := func(context.Context, []llm.Message, string) Interception {
			return Interception{Model: "m2", Effort: llm.EffortMax}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Model: "m1", Effort: llm.EffortLow, Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: tb})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		require.Len(t, fake.requests, 2)
		for _, result := range fake.requests {
			assert.Equal(t, "m2", result.Model)
			assert.Equal(t, llm.EffortMax, result.Effort)
		}
	})

	t.Run("uses the agent's own model and effort again when the next message names none", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "first"}, {Content: "second"}}}
		interceptions := []Interception{{Model: "m2", Effort: llm.EffortMax}, {}}
		interceptor := func(context.Context, []llm.Message, string) Interception {
			next := interceptions[0]
			interceptions = interceptions[1:]
			return next
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Model: "m1", Effort: llm.EffortLow, Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		_, err := agt.Process(t.Context(), "hi")
		require.NoError(t, err)
		// when
		_, err = agt.Process(t.Context(), "again")
		// then
		require.NoError(t, err)
		require.Len(t, fake.requests, 2)
		assert.Equal(t, "m2", fake.requests[0].Model)
		assert.Equal(t, llm.EffortMax, fake.requests[0].Effort)
		assert.Equal(t, "m1", fake.requests[1].Model)
		assert.Equal(t, llm.EffortLow, fake.requests[1].Effort)
	})

	t.Run("does not change the agent's own model and effort", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		interceptor := func(context.Context, []llm.Message, string) Interception {
			return Interception{Model: "m2", Effort: llm.EffortMax}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Model: "m1", Effort: llm.EffortLow, Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		_, err := agt.Process(t.Context(), "hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "m1", agt.ModelInfo().Name)
		assert.Equal(t, llm.EffortLow, agt.Effort())
	})

	t.Run("uses the agent's own value for what the interceptor does not name", func(t *testing.T) {
		tests := []struct {
			name           string
			interception   Interception
			expectedModel  string
			expectedEffort llm.Effort
		}{
			{name: "model", interception: Interception{Model: "m2"}, expectedModel: "m2", expectedEffort: llm.EffortLow},
			{name: "effort", interception: Interception{Effort: llm.EffortOff}, expectedModel: "m1", expectedEffort: llm.EffortOff},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// given
				fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
				interceptor := func(context.Context, []llm.Message, string) Interception { return tc.interception }
				agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Model: "m1", Effort: llm.EffortLow, Interceptor: interceptor})
				agt.StartSession(SessionConfig{Prompt: "sys"})
				// when
				_, err := agt.Process(t.Context(), "hi")
				// then
				require.NoError(t, err)
				require.Len(t, fake.requests, 1)
				assert.Equal(t, tc.expectedModel, fake.requests[0].Model)
				assert.Equal(t, tc.expectedEffort, fake.requests[0].Effort)
			})
		}
	})

	t.Run("does not look up the interceptor's model for the first message", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "done"}}}
		interceptor := func(context.Context, []llm.Message, string) Interception {
			return Interception{Model: "large"}
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Model: "own", Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys"})
		// when
		_, err := agt.Process(t.Context(), "u1")
		// then
		require.NoError(t, err)
		expected := []string{"own"}
		assert.Equal(t, expected, fake.lookups)
	})

	t.Run("compacts against the window of the interceptor's model, which writes the summary", func(t *testing.T) {
		tests := []struct {
			name     string
			model    string
			tokens   int
			expected []string
		}{
			{name: "bigger window not full", model: "large", tokens: 300, expected: []string{"large"}},
			{name: "bigger window full", model: "large", tokens: 900, expected: []string{"large", "large"}},
			{name: "smaller window full", model: "small", tokens: 90, expected: []string{"small", "small"}},
			{name: "no model named", model: "", tokens: 190, expected: []string{"own", "own"}},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// given
				fake := &fakeLLM{
					replies: []*llm.AssistantMessage{{Content: "first"}, {Content: "second"}},
					sizes:   map[string]int{"small": 100, "own": 200, "large": 1000},
				}
				interceptor := func(context.Context, []llm.Message, string) Interception {
					return Interception{Model: tc.model, Effort: llm.EffortMax}
				}
				agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Model: "own", Effort: llm.EffortLow, Interceptor: interceptor})
				agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
					llm.UserMessage{Content: "u1"}, llm.AssistantMessage{Content: "a1"},
					llm.UserMessage{Content: "u2"}, llm.AssistantMessage{Content: "a2"},
					llm.UserMessage{Content: "u3"}, llm.AssistantMessage{Content: "a3", Stats: llm.Stats{TotalTokens: tc.tokens}},
				}})
				// when
				_, err := agt.Process(t.Context(), "u4")
				// then
				require.NoError(t, err)
				result := make([]string, 0, len(fake.requests))
				for _, request := range fake.requests {
					result = append(result, request.Model)
					assert.Equal(t, llm.EffortMax, request.Effort)
				}
				assert.Equal(t, tc.expected, result)
			})
		}
	})

	t.Run("passes the whole conversation to the interceptor before compacting it", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "SUMMARY"}, {Content: "done"}},
			info:    &llm.ModelInfo{ContextSize: 100},
		}
		var result []llm.Message
		interceptor := func(_ context.Context, history []llm.Message, _ string) Interception {
			result = history
			return Interception{}
		}
		fb := &recordingFeedback{}
		agt := agentWithLLM(t, fake, fb, Config{Interceptor: interceptor})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
			llm.UserMessage{Content: "u1"}, llm.AssistantMessage{Content: "a1"},
			llm.UserMessage{Content: "u2"}, llm.AssistantMessage{Content: "a2"},
			llm.UserMessage{Content: "u3"}, llm.AssistantMessage{Content: "a3", Stats: llm.Stats{TotalTokens: 90}},
		}})
		expected := agt.Messages()
		// when
		_, err := agt.Process(t.Context(), "u4")
		// then
		require.NoError(t, err)
		assert.Contains(t, fb.events, "ContextCompacted")
		assert.Equal(t, expected, result)
	})
}

const anthropicThinkingReply = `data: {"type":"message_start","message":{"usage":{"input_tokens":10}}}

data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"signed-thinking"}}

data: {"type":"content_block_stop","index":0}

data: {"type":"content_block_start","index":1,"content_block":{"type":"text","text":"the answer"}}

data: {"type":"content_block_stop","index":1}

data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}

data: {"type":"message_stop"}

`

func anthropicAgent(t testing.TB) (*Agent, *[]string) {
	t.Helper()

	var requests []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"max_input_tokens":200000}`)
			return
		}

		body, _ := io.ReadAll(r.Body)
		requests = append(requests, string(body))
		_, _ = io.WriteString(w, anthropicThinkingReply)
	}))
	t.Cleanup(server.Close)

	client, err := llm.New(llm.Config{Provider: llm.ProviderAnthropic, APIKey: "key", BaseURL: server.URL})
	require.NoError(t, err)
	agt, err := New(t.Context(), Config{Model: "claude-opus-5-6"}, client)
	require.NoError(t, err)

	return agt, &requests
}

func TestThinkingReplay(t *testing.T) {
	t.Run("keeps the thinking while the prompt and the tools stay the same", func(t *testing.T) {
		// given
		agt, requests := anthropicAgent(t)
		toolBox := tools.NewToolBox()
		addTool(t, toolBox, "get_weather")
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: toolBox})
		_, err1 := agt.Process(t.Context(), "u1")
		require.NoError(t, err1)
		// when
		_, err := agt.Process(t.Context(), "u2")
		// then
		require.NoError(t, err)
		assert.Contains(t, (*requests)[1], "signed-thinking")
	})

	t.Run("drops the old thinking when the tools change between rounds", func(t *testing.T) {
		// given
		agt, requests := anthropicAgent(t)
		toolBox := tools.NewToolBox()
		agt.StartSession(SessionConfig{Prompt: "sys", ToolBox: toolBox})
		_, err1 := agt.Process(t.Context(), "u1")
		require.NoError(t, err1)
		addTool(t, toolBox, "get_weather")
		// when
		_, err := agt.Process(t.Context(), "u2")
		// then
		require.NoError(t, err)
		result := (*requests)[1]
		assert.NotContains(t, result, "signed-thinking")
		assert.Contains(t, result, "the answer")
	})

	t.Run("drops the thinking of a conversation restored under a new prompt", func(t *testing.T) {
		// given
		agt, requests := anthropicAgent(t)
		agt.StartSession(SessionConfig{Prompt: "sys"})
		_, err1 := agt.Process(t.Context(), "u1")
		require.NoError(t, err1)
		agt.StartSession(SessionConfig{Prompt: "new prompt", Messages: agt.Messages()})
		// when
		_, err := agt.Process(t.Context(), "u2")
		// then
		require.NoError(t, err)
		result := (*requests)[1]
		assert.NotContains(t, result, "signed-thinking")
		assert.Contains(t, result, "the answer")
	})
}

func addTool(t testing.TB, toolBox *tools.ToolBox, name string) {
	t.Helper()

	handler := func(context.Context, map[string]any) (string, error) { return "", nil }
	require.NoError(t, toolBox.Add(llm.Tool{Name: name}, handler))
}

func TestCompactContext(t *testing.T) {
	t.Run("writes the summary with the agent's model and effort", func(t *testing.T) {
		// given
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: "SUMMARY"}}}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{Model: "m1", Effort: llm.EffortLow})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
			llm.UserMessage{Content: "u1"}, llm.AssistantMessage{Content: "a1"},
			llm.UserMessage{Content: "u2"}, llm.AssistantMessage{Content: "a2"},
			llm.UserMessage{Content: "u3"}, llm.AssistantMessage{Content: "a3"},
		}})
		// when
		result, err := agt.CompactContext(t.Context())
		// then
		require.NoError(t, err)
		assert.True(t, result)
		require.Len(t, fake.requests, 1)
		assert.Equal(t, "m1", fake.requests[0].Model)
		assert.Equal(t, llm.EffortLow, fake.requests[0].Effort)
	})

	t.Run("keeps the skill catalog in the system message", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "a1", Stats: llm.Stats{TotalTokens: 10}},
				{Content: "a2", Stats: llm.Stats{TotalTokens: 20}},
				{Content: "SUMMARY"},
				{Content: "a3", Stats: llm.Stats{TotalTokens: 30}},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "be terse", Skills: skillCollection(t)})
		_, err1 := agt.Process(t.Context(), "u1")
		_, err2 := agt.Process(t.Context(), "u2")
		require.NoError(t, err1)
		require.NoError(t, err2)
		// when
		_, err := agt.CompactContext(t.Context())
		_, err3 := agt.Process(t.Context(), "u3")
		// then
		require.NoError(t, err)
		require.NoError(t, err3)
		result := systemContent(t, fake.calls[len(fake.calls)-1])
		assert.Contains(t, result, "<name>git-release</name>")
	})

	t.Run("summarizes the turns restored as pointers", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{
				{Content: "a2", Stats: llm.Stats{TotalTokens: 10}},
				{Content: "a3", Stats: llm.Stats{TotalTokens: 10}},
				{Content: "SUMMARY"},
			},
			info: &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
			&llm.UserMessage{Content: "u1"},
			&llm.AssistantMessage{Content: "a1"},
		}})
		_, err2 := agt.Process(t.Context(), "u2")
		_, err3 := agt.Process(t.Context(), "u3")
		require.NoError(t, err2)
		require.NoError(t, err3)
		// when
		_, err := agt.CompactContext(t.Context())
		// then
		require.NoError(t, err)
		summaryRequest, ok := fake.calls[len(fake.calls)-1][1].(llm.UserMessage)
		require.True(t, ok)
		assert.Contains(t, summaryRequest.Content, "User: u1")
		assert.Contains(t, summaryRequest.Content, "Assistant: a1")
	})

	t.Run("sends the kept turn to Anthropic without its thinking", func(t *testing.T) {
		// given
		agt, requests := anthropicAgent(t)
		agt.StartSession(SessionConfig{Prompt: "sys"})
		_, err1 := agt.Process(t.Context(), "u1")
		_, err2 := agt.Process(t.Context(), "u2")
		require.NoError(t, err1)
		require.NoError(t, err2)
		require.Contains(t, (*requests)[1], "signed-thinking")
		// when
		compacted, err := agt.CompactContext(t.Context())
		_, err3 := agt.Process(t.Context(), "u3")
		// then
		require.NoError(t, err)
		require.NoError(t, err3)
		assert.True(t, compacted)
		result := (*requests)[len(*requests)-1]
		assert.NotContains(t, result, "signed-thinking")
		assert.Contains(t, result, "the answer")
	})

	t.Run("is a no-op when there is no older turn to summarize", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{}
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
			llm.UserMessage{Content: "u1"},
			llm.AssistantMessage{Content: "a1"},
		}})
		before := agt.Messages()
		// when
		result, err := agt.CompactContext(t.Context())
		// then
		require.NoError(t, err)
		assert.False(t, result)
		assert.Equal(t, before, agt.Messages())
		assert.Zero(t, fake.chatCalls)
		assert.NotContains(t, fb.events, "ContextCompacted")
	})

	t.Run("is not repeated by the next round before the model replies again", func(t *testing.T) {
		// given
		fake := &fakeLLM{
			replies: []*llm.AssistantMessage{{Content: "SUMMARY"}, {Content: "a3"}},
			info:    &llm.ModelInfo{ContextSize: 1000},
		}
		agt := agentWithLLM(t, fake, &recordingFeedback{}, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
			llm.UserMessage{Content: "u1"}, llm.AssistantMessage{Content: "a1"},
			llm.UserMessage{Content: "u2"}, llm.AssistantMessage{Content: "a2", Stats: llm.Stats{TotalTokens: 900}},
		}})
		compacted, err := agt.CompactContext(t.Context())
		require.NoError(t, err)
		require.True(t, compacted)
		// when
		result, err := agt.Process(t.Context(), "u3")
		// then
		require.NoError(t, err)
		assert.Equal(t, "a3", result.Content)
		assert.Len(t, fake.requests, 2)
		assert.Contains(t, agt.Messages(), llm.UserMessage{Content: summaryPrefix + "SUMMARY"})
	})

	t.Run("is not repeated by a retry after the model call failed", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{chatErr: errors.New("overloaded"), info: &llm.ModelInfo{ContextSize: 1000}}
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
			llm.UserMessage{Content: summaryPrefix + "SUMMARY"},
			llm.UserMessage{Content: "u2"}, llm.AssistantMessage{Content: "a2", Stats: llm.Stats{TotalTokens: 900}},
		}})
		_, err := agt.Process(t.Context(), "u3")
		require.Error(t, err)
		// when
		_, err = agt.Process(t.Context(), "u3")
		// then
		require.ErrorContains(t, err, "overloaded")
		assert.NotContains(t, fb.events, "ContextCompactionFailed")
	})

	t.Run("leaves the conversation unchanged when the summary is empty", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{replies: []*llm.AssistantMessage{{Content: " \n", StopReason: "max_tokens"}}}
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
			llm.UserMessage{Content: "u1"}, llm.AssistantMessage{Content: "a1"},
			llm.UserMessage{Content: "u2"}, llm.AssistantMessage{Content: "a2"},
		}})
		before := agt.Messages()
		// when
		result, err := agt.CompactContext(t.Context())
		// then
		require.ErrorIs(t, err, ErrEmptySummary)
		assert.False(t, result)
		assert.Equal(t, before, agt.Messages())
		assert.NotContains(t, fb.events, "ContextCompacted")
		assert.ErrorIs(t, fb.compactionErr, ErrEmptySummary)
	})

	t.Run("leaves the conversation unchanged when summarization fails", func(t *testing.T) {
		// given
		fb := &recordingFeedback{}
		fake := &fakeLLM{chatErr: errors.New("summary boom")}
		agt := agentWithLLM(t, fake, fb, Config{})
		agt.StartSession(SessionConfig{Prompt: "sys", Messages: []llm.Message{
			llm.UserMessage{Content: "u1"}, llm.AssistantMessage{Content: "a1"},
			llm.UserMessage{Content: "u2"}, llm.AssistantMessage{Content: "a2"},
			llm.UserMessage{Content: "u3"}, llm.AssistantMessage{Content: "a3"},
		}})
		before := agt.Messages()
		// when
		result, err := agt.CompactContext(t.Context())
		// then
		assert.ErrorContains(t, err, "summary boom")
		assert.False(t, result)
		assert.Equal(t, before, agt.Messages())
		assert.NotContains(t, fb.events, "ContextCompacted")
		assert.ErrorContains(t, fb.compactionErr, "summary boom")
	})
}
