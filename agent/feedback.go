package agent

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Feedback receives an [Agent]'s events as they happen, so a caller can follow
// progress without affecting the conversation. Methods are called from inside
// the [Agent] method that causes the event, such as [Agent.Process], and must
// not block. The tools of one reply run at the same time, so
// [Feedback.ToolCalled] and [Feedback.ToolReturned] can be called from several
// goroutines at once, and implementations must be safe for concurrent use.
// [New] installs [NopFeedback]; pass [NewStdoutFeedback] to [Agent.SetFeedback]
// to print events.
type Feedback interface {
	// ToolCalled fires just before the agent runs the named tool, with the
	// arguments the model passed: nil when there are none, and with JSON types, so
	// numbers are float64. The tool runs with this map; do not modify it. callID
	// is the call's [llm.ToolCall.ID], which the call's result also carries, and
	// [Feedback.ToolReturned] gets the same callID for this call. With the
	// providers in the llm package it is never empty.
	ToolCalled(callID, toolName string, args map[string]any)
	// ToolReturned fires just after the agent runs the named tool. It follows its
	// [Feedback.ToolCalled], with the same callID, but the events of other calls
	// can come between the two. result is what the tool returned, empty when err
	// is not nil. elapsed is how long the call took.
	ToolReturned(callID, toolName string, result string, err error, elapsed time.Duration)
	// InterimTextReceived fires when a response that asks for tools also has text,
	// before [Feedback.TokensUsed] for it. It never fires for empty text or for
	// the final answer, which is in [Response.Content].
	InterimTextReceived(content string)
	// ContextCompacted fires when older turns have been replaced by their summary,
	// in [Agent.Process] or [Agent.CompactContext].
	ContextCompacted()
	// ContextCompactionFailed fires when the model call that writes the summary
	// fails, with that call's error, or with [ErrEmptySummary] when its reply has no
	// text. The conversation is left as it was.
	// [Agent.Process] goes on with the round, and tries again in a later call.
	ContextCompactionFailed(err error)
	// TokensUsed fires after each response, the final answer included, so token
	// usage can be tracked while the round runs. totalTokens is that response's
	// total. cacheReadTokens is the part of that response's prompt read from the
	// prompt cache. The model call that writes a compaction summary does not fire
	// it.
	TokensUsed(totalTokens, cacheReadTokens int)
	// SessionReset fires when [Agent.ResetSession] clears a session.
	SessionReset()
	// SessionStarted fires when [Agent.StartSession] begins a new conversation.
	SessionStarted()
	// SessionResumed fires instead of [Feedback.SessionStarted] when
	// [Agent.StartSession] restores at least one message from
	// SessionConfig.Messages. sessionID is the session's id; see
	// [Agent.SessionID].
	SessionResumed(sessionID string)
	// SessionClosed fires when [Agent.Close] ends a session.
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

// NopFeedback is a [Feedback] that ignores every event. [New] installs it.
// Embed it in your own type to handle only the events you care about:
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
