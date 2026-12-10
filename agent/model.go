package agent

import (
	"time"

	"github.com/jjmrocha/ai-toolkit/llm"
)

// Metadata describes how one [Agent.Process] call was served.
type Metadata struct {
	// Stats is the final reply's token usage, not the whole round's.
	llm.Stats
	// Iterations is the number of model/tool rounds before the final reply.
	Iterations int
	// ToolCalls is the number of tools run in the round.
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
	// LLMDuration is the time spent in model calls.
	LLMDuration time.Duration
	// ToolDuration is the time spent running tools.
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
