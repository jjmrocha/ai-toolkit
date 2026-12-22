package agent

import (
	"time"

	"github.com/jjmrocha/ai-toolkit/llm"
)

// Metadata describes how one [Agent.Process] call was served.
type Metadata struct {
	// Stats is the final reply's token usage, not the whole round's.
	llm.Stats
	// Iterations is the number of model calls before the final reply. Each one
	// asked for tools.
	Iterations int
	// ToolCalls is the number of tool calls in the round, failed ones included.
	ToolCalls int
	// StopReason is the provider's own reason the final reply stopped, such as
	// "end_turn" or "max_tokens". A reply cut short shows the provider's length
	// limit value.
	StopReason string
	// Model is the id of the model that produced the final reply. Empty when
	// the model client did not set it on the reply.
	Model string
	// Effort is the reasoning effort of the final reply. Empty when the model
	// client did not set it on the reply.
	Effort llm.Effort
	// LLMDuration is the time spent in the round's model calls. It leaves out the
	// call that writes a compaction summary.
	LLMDuration time.Duration
	// ToolDuration is the time the round waited for its tools to finish. The
	// tools of one reply run at the same time, so this is the wall time, not the
	// sum of each call's time.
	ToolDuration time.Duration
}

// Response is what [Agent.Process] returns: the model's final answer and
// [Metadata] on how it was produced.
type Response struct {
	// Content is the final answer's text.
	Content string
	// Metadata is the round's token usage and timing.
	Metadata Metadata
}
