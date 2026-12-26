package agent

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Feedback receives the events of an [Agent], so a caller can follow its
// progress. Install one with [Agent.SetFeedback]. The default is [NopFeedback],
// and [NewStdoutFeedback] prints events.
//
// The agent waits for each method, so methods must not block. Tools can run at
// the same time, so methods must be safe for concurrent use.
type Feedback interface {
	// ToolCalled fires just before a tool runs. callID is the
	// [llm.ToolCall.ID], and [Feedback.ToolReturned] gets the same one. args
	// are the arguments from the model, decoded from JSON, so numbers are
	// float64. The tool gets the same map, so do not change it.
	ToolCalled(callID, toolName string, args map[string]any)
	// ToolReturned fires just after a tool ends. Events of other calls can come
	// between it and its [Feedback.ToolCalled]. result is empty when err is not
	// nil. elapsed is how long the call took.
	ToolReturned(callID, toolName string, result string, err error, elapsed time.Duration)
	// InterimTextReceived fires when a reply that asks for tools also has text.
	// It does not fire for the final answer, which is in [Response.Content].
	InterimTextReceived(content string)
	// ContextCompacted fires when a summary has replaced the older turns.
	ContextCompacted()
	// ContextCompactionFailed fires when the summary fails. err is the error of
	// the model call, or [ErrEmptySummary]. The conversation does not change.
	ContextCompactionFailed(err error)
	// TokensUsed fires after each reply, the final answer included, with the
	// tokens of that reply. cacheReadTokens is the part of the prompt read from
	// the prompt cache. It does not fire for a compaction summary.
	TokensUsed(totalTokens, cacheReadTokens int)
	// SessionReset fires when [Agent.ResetSession] clears a session.
	SessionReset()
	// SessionStarted fires when [Agent.StartSession] starts a conversation
	// without restored messages.
	SessionStarted()
	// SessionResumed fires when [Agent.StartSession] restores at least one
	// message. It replaces [Feedback.SessionStarted].
	SessionResumed(sessionID string)
	// SessionClosed fires on every [Agent.Close] call.
	SessionClosed()
}

type writerFeedback struct {
	mu  sync.Mutex
	out io.Writer
}

// NewStdoutFeedback returns a [Feedback] that prints each event to standard
// output. Install it with [Agent.SetFeedback].
func NewStdoutFeedback() Feedback {
	return NewWriterFeedback(os.Stdout)
}

// NewWriterFeedback returns a [Feedback] that prints each event to w. Install
// it with [Agent.SetFeedback].
func NewWriterFeedback(w io.Writer) Feedback {
	return &writerFeedback{
		out: w,
	}
}

func (w *writerFeedback) printLine(values ...any) {
	w.mu.Lock()
	defer w.mu.Unlock()

	_, _ = fmt.Fprintln(w.out, values...)
}

func (w *writerFeedback) ToolCalled(callID, toolName string, args map[string]any) {
	if len(args) == 0 {
		w.printLine("Tool called:", toolName, callID)
		return
	}

	w.printLine("Tool called:", toolName, callID, args)
}

func (w *writerFeedback) ToolReturned(callID, toolName string, result string, err error, elapsed time.Duration) {
	if err != nil {
		w.printLine("Tool failed:", toolName, callID, err, elapsed)
		return
	}

	w.printLine("Tool returned:", toolName, callID, result, elapsed)
}

func (w *writerFeedback) InterimTextReceived(content string) {
	w.printLine("Interim text received:", content)
}

func (w *writerFeedback) ContextCompacted() {
	w.printLine("Context was compacted")
}

func (w *writerFeedback) ContextCompactionFailed(err error) {
	w.printLine("Context compaction failed:", err)
}

func (w *writerFeedback) TokensUsed(totalTokens, _ int) {
	w.printLine("Tokens used:", totalTokens)
}

func (w *writerFeedback) SessionReset() {
	w.printLine("Session reset")
}

func (w *writerFeedback) SessionStarted() {
	w.printLine("New session started")
}

func (w *writerFeedback) SessionResumed(sessionID string) {
	w.printLine("Session resumed:", sessionID)
}

func (w *writerFeedback) SessionClosed() {
	w.printLine("Session closed")
}

// NopFeedback is a [Feedback] that ignores every event. It is the default.
// Embed it in your own type to handle only some events:
//
//	type toolLogger struct{ agent.NopFeedback }
//
//	func (toolLogger) ToolCalled(_, name string, _ map[string]any) { log.Println(name) }
type NopFeedback struct{}

// ToolCalled does nothing.
func (NopFeedback) ToolCalled(_, _ string, _ map[string]any) {
}

// ToolReturned does nothing.
func (NopFeedback) ToolReturned(_, _ string, _ string, _ error, _ time.Duration) {
}

// InterimTextReceived does nothing.
func (NopFeedback) InterimTextReceived(_ string) {
}

// ContextCompacted does nothing.
func (NopFeedback) ContextCompacted() {
}

// ContextCompactionFailed does nothing.
func (NopFeedback) ContextCompactionFailed(_ error) {
}

// TokensUsed does nothing.
func (NopFeedback) TokensUsed(_, _ int) {
}

// SessionReset does nothing.
func (NopFeedback) SessionReset() {
}

// SessionStarted does nothing.
func (NopFeedback) SessionStarted() {
}

// SessionResumed does nothing.
func (NopFeedback) SessionResumed(_ string) {
}

// SessionClosed does nothing.
func (NopFeedback) SessionClosed() {
}
