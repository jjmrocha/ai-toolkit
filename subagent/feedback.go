package subagent

// Feedback receives the events of every sub-agent run, so a caller can follow
// progress while the run blocks. Every event carries the sub-agent's name and the
// sessionID of the run. The sessionID is never empty. It is the same in all events
// of one run and different for every run, so it tells apart runs of the same
// sub-agent.
//
// Install a Feedback with [Manager.SetFeedback]; [NewManager] installs
// [NopFeedback]. Methods are called from inside [Manager.Run]. Runs can happen at
// the same time, so the methods must be safe for concurrent use, and they must
// not block.
type Feedback interface {
	// SubagentStarted fires when [Manager.Run] starts a run, after it has
	// accepted the prompt, found the sub-agent and created its agent.
	SubagentStarted(sessionID, agentName string)
	// SubagentFinished fires once after each [Feedback.SubagentStarted]. err is
	// nil on success, or the error [Manager.Run] returns.
	SubagentFinished(sessionID, agentName string, err error)
	// ToolCalled fires just before the sub-agent runs the named tool.
	ToolCalled(sessionID, agentName, toolName string)
	// TokensUsed fires after each response of the sub-agent, the final answer
	// included. totalTokens is that response's total. cacheReadTokens is the part
	// of that response's prompt read from the prompt cache.
	TokensUsed(sessionID, agentName string, totalTokens, cacheReadTokens int)
}

// NopFeedback is a [Feedback] that ignores every event. [NewManager] installs
// it. Embed it in your own type to handle only the events you care about:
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
