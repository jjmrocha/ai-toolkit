package subagent

// Feedback receives the events of every run, so a caller can follow its
// progress. Install one with [Manager.SetFeedback]. The default is
// [NopFeedback].
//
// Every event carries the name of the sub-agent and the sessionID of the run.
// Each run has a different sessionID, so it tells apart runs of the same
// sub-agent.
//
// [Manager.Run] waits for each method, so methods must not block. Runs can
// happen at the same time, so methods must be safe for concurrent use.
type Feedback interface {
	// SubagentStarted fires when a run starts. It does not fire when
	// [Manager.Run] fails before the sub-agent starts, such as for an unknown
	// name.
	SubagentStarted(sessionID, agentName string)
	// SubagentFinished fires when a run ends, once for each
	// [Feedback.SubagentStarted]. err is the error [Manager.Run] returns, or
	// nil.
	SubagentFinished(sessionID, agentName string, err error)
	// ToolCalled fires just before the sub-agent runs a tool.
	ToolCalled(sessionID, agentName, toolName string)
	// TokensUsed fires after each reply of the sub-agent, the final answer
	// included, with the tokens of that reply. cacheReadTokens is the part of
	// the prompt read from the prompt cache.
	TokensUsed(sessionID, agentName string, totalTokens, cacheReadTokens int)
}

// NopFeedback is a [Feedback] that ignores every event. It is the default.
// Embed it in your own type to handle only some events:
//
//	type runLogger struct{ subagent.NopFeedback }
//
//	func (runLogger) SubagentStarted(sessionID, agentName string) { log.Println(sessionID, agentName) }
type NopFeedback struct{}

// SubagentStarted does nothing.
func (NopFeedback) SubagentStarted(_, _ string) {
}

// SubagentFinished does nothing.
func (NopFeedback) SubagentFinished(_, _ string, _ error) {
}

// ToolCalled does nothing.
func (NopFeedback) ToolCalled(_, _, _ string) {
}

// TokensUsed does nothing.
func (NopFeedback) TokensUsed(_, _ string, _, _ int) {
}
