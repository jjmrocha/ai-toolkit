package subagent

import (
	"github.com/jjmrocha/ai-toolkit/agent"
)

type feedbackWrapper struct {
	agent.NopFeedback
	sessionID string
	name      string
	fb        Feedback
}

func newFeedbackWrapper(sessionID, name string, fb Feedback) *feedbackWrapper {
	return &feedbackWrapper{
		sessionID: sessionID,
		name:      name,
		fb:        fb,
	}
}

func (c *feedbackWrapper) ToolCalled(_, toolName string, _ map[string]any) {
	c.fb.ToolCalled(c.sessionID, c.name, toolName)
}

func (c *feedbackWrapper) TokensUsed(totalTokens, cacheReadTokens int) {
	c.fb.TokensUsed(c.sessionID, c.name, totalTokens, cacheReadTokens)
}
