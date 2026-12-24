package subagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jjmrocha/ai-toolkit/agent"
	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/skills"
	"github.com/jjmrocha/ai-toolkit/tools"
	"github.com/jjmrocha/go-algo/fn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testModel     = "test"
	answerReply   = `{"message":{"content":"the answer"},"done":true,"prompt_eval_count":20,"eval_count":10}`
	toolCallReply = `{"message":{"content":"","tool_calls":[{"function":{"name":"echo","arguments":{"text":"hi"}}}]},"done":true,"prompt_eval_count":10,"eval_count":5}`
	errorReply    = `{"error":"boom"}`
	modelInfo     = `{"model_info":{"general.architecture":"test","test.context_length":8192}}`
	notesSkill    = "---\nname: notes\ndescription: Takes notes\n---\nWrite it down.\n"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatTool struct {
	Function struct {
		Name string `json:"name"`
	} `json:"function"`
}

type chatRequest struct {
	Messages []chatMessage `json:"messages"`
	Tools    []chatTool    `json:"tools"`
}

func (r chatRequest) toolNames() []string {
	return fn.Map(r.Tools, func(tool chatTool) string { return tool.Function.Name })
}

type modelServer struct {
	mu       sync.Mutex
	replies  []string
	requests []chatRequest
}

func (s *modelServer) reply(request chatRequest) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = append(s.requests, request)

	reply := s.replies[0]
	if len(s.replies) > 1 {
		s.replies = s.replies[1:]
	}

	return reply
}

func (s *modelServer) chatRequests() []chatRequest {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.requests)
}

type recordingFeedback struct {
	mu         sync.Mutex
	events     []string
	finishErrs []error
	cached     []int
	sessionIDs []string
}

func (f *recordingFeedback) record(sessionID, event string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, event)
	f.sessionIDs = append(f.sessionIDs, sessionID)
}

func (f *recordingFeedback) SubagentStarted(sessionID, agentName string) {
	f.record(sessionID, "started "+agentName)
}

func (f *recordingFeedback) SubagentFinished(sessionID, agentName string, err error) {
	f.record(sessionID, "finished "+agentName)

	f.mu.Lock()
	defer f.mu.Unlock()
	f.finishErrs = append(f.finishErrs, err)
}

func (f *recordingFeedback) ToolCalled(sessionID, agentName, toolName string) {
	f.record(sessionID, "tool "+agentName+" "+toolName)
}

func (f *recordingFeedback) TokensUsed(sessionID, agentName string, totalTokens, cacheReadTokens int) {
	f.record(sessionID, fmt.Sprintf("tokens %s %d", agentName, totalTokens))

	f.mu.Lock()
	defer f.mu.Unlock()
	f.cached = append(f.cached, cacheReadTokens)
}

func (f *recordingFeedback) recordedCached() []int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.cached)
}

func (f *recordingFeedback) recordedSessionIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sessionIDs)
}

func (f *recordingFeedback) recorded() ([]string, []error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.events), slices.Clone(f.finishErrs)
}

func toChatMessages(messages []llm.Message) []chatMessage {
	return fn.Map(messages, func(m llm.Message) chatMessage {
		switch v := m.(type) {
		case llm.SystemMessage:
			return chatMessage{Role: string(v.Role()), Content: v.Content}
		case llm.UserMessage:
			return chatMessage{Role: string(v.Role()), Content: v.Content}
		case llm.AssistantMessage:
			return chatMessage{Role: string(v.Role()), Content: v.Content}
		case llm.ToolMessage:
			return chatMessage{Role: string(v.Role()), Content: v.Content}
		default:
			return chatMessage{Role: string(m.Role())}
		}
	})
}

func newModelServer(t *testing.T, replies ...string) (*llm.LLM, *modelServer) {
	t.Helper()

	recorder := &modelServer{replies: replies}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path != "/api/chat" {
			_, _ = io.WriteString(w, modelInfo)
			return
		}

		var request chatRequest

		_ = json.NewDecoder(r.Body).Decode(&request)

		_, _ = io.WriteString(w, recorder.reply(request))
	}))
	t.Cleanup(server.Close)

	model, err := llm.New(llm.Config{Provider: llm.ProviderOllama, BaseURL: server.URL})
	require.NoError(t, err)

	return model, recorder
}

func newEchoToolBox(t *testing.T, calls *[]map[string]any) *tools.ToolBox {
	t.Helper()

	echoTool := llm.Tool{
		Name:        "echo",
		Description: "Echoes text",
		Schema:      tools.NewObjectBuilder().String("text", "the text", true).Build(),
	}

	toolBox := tools.NewToolBox()

	err := toolBox.Add(echoTool, func(_ context.Context, args map[string]any) (string, error) {
		*calls = append(*calls, args)
		return "echoed", nil
	})
	require.NoError(t, err)

	return toolBox
}

func newMeetingToolBox(t *testing.T, parties int) *tools.ToolBox {
	t.Helper()

	var arrived sync.WaitGroup

	arrived.Add(parties)

	everyoneArrived := make(chan struct{})

	go func() {
		arrived.Wait()
		close(everyoneArrived)
	}()

	echoTool := llm.Tool{Name: "echo", Schema: tools.NewObjectBuilder().Build()}
	toolBox := tools.NewToolBox()

	err := toolBox.Add(echoTool, func(ctx context.Context, _ map[string]any) (string, error) {
		arrived.Done()

		select {
		case <-everyoneArrived:
			return "echoed", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	require.NoError(t, err)

	return toolBox
}

func runAtTheSameTime(t *testing.T, manager *Manager, name string, prompts ...string) ([]string, []error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	answers := make([]string, len(prompts))
	errs := make([]error, len(prompts))

	var group sync.WaitGroup

	for i, prompt := range prompts {
		group.Go(func() {
			answers[i], errs[i] = manager.Run(ctx, name, prompt)
		})
	}

	group.Wait()

	return answers, errs
}

func newNotesSkills(t *testing.T) *skills.Collection {
	t.Helper()

	path := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(path, "SKILL.md"), []byte(notesSkill), 0o600))

	collection := skills.NewCollection()
	require.NoError(t, collection.Add(path))

	return collection
}

func TestNewManager(t *testing.T) {
	t.Run("returns a manager with no agents", func(t *testing.T) {
		// when
		result := NewManager()
		// then
		require.NotNil(t, result)
		assert.Empty(t, result.Agents())
	})
}

func TestManagerRegister(t *testing.T) {
	t.Run("rejects an empty name and registers nothing", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, answerReply)
		manager := NewManager()
		// when
		err := manager.Register(Config{Description: "Finds code", LLM: model, Agent: agent.Config{Model: testModel}})
		// then
		assert.ErrorIs(t, err, ErrNoName)
		assert.Empty(t, manager.Agents())
	})

	t.Run("accepts a config with only a name, an LLM and a model", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, answerReply)
		manager := NewManager()
		// when
		err := manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}})
		// then
		require.NoError(t, err)
		expected := []Info{{Name: "explore"}}
		assert.Equal(t, expected, manager.Agents())
	})

	t.Run("replaces the agent registered under the same name", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", Description: "old", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		err := manager.Register(Config{Name: "explore", Description: "new", LLM: model, Agent: agent.Config{Model: testModel}})
		// then
		require.NoError(t, err)
		expected := []Info{{Name: "explore", Description: "new"}}
		assert.Equal(t, expected, manager.Agents())
	})
}

func TestManagerAgents(t *testing.T) {
	t.Run("returns every agent sorted by name", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "review", Description: "Reviews code", LLM: model, Agent: agent.Config{Model: testModel}}))
		require.NoError(t, manager.Register(Config{Name: "explore", Description: "Finds code", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		result := manager.Agents()
		// then
		expected := []Info{
			{Name: "explore", Description: "Finds code"},
			{Name: "review", Description: "Reviews code"},
		}
		assert.Equal(t, expected, result)
	})

	t.Run("returns nothing when no agent is registered", func(t *testing.T) {
		// given
		manager := NewManager()
		// when
		result := manager.Agents()
		// then
		assert.Empty(t, result)
	})
}

type countingFeedback struct {
	NopFeedback
	manager  *Manager
	started  []int
	finished []int
}

func (f *countingFeedback) SubagentStarted(_, _ string) {
	f.started = append(f.started, f.manager.RunningCount())
}

func (f *countingFeedback) SubagentFinished(_, _ string, _ error) {
	f.finished = append(f.finished, f.manager.RunningCount())
}

func TestManagerRunningCount(t *testing.T) {
	t.Run("returns 0 when nothing runs", func(t *testing.T) {
		// given
		manager := NewManager()
		// when
		result := manager.RunningCount()
		// then
		assert.Zero(t, result)
	})

	t.Run("gives the feedback the new number at the start and the end of a run", func(t *testing.T) {
		tests := map[string]string{
			"successful run": answerReply,
			"failed run":     errorReply,
		}

		for name, reply := range tests {
			t.Run(name, func(t *testing.T) {
				// given
				model, _ := newModelServer(t, reply)
				manager := NewManager()
				feedback := &countingFeedback{manager: manager}
				manager.SetFeedback(feedback)
				require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
				// when
				_, _ = manager.Run(t.Context(), "explore", "find the parser")
				// then
				assert.Equal(t, []int{1}, feedback.started)
				assert.Equal(t, []int{0}, feedback.finished)
			})
		}
	})

	t.Run("counts two runs of the same agent as two", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, toolCallReply, answerReply)
		manager := NewManager()
		toolBox := tools.NewToolBox()
		echoTool := llm.Tool{Name: "echo", Schema: tools.NewObjectBuilder().Build()}
		feedback := &countingFeedback{manager: manager}
		manager.SetFeedback(feedback)
		require.NoError(t, toolBox.Add(echoTool, func(ctx context.Context, _ map[string]any) (string, error) {
			return manager.Run(ctx, "explore", "find the lexer")
		}))
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: toolBox}))
		// when
		_, err := manager.Run(t.Context(), "explore", "find the parser")
		// then
		require.NoError(t, err)
		result := manager.RunningCount()
		assert.Equal(t, []int{1, 2}, feedback.started)
		assert.Equal(t, []int{1, 0}, feedback.finished)
		assert.Zero(t, result)
	})
}

func TestManagerRun(t *testing.T) {
	t.Run("returns the child's final answer", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		result, err := manager.Run(t.Context(), "explore", "find the parser")
		// then
		require.NoError(t, err)
		assert.Equal(t, "the answer", result)
	})

	t.Run("sends the agent's prompt as the system message and the task as the user message", func(t *testing.T) {
		// given
		model, server := newModelServer(t, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", Prompt: "You explore code.", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		_, err := manager.Run(t.Context(), "explore", "find the parser")
		// then
		require.NoError(t, err)
		requests := server.chatRequests()
		require.Len(t, requests, 1)
		expected := []chatMessage{
			{Role: "system", Content: "You explore code."},
			{Role: "user", Content: "find the parser"},
		}
		assert.Equal(t, expected, requests[0].Messages)
	})

	t.Run("starts every run with a fresh conversation", func(t *testing.T) {
		// given
		model, server := newModelServer(t, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", Prompt: "You explore code.", LLM: model, Agent: agent.Config{Model: testModel}}))
		_, err := manager.Run(t.Context(), "explore", "first task")
		require.NoError(t, err)
		// when
		_, err = manager.Run(t.Context(), "explore", "second task")
		// then
		require.NoError(t, err)
		requests := server.chatRequests()
		require.Len(t, requests, 2)
		expected := []chatMessage{
			{Role: "system", Content: "You explore code."},
			{Role: "user", Content: "second task"},
		}
		assert.Equal(t, expected, requests[1].Messages)
	})

	t.Run("runs the child's tool calls against the agent's ToolBox", func(t *testing.T) {
		// given
		var calls []map[string]any

		model, server := newModelServer(t, toolCallReply, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: newEchoToolBox(t, &calls)}))
		// when
		result, err := manager.Run(t.Context(), "explore", "say hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "the answer", result)
		expectedCalls := []map[string]any{{"text": "hi"}}
		assert.Equal(t, expectedCalls, calls)
		requests := server.chatRequests()
		require.Len(t, requests, 2)
		assert.Equal(t, []string{"echo"}, requests[0].toolNames())
		expected := chatMessage{Role: "tool", Content: "echoed"}
		assert.Contains(t, requests[1].Messages, expected)
	})

	t.Run("gives the debugger the child's full conversation", func(t *testing.T) {
		// given
		var (
			calls         []map[string]any
			debuggedAgent string
			debugged      []llm.Message
			debuggedErr   error
		)

		model, _ := newModelServer(t, toolCallReply, answerReply)
		manager := NewManager()
		manager.SetDebugger(func(agentName string, messages []llm.Message, err error) {
			debuggedAgent = agentName
			debugged = messages
			debuggedErr = err
		})
		require.NoError(t, manager.Register(Config{Name: "explore", Prompt: "You explore code.", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: newEchoToolBox(t, &calls)}))
		// when
		_, err := manager.Run(t.Context(), "explore", "say hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, "explore", debuggedAgent)
		expected := []chatMessage{
			{Role: "system", Content: "You explore code."},
			{Role: "user", Content: "say hi"},
			{Role: "assistant"},
			{Role: "tool", Content: "echoed"},
			{Role: "assistant", Content: "the answer"},
		}
		assert.Equal(t, expected, toChatMessages(debugged))
		assert.NoError(t, debuggedErr)
	})

	t.Run("offers the child no tools when the agent has no ToolBox", func(t *testing.T) {
		// given
		model, server := newModelServer(t, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		_, err := manager.Run(t.Context(), "explore", "find the parser")
		// then
		require.NoError(t, err)
		requests := server.chatRequests()
		require.Len(t, requests, 1)
		assert.Empty(t, requests[0].Tools)
	})

	t.Run("offers the agent's skills during the run and leaves the ToolBox unchanged", func(t *testing.T) {
		// given
		model, server := newModelServer(t, answerReply)
		toolBox := tools.NewToolBox()
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: toolBox, Skills: newNotesSkills(t)}))
		// when
		_, err := manager.Run(t.Context(), "explore", "take a note")
		// then
		require.NoError(t, err)
		requests := server.chatRequests()
		require.Len(t, requests, 1)
		assert.Contains(t, requests[0].toolNames(), "skill_load")
		assert.Contains(t, requests[0].Messages[0].Content, "Takes notes")
		assert.Empty(t, toolBox.Tools())
	})

	t.Run("returns an empty answer when the child ends without text", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, `{"message":{"content":""},"done":true}`)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		result, err := manager.Run(t.Context(), "explore", "find the parser")
		// then
		require.NoError(t, err)
		assert.Empty(t, result)
	})

	t.Run("rejects an empty prompt without calling the model", func(t *testing.T) {
		// given
		model, server := newModelServer(t, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		result, err := manager.Run(t.Context(), "explore", "")
		// then
		assert.ErrorIs(t, err, ErrNoPrompt)
		assert.Empty(t, result)
		assert.Empty(t, server.chatRequests())
	})

	t.Run("names the missing agent when the agent is unknown", func(t *testing.T) {
		// given
		model, server := newModelServer(t, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "review", LLM: model, Agent: agent.Config{Model: testModel}}))
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		result, err := manager.Run(t.Context(), "plan", "find the parser")
		// then
		require.ErrorIs(t, err, ErrAgentNotFound)
		expected := "subagent: agent not found: plan"
		assert.EqualError(t, err, expected)
		assert.Empty(t, result)
		assert.Empty(t, server.chatRequests())
	})

	t.Run("returns the model's error", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, errorReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		result, err := manager.Run(t.Context(), "explore", "find the parser")
		// then
		assert.ErrorContains(t, err, "boom")
		assert.Empty(t, result)
	})

	t.Run("returns ErrMaxIterations when the child reaches the agent's iteration cap", func(t *testing.T) {
		// given
		var calls []map[string]any

		model, _ := newModelServer(t, toolCallReply)
		agentCfg := agent.Config{Model: testModel, MaxIterations: 2}

		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agentCfg, ToolBox: newEchoToolBox(t, &calls)}))
		// when
		result, err := manager.Run(t.Context(), "explore", "say hi")
		// then
		assert.ErrorIs(t, err, agent.ErrMaxIterations)
		assert.Empty(t, result)
		assert.Len(t, calls, 2)
	})

	t.Run("gives the debugger the partial conversation and ErrMaxIterations when the child reaches the iteration cap", func(t *testing.T) {
		// given
		var (
			calls       []map[string]any
			debugged    []llm.Message
			debuggedErr error
		)

		model, _ := newModelServer(t, toolCallReply)
		agentCfg := agent.Config{Model: testModel, MaxIterations: 1}

		manager := NewManager()
		manager.SetDebugger(func(_ string, messages []llm.Message, err error) {
			debugged = messages
			debuggedErr = err
		})
		require.NoError(t, manager.Register(Config{Name: "explore", Prompt: "You explore code.", LLM: model, Agent: agentCfg, ToolBox: newEchoToolBox(t, &calls)}))
		// when
		_, err := manager.Run(t.Context(), "explore", "say hi")
		// then
		require.ErrorIs(t, err, agent.ErrMaxIterations)
		expected := []chatMessage{
			{Role: "system", Content: "You explore code."},
			{Role: "user", Content: "say hi"},
			{Role: "assistant"},
			{Role: "tool", Content: "echoed"},
		}
		assert.Equal(t, expected, toChatMessages(debugged))
		assert.ErrorIs(t, debuggedErr, agent.ErrMaxIterations)
	})

	t.Run("gives the debugger the conversation and the model's error", func(t *testing.T) {
		// given
		var (
			debugged    []llm.Message
			debuggedErr error
		)

		model, _ := newModelServer(t, errorReply)
		manager := NewManager()
		manager.SetDebugger(func(_ string, messages []llm.Message, err error) {
			debugged = messages
			debuggedErr = err
		})
		require.NoError(t, manager.Register(Config{Name: "explore", Prompt: "You explore code.", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		_, err := manager.Run(t.Context(), "explore", "find the parser")
		// then
		require.Error(t, err)
		expected := []chatMessage{
			{Role: "system", Content: "You explore code."},
			{Role: "user", Content: "find the parser"},
		}
		assert.Equal(t, expected, toChatMessages(debugged))
		assert.ErrorContains(t, debuggedErr, "boom")
	})

	t.Run("returns the error and reports nothing when the agent cannot be created", func(t *testing.T) {
		model, _ := newModelServer(t, answerReply)

		tests := map[string]struct {
			cfg      Config
			expected error
		}{
			"no LLM": {
				cfg:      Config{Name: "explore", Agent: agent.Config{Model: testModel}},
				expected: agent.ErrNoLLM,
			},
			"no model": {
				cfg:      Config{Name: "explore", LLM: model},
				expected: llm.ErrMissingModel,
			},
		}

		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				// given
				feedback := &recordingFeedback{}
				manager := NewManager()
				manager.SetFeedback(feedback)
				require.NoError(t, manager.Register(tt.cfg))
				// when
				result, err := manager.Run(t.Context(), "explore", "find the parser")
				// then
				assert.ErrorIs(t, err, tt.expected)
				assert.Empty(t, result)
				events, _ := feedback.recorded()
				assert.Empty(t, events)
			})
		}
	})

	t.Run("runs the same agent several times at the same time", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, toolCallReply, toolCallReply, answerReply)
		manager := NewManager()
		toolBox := newMeetingToolBox(t, 2)
		require.NoError(t, manager.Register(Config{Name: "review", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: toolBox}))
		// when
		result, errs := runAtTheSameTime(t, manager, "review", "review the parser", "review the lexer")
		// then
		assert.Equal(t, []error{nil, nil}, errs)
		assert.Equal(t, []string{"the answer", "the answer"}, result)
	})

	t.Run("keeps the skill tools of a run when another run of the same agent ends", func(t *testing.T) {
		// given
		loadSkillReply := `{"message":{"content":"","tool_calls":[{"function":{"name":"skill_load","arguments":{"skill_name":"notes"}}}]},"done":true}`
		model, server := newModelServer(t, toolCallReply, answerReply, loadSkillReply, answerReply)
		manager := NewManager()
		toolBox := tools.NewToolBox()
		echoTool := llm.Tool{Name: "echo", Schema: tools.NewObjectBuilder().Build()}

		var nestedErr error

		require.NoError(t, toolBox.Add(echoTool, func(ctx context.Context, _ map[string]any) (string, error) {
			_, nestedErr = manager.Run(ctx, "review", "review the lexer")
			return "echoed", nil
		}))
		require.NoError(t, manager.Register(Config{Name: "review", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: toolBox, Skills: newNotesSkills(t)}))
		// when
		_, err := manager.Run(t.Context(), "review", "review the parser")
		// then
		require.NoError(t, err)
		require.NoError(t, nestedErr)
		requests := server.chatRequests()
		require.Len(t, requests, 4)
		result := requests[3].Messages[len(requests[3].Messages)-1]
		assert.Equal(t, "tool", result.Role)
		assert.Contains(t, result.Content, "Write it down.")
	})

	t.Run("tags all the events of a run with one ID, different for each run", func(t *testing.T) {
		// given
		var calls []map[string]any

		model, _ := newModelServer(t, toolCallReply, answerReply, toolCallReply, answerReply)
		feedback := &recordingFeedback{}
		manager := NewManager()
		manager.SetFeedback(feedback)
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: newEchoToolBox(t, &calls)}))
		_, err := manager.Run(t.Context(), "explore", "say hi")
		require.NoError(t, err)
		// when
		_, err = manager.Run(t.Context(), "explore", "say hi")
		// then
		require.NoError(t, err)
		result := feedback.recordedSessionIDs()
		require.Len(t, result, 10)
		firstRun, secondRun := result[0], result[5]
		assert.NotEmpty(t, firstRun)
		assert.NotEmpty(t, secondRun)
		assert.NotEqual(t, firstRun, secondRun)
		expected := append(slices.Repeat([]string{firstRun}, 5), slices.Repeat([]string{secondRun}, 5)...)
		assert.Equal(t, expected, result)
	})

	t.Run("applies the ToolBox's interceptor to the child's tool calls", func(t *testing.T) {
		// given
		var calls []map[string]any

		model, server := newModelServer(t, toolCallReply, answerReply)
		toolBox := newEchoToolBox(t, &calls)
		toolBox.SetInterceptor(func(context.Context, llm.Tool, llm.ToolCall) error { return errors.New("not allowed") })

		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: toolBox}))
		// when
		_, err := manager.Run(t.Context(), "explore", "say hi")
		// then
		require.NoError(t, err)
		assert.Empty(t, calls)
		requests := server.chatRequests()
		require.Len(t, requests, 2)
		result := requests[1].Messages[len(requests[1].Messages)-1]
		assert.Contains(t, result.Content, "not allowed")
	})

	t.Run("stops the child when the context is cancelled", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, answerReply)
		manager := NewManager()
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		// when
		result, err := manager.Run(ctx, "explore", "find the parser")
		// then
		assert.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, result)
	})

	t.Run("reports the run's start, tool calls, token usage and end to the feedback", func(t *testing.T) {
		// given
		var calls []map[string]any
		model, _ := newModelServer(t, toolCallReply, answerReply)
		feedback := &recordingFeedback{}
		manager := NewManager()
		manager.SetFeedback(feedback)
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: newEchoToolBox(t, &calls)}))
		// when
		_, err := manager.Run(t.Context(), "explore", "say hi")
		// then
		require.NoError(t, err)
		events, finishErrs := feedback.recorded()
		expected := []string{
			"started explore",
			"tokens explore 15",
			"tool explore echo",
			"tokens explore 30",
			"finished explore",
		}
		assert.Equal(t, expected, events)
		assert.Equal(t, []error{nil}, finishErrs)
	})

	t.Run("reports the cached tokens of each reply to the feedback", func(t *testing.T) {
		// given
		cachedToolCallReply := `{"message":{"content":"","tool_calls":[{"function":{"name":"echo","arguments":{"text":"hi"}}}]},"done":true,"prompt_eval_count":10,"prompt_eval_cached_count":4,"eval_count":5}`
		cachedAnswerReply := `{"message":{"content":"the answer"},"done":true,"prompt_eval_count":20,"prompt_eval_cached_count":8,"eval_count":10}`
		var calls []map[string]any
		model, _ := newModelServer(t, cachedToolCallReply, cachedAnswerReply)
		feedback := &recordingFeedback{}
		manager := NewManager()
		manager.SetFeedback(feedback)
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: newEchoToolBox(t, &calls)}))
		expected := []int{4, 8}
		// when
		_, err := manager.Run(t.Context(), "explore", "say hi")
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, feedback.recordedCached())
	})

	t.Run("reports the child's error as the end of a failed run", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, errorReply)
		feedback := &recordingFeedback{}
		manager := NewManager()
		manager.SetFeedback(feedback)
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		_, err := manager.Run(t.Context(), "explore", "find the parser")
		// then
		require.Error(t, err)
		events, finishErrs := feedback.recorded()
		expected := []string{"started explore", "finished explore"}
		assert.Equal(t, expected, events)
		require.Len(t, finishErrs, 1)
		assert.ErrorContains(t, finishErrs[0], "boom")
	})

	t.Run("reports nothing to the feedback or the debugger when the run is rejected", func(t *testing.T) {
		tests := map[string]struct {
			name   string
			prompt string
		}{
			"empty prompt": {
				name: "explore",
			},
			"unknown agent": {
				name:   "plan",
				prompt: "find the parser",
			},
		}

		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				// given
				var debugged []string

				model, _ := newModelServer(t, answerReply)
				feedback := &recordingFeedback{}
				manager := NewManager()
				manager.SetFeedback(feedback)
				manager.SetDebugger(func(agentName string, _ []llm.Message, _ error) {
					debugged = append(debugged, agentName)
				})
				require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
				// when
				_, err := manager.Run(t.Context(), tt.name, tt.prompt)
				// then
				require.Error(t, err)
				events, finishErrs := feedback.recorded()
				assert.Empty(t, events)
				assert.Empty(t, finishErrs)
				assert.Empty(t, debugged)
			})
		}
	})

	t.Run("tags the events with the name the run was started with", func(t *testing.T) {
		// given
		var calls []map[string]any
		model, _ := newModelServer(t, toolCallReply, answerReply, toolCallReply, answerReply)
		toolBox := newEchoToolBox(t, &calls)
		feedback := &recordingFeedback{}
		manager := NewManager()
		manager.SetFeedback(feedback)
		require.NoError(t, manager.Register(Config{Name: "review", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: toolBox}))
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}, ToolBox: toolBox}))
		_, err := manager.Run(t.Context(), "review", "say hi")
		require.NoError(t, err)
		// when
		_, err = manager.Run(t.Context(), "explore", "say hi")
		// then
		require.NoError(t, err)
		events, _ := feedback.recorded()
		expected := []string{
			"started review",
			"tokens review 15",
			"tool review echo",
			"tokens review 30",
			"finished review",
			"started explore",
			"tokens explore 15",
			"tool explore echo",
			"tokens explore 30",
			"finished explore",
		}
		assert.Equal(t, expected, events)
	})
}

func TestManagerSetFeedback(t *testing.T) {
	t.Run("removes the feedback when given nil", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, answerReply)
		feedback := &recordingFeedback{}
		manager := NewManager()
		manager.SetFeedback(feedback)
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		manager.SetFeedback(nil)
		// then
		_, err := manager.Run(t.Context(), "explore", "find the parser")
		require.NoError(t, err)
		events, _ := feedback.recorded()
		assert.Empty(t, events)
	})
}

func TestManagerSetDebugger(t *testing.T) {
	t.Run("removes the debugger when given nil", func(t *testing.T) {
		// given
		var debugged []string

		model, _ := newModelServer(t, answerReply)
		manager := NewManager()
		manager.SetDebugger(func(agentName string, _ []llm.Message, _ error) {
			debugged = append(debugged, agentName)
		})
		require.NoError(t, manager.Register(Config{Name: "explore", LLM: model, Agent: agent.Config{Model: testModel}}))
		// when
		manager.SetDebugger(nil)
		// then
		_, err := manager.Run(t.Context(), "explore", "find the parser")
		require.NoError(t, err)
		assert.Empty(t, debugged)
	})
}

func TestManagerConcurrentUse(t *testing.T) {
	t.Run("registers, lists, sets feedback and debugger, and runs from several goroutines", func(t *testing.T) {
		// given
		model, _ := newModelServer(t, answerReply)
		manager := NewManager()
		names := make([]string, 8)
		for i := range names {
			names[i] = fmt.Sprintf("agent-%d", i)
		}
		// when
		var group sync.WaitGroup
		for _, name := range names {
			group.Add(5)

			go func() {
				defer group.Done()
				assert.NoError(t, manager.Register(Config{Name: name, LLM: model, Agent: agent.Config{Model: testModel}}))
			}()

			go func() {
				defer group.Done()
				manager.SetFeedback(&recordingFeedback{})
			}()

			go func() {
				defer group.Done()
				manager.SetDebugger(func(_ string, _ []llm.Message, _ error) {})
			}()

			go func() {
				defer group.Done()
				manager.Agents()
			}()

			go func() {
				defer group.Done()
				_, _ = manager.Run(t.Context(), name, "find the parser")
			}()
		}
		group.Wait()
		// then
		expected := fn.Map(names, func(name string) Info { return Info{Name: name} })
		assert.Equal(t, expected, manager.Agents())
	})
}
