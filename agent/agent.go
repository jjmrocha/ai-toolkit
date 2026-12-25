package agent

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/skills"
	"github.com/jjmrocha/ai-toolkit/tools"
	"github.com/jjmrocha/go-algo/fn"
	"github.com/jjmrocha/go-algo/future"
	"github.com/jjmrocha/go-algo/token"
)

// LLM is the chat client an [Agent] runs on. [llm.LLM] implements it.
type LLM interface {
	// Chat sends request to the model it names and returns the reply.
	Chat(ctx context.Context, request llm.ChatRequest) (*llm.AssistantMessage, error)
	// ModelInfo returns the details of model. The agent uses the context window
	// to decide when to compact. A ContextSize of 0 turns automatic compaction
	// off.
	ModelInfo(ctx context.Context, model string) (llm.ModelInfo, error)
}

// Agent runs a tool-calling chat loop against an LLM and holds one session's
// conversation. It is not safe for concurrent use: serialize calls to its
// methods.
type Agent struct {
	config       Config
	llm          LLM
	modelInfo    llm.ModelInfo
	effort       llm.Effort
	toolBox      *tools.ToolBox
	offeredTools []llm.Tool
	skills       *skills.Collection
	feedback     Feedback
	messages     []llm.Message
	unanswered   bool
	sessionID    string
}

// New creates an [Agent] that runs on client, usually an [llm.LLM], with
// Config.Model and Config.Effort, and with [NopFeedback]; use
// [Agent.SetFeedback] with [NewStdoutFeedback] to print events. It looks up
// Config.Model's details through client, using ctx. It returns [ErrNoLLM] when
// client is nil, [ErrInvalidThreshold] when Config.CompactionThresholdPercent is
// outside 0 to 100, [llm.ErrMissingModel] when Config.Model is empty,
// [llm.ErrInvalidEffort] for an unknown Config.Effort, or the lookup's error.
func New(ctx context.Context, cfg Config, client LLM) (*Agent, error) {
	if client == nil {
		return nil, ErrNoLLM
	}

	if cfg.CompactionThresholdPercent < 0 || cfg.CompactionThresholdPercent > 100 {
		return nil, ErrInvalidThreshold
	}

	if cfg.CompactionThresholdPercent == 0 {
		cfg.CompactionThresholdPercent = defaultCompactionThresholdPercent
	}

	effort, err := cfg.Effort.Normalize()
	if err != nil {
		return nil, err
	}

	info, err := lookupModel(ctx, client, cfg.Model)
	if err != nil {
		return nil, err
	}

	return &Agent{
		config:    cfg,
		llm:       client,
		modelInfo: info,
		effort:    effort,
		feedback:  NopFeedback{},
	}, nil
}

func lookupModel(ctx context.Context, client LLM, id string) (llm.ModelInfo, error) {
	if id == "" {
		return llm.ModelInfo{}, llm.ErrMissingModel
	}

	return client.ModelInfo(ctx, id)
}

// ModelInfo returns the details of the model the agent uses: its provider, id,
// context window and [llm.Capabilities]. It sends no request. Each call returns
// a new copy.
func (a *Agent) ModelInfo() *llm.ModelInfo {
	info := a.modelInfo
	info.Capabilities.Efforts = slices.Clone(info.Capabilities.Efforts)

	return &info
}

// Effort returns the reasoning effort the agent uses. It is never empty.
func (a *Agent) Effort() llm.Effort {
	return a.effort
}

// ChangeModel looks up model's details, using ctx, and uses model from the next
// turn. It returns the details. It returns [llm.ErrMissingModel] when model is
// empty, or the lookup's error, and then keeps the current model.
func (a *Agent) ChangeModel(ctx context.Context, model string) (*llm.ModelInfo, error) {
	info, err := lookupModel(ctx, a.llm, model)
	if err != nil {
		return nil, err
	}

	a.modelInfo = info

	return a.ModelInfo(), nil
}

// ChangeEffort uses e from the next turn. An empty e means [llm.EffortOff]. It
// returns [llm.ErrInvalidEffort], and changes nothing, when e is not a known
// [llm.Effort].
func (a *Agent) ChangeEffort(e llm.Effort) error {
	effort, err := e.Normalize()
	if err != nil {
		return err
	}

	a.effort = effort

	return nil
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
	a.unanswered = false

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

	return fn.Map(slices.Collect(fn.MapSeq(nonSystem, messageValue)), withoutThinking)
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
	a.unanswered = false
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
// compacted turns shown as their summary. Pass it to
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

// Process runs one round. It appends userInput, if not empty, and calls the
// model. While the model asks for tools, Process runs them, sends back the
// results and calls the model again. The tools of one reply run at the same
// time, and their results go back in the order of the calls. The round ends
// with the first reply that asks for no tools. It returns that reply as a
// [Response] with token usage and timing in [Metadata]. A failing tool is
// reported to the model as its error text, so the model can recover and the
// round goes on.
//
// When Config.Interceptor is set, Process appends the interceptor's text in
// place of userInput, and uses its model and effort for every model call of
// this round only; see [Interceptor].
//
// The tools offered to the model are read from the session's ToolBox once,
// before the first model call, and stay fixed for the round. A tool registered
// during the round, by an MCP server changing its tool list, say, is offered
// from the next Process call. A tool removed during the round is still offered
// until then, and calling it fails with [tools.ErrToolNotFound], which the
// model sees as tool error text.
//
// Before it appends the user message, Process summarizes the older turns, as
// [Agent.CompactContext] does, when the latest reply went past
// Config.CompactionThresholdPercent of the context window of this round's model,
// even if the round it belongs to failed. This round's model and effort write
// the summary. A failed compaction does not stop the round.
//
// Process returns [ErrNoSession] if no session has been started,
// [ErrMaxIterations] if it reaches Config.MaxIterations, or the model's error.
//
// When the round's first model call fails, the user message stays in the
// conversation until the next Process call. A non-empty userInput then replaces
// it, and an empty one sends it again. When a later model call fails, the round's
// messages stay, because its tools have already run. An empty userInput then
// continues that round.
func (a *Agent) Process(ctx context.Context, userInput string) (*Response, error) {
	if len(a.messages) == 0 {
		return nil, ErrNoSession
	}

	if userInput != "" {
		a.dropUnansweredMessage()
	}

	round := a.intercept(ctx, userInput)

	a.compactIfNeeded(ctx, round.Model, round.Effort)

	if round.Text != "" {
		a.messages = append(a.messages, llm.UserMessage{Content: round.Text})
		a.unanswered = true
	}

	request := llm.ChatRequest{Model: round.Model, Effort: round.Effort, Tools: a.offerTools()}

	var metadata Metadata

	for {
		if a.reachedMaxIterations(metadata.Iterations) {
			return nil, ErrMaxIterations
		}

		request.Messages = a.messages

		start := time.Now()
		response, err := a.llm.Chat(ctx, request)
		metadata.LLMDuration += time.Since(start)

		if err != nil {
			return nil, err
		}

		a.messages = append(a.messages, *response)
		a.unanswered = false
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

func (a *Agent) dropUnansweredMessage() {
	if !a.unanswered {
		return
	}

	a.messages = a.messages[:len(a.messages)-1]
	a.unanswered = false
}

func (a *Agent) compactIfNeeded(ctx context.Context, model string, effort llm.Effort) {
	reply, found := lastReply(a.messages)
	if !found {
		return
	}

	contextSize := a.modelInfo.ContextSize

	if model != a.modelInfo.Name {
		info, err := lookupModel(ctx, a.llm, model)
		if err != nil {
			return
		}

		contextSize = info.ContextSize
	}

	threshold := contextSize * a.config.CompactionThresholdPercent / 100
	if threshold == 0 || reply.Stats.TotalTokens <= threshold {
		return
	}

	_, _ = a.compact(ctx, model, effort)
}

func (a *Agent) intercept(ctx context.Context, userInput string) Interception {
	var chosen Interception
	if a.config.Interceptor != nil && userInput != "" {
		chosen = a.config.Interceptor(ctx, slices.Clone(a.messages), userInput)
	}

	return Interception{
		Text:   cmp.Or(chosen.Text, userInput),
		Model:  cmp.Or(chosen.Model, a.modelInfo.Name),
		Effort: cmp.Or(chosen.Effort, a.effort),
	}
}

func (a *Agent) offerTools() []llm.Tool {
	current := a.toolBox.Tools()
	if !reflect.DeepEqual(current, a.offeredTools) {
		a.messages = fn.Map(a.messages, withoutThinking)
		a.offeredTools = current
	}

	return current
}

func (a *Agent) reachedMaxIterations(iteration int) bool {
	return a.config.MaxIterations != 0 && iteration >= a.config.MaxIterations
}

func finalResponse(reply *llm.AssistantMessage, metadata Metadata) *Response {
	metadata.Stats = reply.Stats
	metadata.StopReason = reply.StopReason
	metadata.Model = reply.Model
	metadata.Effort = reply.Effort

	return &Response{Content: reply.Content, Metadata: metadata}
}

func (a *Agent) reportReply(reply *llm.AssistantMessage) {
	if reply.Content != "" && len(reply.ToolCalls) > 0 {
		a.feedback.InterimTextReceived(reply.Content)
	}

	a.feedback.TokensUsed(reply.Stats.TotalTokens, reply.Stats.CacheReadTokens)
}

func (a *Agent) runToolCalls(ctx context.Context, calls []llm.ToolCall) ([]llm.Message, time.Duration) {
	start := time.Now()

	pending := fn.Map(calls, func(call llm.ToolCall) *future.Future[llm.Message] {
		return future.Async(func() (llm.Message, error) {
			return a.runToolCall(ctx, call), nil
		})
	})

	messages := fn.Map(pending, func(pending *future.Future[llm.Message]) llm.Message {
		message, _ := pending.Await()
		return message
	})

	return messages, time.Since(start)
}

func (a *Agent) runToolCall(ctx context.Context, call llm.ToolCall) llm.Message {
	a.feedback.ToolCalled(call.ID, call.Name, call.Arguments)

	start := time.Now()
	result, err := a.toolBox.Execute(ctx, call)
	elapsed := time.Since(start)

	a.feedback.ToolReturned(call.ID, call.Name, toolResult(result), err, elapsed)

	return toolMessage(call, result, err)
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
// the last turn. The last turn keeps its text and tool calls, but not the model's
// thinking. The agent's current model and effort write the summary.
// [Agent.Process] compacts on its own when the context window fills up; call
// CompactContext to cut token cost sooner. compacted is false, and the
// conversation stays as it was, when there is nothing to summarize or when the
// summary fails. err is then the error of the model call that writes the summary,
// or [ErrEmptySummary] when its reply has no text.
func (a *Agent) CompactContext(ctx context.Context) (compacted bool, err error) {
	return a.compact(ctx, a.modelInfo.Name, a.effort)
}

func (a *Agent) compact(ctx context.Context, model string, effort llm.Effort) (bool, error) {
	keepFrom := lastTurnStart(a.messages)
	if keepFrom <= 1 || onlySummary(a.messages[1:keepFrom]) {
		return false, nil
	}

	request := []llm.Message{
		llm.SystemMessage{Content: summarySystemPrompt},
		llm.UserMessage{Content: renderConversation(a.messages[1:keepFrom])},
	}

	reply, err := a.llm.Chat(ctx, llm.ChatRequest{Model: model, Effort: effort, Messages: request})
	if err == nil && strings.TrimSpace(reply.Content) == "" {
		err = ErrEmptySummary
	}

	if err != nil {
		a.feedback.ContextCompactionFailed(err)
		return false, err
	}

	summary := llm.UserMessage{Content: summaryPrefix + reply.Content}
	kept := fn.Map(a.messages[keepFrom:], withoutThinking)
	a.messages = slices.Concat([]llm.Message{a.messages[0], summary}, kept)
	a.feedback.ContextCompacted()
	return true, nil
}
