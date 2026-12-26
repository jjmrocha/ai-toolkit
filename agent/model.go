package agent

import (
	"time"

	"github.com/jjmrocha/ai-toolkit/llm"
)

// Metadata describes one round of [Agent.Process].
type Metadata struct {
	// Stats is the token usage of the final reply, not of the whole round.
	llm.Stats
	// Iterations is the number of replies that asked for tools. The final reply
	// is not counted.
	Iterations int
	// ToolCalls is the number of tool calls in the round, failed ones included.
	ToolCalls int
	// StopReason is the reason the provider gave for the end of the final
	// reply; see [llm.AssistantMessage.StopReason]. It shows whether a token
	// limit cut the reply.
	StopReason string
	// Model is the id of the model that wrote the final reply. Empty when the
	// [LLM] did not set it.
	Model string
	// Effort is the reasoning effort of the final reply. Empty when the [LLM]
	// did not set it.
	Effort llm.Effort
	// LLMDuration is the time spent in the round's model calls, without the
	// call that writes a compaction summary.
	LLMDuration time.Duration
	// ToolDuration is the time the round waited for tools. Tools that run at
	// the same time are not added together.
	ToolDuration time.Duration
}

// Response is the result of [Agent.Process].
type Response struct {
	// Content is the final answer's text.
	Content string
	// Metadata describes the round that produced the answer.
	Metadata Metadata
}
