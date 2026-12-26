package agent

import (
	"context"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/skills"
	"github.com/jjmrocha/ai-toolkit/tools"
)

// SessionConfig configures a session. Pass it to [Agent.StartSession].
type SessionConfig struct {
	// Prompt becomes the system message. [Agent.ResetSession] keeps it.
	Prompt string
	// ToolBox holds the tools the model may call. Nil means no tools, except
	// those that load the skills in Skills.
	ToolBox *tools.ToolBox
	// Skills are the skills the model may load. Their tools are added to
	// ToolBox until the session ends, and their catalog is added to the system
	// message. Nil or empty means no skills.
	Skills *skills.Collection
	// Messages is a saved conversation to resume, such as one from
	// [Agent.Messages]. System messages in it are skipped, because Prompt
	// replaces them. The model's thinking is not restored. Nil or empty starts
	// a new conversation.
	Messages []llm.Message
	// ID identifies the session. Set it to keep the id of a resumed
	// conversation. Empty means [Agent.StartSession] creates a new id.
	ID string
}

// Interceptor chooses the text, the model and the effort for one user message;
// see [Interception]. [Agent.Process] calls it once per round, before the first
// model call, and passes its own ctx. It does not call it when userInput is
// empty. history is a copy of the conversation before the new message. A slow
// Interceptor delays the round, so respect ctx.
type Interceptor func(ctx context.Context, history []llm.Message, userInput string) Interception

// Interception is what an [Interceptor] decides about one user message. The
// zero value changes nothing.
type Interception struct {
	// Text replaces the user's text in the conversation. Empty keeps the user's
	// text.
	Text string
	// Model is the id of the model for this round only. Empty means the agent's
	// current model.
	Model string
	// Effort is the reasoning effort for this round only. Empty means the
	// agent's current effort. To turn reasoning off, use [llm.EffortOff].
	Effort llm.Effort
}

// Config configures an [Agent]. Only Model is required.
type Config struct {
	// Model is the id of the model the agent starts with. [New] looks up its
	// details, and [Agent.ChangeModel] replaces it. Required.
	Model string
	// Effort is the reasoning effort the agent starts with. Empty means
	// [llm.EffortOff]. [Agent.ChangeEffort] replaces it.
	Effort llm.Effort
	// MaxIterations limits the model calls in one [Agent.Process] call. When
	// the last allowed reply still asks for tools, Process runs them and
	// returns [ErrMaxIterations]. Zero means no limit.
	MaxIterations int
	// CompactionThresholdPercent is the percentage of the context window above
	// which [Agent.Process] summarizes the older turns. It must be from 0 to
	// 100. Zero means 85.
	CompactionThresholdPercent int
	// Interceptor chooses the text, the model and the effort for each user
	// message. Nil changes nothing.
	Interceptor Interceptor
}
