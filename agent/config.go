package agent

import (
	"context"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/skills"
	"github.com/jjmrocha/ai-toolkit/tools"
)

// SessionConfig is what a session starts with: the system prompt, the tools and
// skills the model may use, and the conversation to resume, if any. Pass it to
// [Agent.StartSession].
type SessionConfig struct {
	// Prompt becomes the system message, and survives [Agent.ResetSession].
	Prompt string
	// ToolBox holds the tools the model may call. Nil means no tools, except
	// those that load the skills in Skills.
	ToolBox *tools.ToolBox
	// Skills are the skills the model may load. Their tools are registered in
	// ToolBox until the session ends, and their catalog is appended to Prompt. Nil
	// or empty means no skills.
	Skills *skills.Collection
	// Messages resumes a saved conversation, such as one from [Agent.Messages].
	// They follow the system message built from Prompt, in order. Any
	// [llm.SystemMessage] among them is skipped, so the new Prompt applies. Nil or
	// empty starts a new conversation.
	Messages []llm.Message
	// ID identifies the session and is used as given, so a resumed conversation
	// keeps its id. Empty means [Agent.StartSession] creates a new one.
	ID string
}

// Interceptor sets the text, the model and the effort for a user message; see
// [Interception]. [Agent.Process] calls it once per round, before the first
// model call, with its own ctx, the conversation so far and the user's text.
// history is a copy of the messages before the new one, as [Agent.Messages]
// returns them, so changing it does not change the conversation. It is not
// called when userInput is empty. It runs inside [Agent.Process], so it should
// respect ctx and limit its own time.
type Interceptor func(ctx context.Context, history []llm.Message, userInput string) Interception

// Interception is what an [Interceptor] decides about one user message. The
// zero value changes nothing.
type Interception struct {
	// Text becomes the user message, in the model's input and in the
	// conversation. Empty keeps the user's text.
	Text string
	// Model is the id of the model that answers this message. It does not change
	// [Agent.ModelInfo]. Empty means the agent's current model.
	Model string
	// Effort is the reasoning effort for this message. It does not change
	// [Agent.Effort]. Empty means the agent's current effort; use
	// [llm.EffortOff] to turn reasoning off.
	Effort llm.Effort
}

// Config tunes an [Agent]. Model is required. The other fields have working
// zero values: no iteration limit, the default compaction threshold, no
// [Interceptor] and [llm.EffortOff].
type Config struct {
	// Model is the id of the model the agent starts with. [New] looks up its
	// details, and [Agent.ChangeModel] replaces it. Required.
	Model string
	// Effort is the reasoning effort the agent starts with. Empty means
	// [llm.EffortOff]. [Agent.ChangeEffort] replaces it.
	Effort llm.Effort
	// MaxIterations caps the model calls in one [Agent.Process] call. When the
	// last allowed reply still asks for tools, Process runs them and returns
	// [ErrMaxIterations]. Zero means no limit.
	MaxIterations int
	// CompactionThresholdPercent is the share of the context window, in percent,
	// above which [Agent.Process] summarizes the older turns. Zero means 85.
	// Outside 0 to 100, [New] returns [ErrInvalidThreshold].
	CompactionThresholdPercent int
	// Interceptor sets the text, the model and the effort for each user message.
	// Nil means the model sees the user's text as given, and the agent's current
	// model and effort are used.
	Interceptor Interceptor
}
