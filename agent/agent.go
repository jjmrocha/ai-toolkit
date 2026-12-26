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
	// ModelInfo returns the details of model. The agent compacts the
	// conversation based on the context window. A ContextSize of 0 turns
	// automatic compaction off.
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

// New creates an [Agent] that sends its requests through client, usually an
// [llm.LLM]. It uses ctx to look up the details of Config.Model. The agent
// reports no events until you call [Agent.SetFeedback].
//
// New returns [ErrNoLLM] when client is nil, [ErrInvalidThreshold] when
// Config.CompactionThresholdPercent is outside 0 to 100, [llm.ErrMissingModel]
// when Config.Model is empty, [llm.ErrInvalidEffort] when Config.Effort is
// unknown, or the error of the lookup.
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

// ModelInfo returns a copy of the details of the agent's current model. It
// sends no request.
func (a *Agent) ModelInfo() *llm.ModelInfo {
	info := a.modelInfo
	info.Capabilities.Efforts = slices.Clone(info.Capabilities.Efforts)

	return &info
}

// Effort returns the reasoning effort the agent uses. It is never empty.
func (a *Agent) Effort() llm.Effort {
	return a.effort
}

// ChangeModel looks up the details of model, using ctx, and returns them. The
// agent uses model from the next turn. On an error, the agent keeps its current
// model. The error is [llm.ErrMissingModel] when model is empty, or the error
// of the lookup.
func (a *Agent) ChangeModel(ctx context.Context, model string) (*llm.ModelInfo, error) {
	info, err := lookupModel(ctx, a.llm, model)
	if err != nil {
		return nil, err
	}

	a.modelInfo = info

	return a.ModelInfo(), nil
}

// ChangeEffort makes the agent use e from the next turn. An empty e means
// [llm.EffortOff]. It returns [llm.ErrInvalidEffort], and changes nothing, when
// e is not a known [llm.Effort].
func (a *Agent) ChangeEffort(e llm.Effort) error {
	effort, err := e.Normalize()
	if err != nil {
		return err
	}

	a.effort = effort

	return nil
}

// StartSession starts a conversation and discards the previous one. Call it
// before [Agent.Process]. See [SessionConfig] for what each field does.
//
// The skills in SessionConfig.Skills add their tools to SessionConfig.ToolBox.
// The tools stay there until [Agent.Close] or the next StartSession.
//
// StartSession fires [Feedback.SessionResumed] when it restores at least one
// message, and [Feedback.SessionStarted] otherwise.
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

// ResetSession removes every message except the system message and gives the
// session a new id. It returns [ErrNoSession] when there is no session.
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

// Close ends the session and removes the skill tools from the session's
// [tools.ToolBox]. After Close, [Agent.Process] returns [ErrNoSession] until a
// new session starts.
func (a *Agent) Close() {
	a.unregisterSkills()
	a.toolBox = nil
	a.messages = nil
	a.sessionID = ""
	a.feedback.SessionClosed()
}

// Messages returns a copy of the conversation: the system message, with any
// skill catalog, and every later message. A summary takes the place of
// compacted turns. To resume the conversation later, pass the result to
// SessionConfig.Messages. Messages returns nil when there is no session.
func (a *Agent) Messages() []llm.Message {
	return slices.Clone(a.messages)
}

// SessionID returns the id of the current session, or "" when there is none.
// [Agent.ResetSession] changes the id.
func (a *Agent) SessionID() string {
	return a.sessionID
}

// SetFeedback replaces the agent's [Feedback]. A nil fb is ignored. Do not call
// it while [Agent.Process] is running.
func (a *Agent) SetFeedback(fb Feedback) {
	if fb == nil {
		return
	}
	a.feedback = fb
}

// Process runs one round: it adds userInput to the conversation and calls the
// model until a reply asks for no tools. It returns that reply as a [Response].
// An empty userInput adds no message.
//
// When a reply asks for tools, Process runs them at the same time and sends
// back the results in the order of the calls. When a tool fails, the model gets
// the error text and the round goes on.
//
// When Config.Interceptor is set, it can change the text, the model and the
// effort of this round; see [Interceptor].
//
// The tools offered to the model stay the same for the whole round. A tool
// added to the ToolBox during the round is offered from the next Process call.
// A call to a tool removed during the round fails with [tools.ErrToolNotFound],
// and the model gets that error text.
//
// Before it adds the user message, Process compacts the conversation, as
// [Agent.CompactContext] does, when the latest reply used more of the context
// window than Config.CompactionThresholdPercent allows. It uses the model and
// the effort of this round. If the compaction fails, the round goes on.
//
// Process returns [ErrNoSession] when there is no session, [ErrMaxIterations]
// when it reaches Config.MaxIterations, or the error of the model call.
//
// After a failed model call, call Process with an empty userInput to try again
// from the same point. With new input, the result depends on which call failed.
// If it was the first call of the round, the new input replaces the unanswered
// user message. If it was a later call, the messages of the failed round stay,
// because its tools have already run.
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

// CompactContext replaces the older turns with a summary written by the agent's
// current model and effort. It keeps the system message and the last turn,
// without the model's thinking. [Agent.Process] compacts when the context
// window fills up. Call CompactContext to reduce token cost sooner.
//
// compacted is false, and the conversation does not change, when there is
// nothing to summarize or the summary fails. When the summary fails, err is the
// error of the model call, or [ErrEmptySummary] when the reply has no text.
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
