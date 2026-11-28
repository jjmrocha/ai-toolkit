package agent

import (
	"context"
	"slices"
	"time"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/skills"
	"github.com/jjmrocha/ai-toolkit/tools"
	"github.com/jjmrocha/go-algo/fn"
	"github.com/jjmrocha/go-algo/token"
)

// Model is the chat client an [Agent] runs on. [llm.LLM] implements it.
type Model interface {
	// Chat sends messages to the model, offering it tools, and returns its reply.
	Chat(ctx context.Context, messages []llm.Message, tools []llm.Tool) (*llm.AssistantMessage, error)
	// ModelInfo returns the model's context window, which the agent uses to
	// decide when to compact. It must not return nil. A ContextSize of 0 turns
	// automatic compaction off.
	ModelInfo() *llm.ModelInfo
}

// Agent runs a tool-calling chat loop against an LLM and holds one session's
// conversation. It is not safe for concurrent use: serialize calls to its
// methods.
type Agent struct {
	config    Config
	model     Model
	toolBox   *tools.ToolBox
	skills    *skills.Collection
	feedback  Feedback
	messages  []llm.Message
	sessionID string
}

// New creates an [Agent] that runs on model, usually an [llm.LLM], with
// [NopFeedback]; use [Agent.SetFeedback] with [NewStdoutFeedback] to print
// events. It returns [ErrNoLLM] when model is nil and [ErrInvalidThreshold]
// when Config.CompactionThresholdPercent is outside 0 to 100. A model change
// made on model, such as [llm.LLM.ChangeModel], applies from the next turn.
func New(cfg Config, model Model) (*Agent, error) {
	if model == nil {
		return nil, ErrNoLLM
	}

	if cfg.CompactionThresholdPercent < 0 || cfg.CompactionThresholdPercent > 100 {
		return nil, ErrInvalidThreshold
	}

	if cfg.CompactionThresholdPercent == 0 {
		cfg.CompactionThresholdPercent = defaultCompactionThresholdPercent
	}

	return &Agent{
		config:   cfg,
		model:    model,
		feedback: NopFeedback{},
	}, nil
}

// StartSession starts a new conversation, discarding any previous one, and must
// be called before [Agent.Process]. SessionConfig.Prompt becomes the system
// message and survives [Agent.ResetSession]. SessionConfig.ToolBox holds the
// tools the model may call. Skills in SessionConfig.Skills register their tools
// in that ToolBox and append their catalog to the system message, until
// [Agent.Close] or the next session. SessionConfig.Messages, if set, resumes a
// saved conversation after the system message. The session gets a new id, or
// SessionConfig.ID if set; see [Agent.SessionID]. It fires
// [Feedback.SessionResumed] when it restores at least one message, and
// [Feedback.SessionStarted] otherwise.
func (a *Agent) StartSession(cfg SessionConfig) {
	a.unregisterSkills()

	a.toolBox = cfg.ToolBox
	if a.toolBox == nil {
		a.toolBox = tools.NewToolBox()
	}

	a.skills = cfg.Skills
	prompt := cfg.Prompt

	if catalog := a.registerSkills(); catalog != "" {
		prompt += "\n\n" + catalog
	}

	system := llm.SystemMessage{Content: prompt}
	restored := restoredMessages(cfg.Messages)
	a.messages = append([]llm.Message{system}, restored...)

	a.sessionID = cfg.ID
	if a.sessionID == "" {
		a.sessionID = token.New()
	}

	if len(restored) > 0 {
		a.feedback.SessionResumed(a.sessionID)
		return
	}

	a.feedback.SessionStarted()
}

func (a *Agent) unregisterSkills() {
	if a.skills == nil || a.toolBox == nil {
		return
	}

	a.skills.UnregisterTools(a.toolBox)
	a.skills = nil
}

func (a *Agent) registerSkills() string {
	if a.skills == nil {
		return ""
	}

	a.skills.RegisterTools(a.toolBox)

	return a.skills.Catalog()
}

func restoredMessages(messages []llm.Message) []llm.Message {
	nonSystem := fn.FilterSeq(slices.Values(messages), func(m llm.Message) bool {
		return m.Role() != llm.SystemRole
	})

	return slices.Collect(fn.MapSeq(nonSystem, messageValue))
}

func messageValue(m llm.Message) llm.Message {
	switch v := m.(type) {
	case *llm.UserMessage:
		return *v
	case *llm.AssistantMessage:
		return *v
	case *llm.ToolMessage:
		return *v
	}

	return m
}

// ResetSession drops every turn after the system message and gives the session
// a new id. It returns [ErrNoSession] if no session has been started.
func (a *Agent) ResetSession() error {
	if len(a.messages) == 0 {
		return ErrNoSession
	}

	a.messages = a.messages[:1]
	a.sessionID = token.New()
	a.feedback.SessionReset()
	return nil
}

// Close ends the session and removes the skill tools it registered in the
// session's [tools.ToolBox]. After Close, [Agent.Process] returns
// [ErrNoSession] until a new session starts.
func (a *Agent) Close() {
	a.unregisterSkills()
	a.toolBox = nil
	a.messages = nil
	a.sessionID = ""
	a.feedback.SessionClosed()
}

// Messages returns a copy of the conversation as the model sees it: the system
// message (the prompt plus any skill catalog), then every later turn, with
// turns folded by [Agent.CompactContext] shown as their summary. Pass it to
// SessionConfig.Messages to resume the conversation later. It returns nil when
// there is no session.
func (a *Agent) Messages() []llm.Message {
	return slices.Clone(a.messages)
}

// SessionID returns the id of the current session. [Agent.StartSession] sets it,
// to SessionConfig.ID or a new one, and [Agent.ResetSession] replaces it with a
// new one. It returns "" when there is no session.
func (a *Agent) SessionID() string {
	return a.sessionID
}

// SetFeedback replaces the agent's [Feedback], for example with a chat UI's own.
// A nil fb is ignored. Do not call it while [Agent.Process] is running.
func (a *Agent) SetFeedback(fb Feedback) {
	if fb == nil {
		return
	}
	a.feedback = fb
}

// Process runs one round: it appends userInput, if not empty, and calls the
// model again and again, running every tool it asks for and feeding back the
// results, until it replies without asking for tools. It returns that reply as
// a [Response] with token usage and timing in [Metadata]. A failing tool is
// reported to the model as its error text, so the model can recover and the
// round goes on.
//
// When Config.Interceptor is set, Process appends the interceptor's text in
// place of userInput; see [Interceptor].
//
// The tools offered to the model are read from the session's ToolBox once,
// before the first model call, and stay fixed for the round. A tool registered
// during the round, by an MCP server changing its tool list, say, is offered
// from the next Process call. A tool removed during the round is still offered
// until then, and calling it fails with [tools.ErrToolNotFound], which the
// model sees as tool error text.
//
// Before it appends userInput, Process calls [Agent.CompactContext] when the
// previous round's final reply went past Config.CompactionThresholdPercent of
// the context window that [Model.ModelInfo] reports. A failed compaction does
// not stop the round.
//
// Process returns [ErrNoSession] if no session has been started,
// [ErrMaxIterations] if it reaches Config.MaxIterations, or the model's error.
func (a *Agent) Process(ctx context.Context, userInput string) (*Response, error) {
	if len(a.messages) == 0 {
		return nil, ErrNoSession
	}

	a.compactIfNeeded(ctx)

	if userInput != "" {
		message := llm.UserMessage{Content: a.intercept(ctx, userInput)}
		a.messages = append(a.messages, message)
	}

	toolList := a.toolBox.Tools()

	var metadata Metadata

	for {
		if a.reachedMaxIterations(metadata.Iterations) {
			return nil, ErrMaxIterations
		}

		start := time.Now()
		response, err := a.model.Chat(ctx, a.messages, toolList)
		metadata.LLMDuration += time.Since(start)

		if err != nil {
			return nil, err
		}

		a.messages = append(a.messages, *response)
		a.reportReply(response)

		if len(response.ToolCalls) == 0 {
			return finalResponse(response, metadata), nil
		}

		results, elapsed := a.runToolCalls(ctx, response.ToolCalls)
		a.messages = append(a.messages, results...)
		metadata.ToolCalls += len(results)
		metadata.ToolDuration += elapsed

		metadata.Iterations++
	}
}

func (a *Agent) compactIfNeeded(ctx context.Context) {
	lastReply, ok := a.messages[len(a.messages)-1].(llm.AssistantMessage)
	threshold := a.model.ModelInfo().ContextSize * a.config.CompactionThresholdPercent / 100

	if !ok || threshold == 0 || lastReply.Stats.TotalTokens <= threshold {
		return
	}

	_ = a.CompactContext(ctx)
}

func (a *Agent) intercept(ctx context.Context, userInput string) string {
	if a.config.Interceptor == nil {
		return userInput
	}

	if text := a.config.Interceptor(ctx, slices.Clone(a.messages), userInput); text != "" {
		return text
	}

	return userInput
}

func (a *Agent) reachedMaxIterations(iteration int) bool {
	return a.config.MaxIterations != 0 && iteration >= a.config.MaxIterations
}

func finalResponse(reply *llm.AssistantMessage, metadata Metadata) *Response {
	metadata.Stats = reply.Stats
	metadata.StopReason = reply.StopReason

	return &Response{Content: reply.Content, Metadata: metadata}
}

func (a *Agent) reportReply(reply *llm.AssistantMessage) {
	if reply.Content != "" && len(reply.ToolCalls) > 0 {
		a.feedback.InterimTextReceived(reply.Content)
	}

	a.feedback.TokensUsed(reply.Stats.TotalTokens, reply.Stats.CacheReadTokens)
}

func (a *Agent) runToolCalls(ctx context.Context, calls []llm.ToolCall) ([]llm.Message, time.Duration) {
	messages := make([]llm.Message, 0, len(calls))

	var total time.Duration

	for _, call := range calls {
		a.feedback.ToolCalled(call.Name, call.Arguments)

		start := time.Now()
		result, err := a.toolBox.Execute(ctx, call)
		elapsed := time.Since(start)

		a.feedback.ToolReturned(call.Name, toolResult(result), err, elapsed)

		message := toolMessage(call, result, err)
		messages = append(messages, message)
		total += elapsed
	}

	return messages, total
}

func toolResult(msg *llm.ToolMessage) string {
	if msg == nil {
		return ""
	}

	return msg.Content
}

func toolMessage(call llm.ToolCall, result *llm.ToolMessage, err error) llm.ToolMessage {
	if err != nil {
		return llm.ToolMessage{ToolCallID: call.ID, ToolName: call.Name, Content: err.Error()}
	}

	return *result
}

// CompactContext summarizes the conversation, keeping the system message and
// the last two turns as they are. [Agent.Process] calls it when the previous
// round went past Config.CompactionThresholdPercent of the context window; call
// it yourself to cut token cost sooner. It returns nil, and changes nothing,
// when there is nothing to summarize. When the summarizing model call fails, it
// leaves the conversation as it was and returns the model's error.
func (a *Agent) CompactContext(ctx context.Context) error {
	keepFrom := recentTurnsStart(a.messages)
	if keepFrom <= 1 {
		return nil
	}

	request := []llm.Message{
		llm.SystemMessage{Content: summarySystemPrompt},
		llm.UserMessage{Content: renderConversation(a.messages[1:keepFrom])},
	}

	reply, err := a.model.Chat(ctx, request, nil)
	if err != nil {
		a.feedback.ContextCompactionFailed(err)
		return err
	}

	summary := llm.UserMessage{Content: summaryPrefix + reply.Content}
	a.messages = slices.Concat([]llm.Message{a.messages[0], summary}, a.messages[keepFrom:])
	a.feedback.ContextCompacted()
	return nil
}
