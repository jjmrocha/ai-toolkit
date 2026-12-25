package agent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jjmrocha/ai-toolkit/llm"
)

const (
	defaultCompactionThresholdPercent = 85
	summaryPrefix                     = "Summary of the conversation so far:\n"
	summarySystemPrompt               = "You compress a conversation into a concise summary. " +
		"Preserve the facts, decisions, and tool results needed to continue the task. " +
		"Reply with the summary only."
)

func lastTurnStart(messages []llm.Message) int {
	for i, msg := range slices.Backward(messages) {
		if _, ok := msg.(llm.UserMessage); ok {
			return i
		}
	}

	return len(messages) - 1
}

func onlySummary(messages []llm.Message) bool {
	if len(messages) != 1 {
		return false
	}

	msg, ok := messages[0].(llm.UserMessage)

	return ok && strings.HasPrefix(msg.Content, summaryPrefix)
}

func lastReply(messages []llm.Message) (llm.AssistantMessage, bool) {
	for _, msg := range slices.Backward(messages) {
		if reply, ok := msg.(llm.AssistantMessage); ok {
			return reply, true
		}
	}

	return llm.AssistantMessage{}, false
}

func renderConversation(messages []llm.Message) string {
	var b strings.Builder

	for _, m := range messages {
		switch v := m.(type) {
		case llm.UserMessage:
			fmt.Fprintf(&b, "User: %s\n", v.Content)
		case llm.AssistantMessage:
			if v.Content != "" {
				fmt.Fprintf(&b, "Assistant: %s\n", v.Content)
			}
			for _, tc := range v.ToolCalls {
				fmt.Fprintf(&b, "Assistant called tool %s with %v\n", tc.Name, tc.Arguments)
			}
		case llm.ToolMessage:
			fmt.Fprintf(&b, "Tool %s result: %s\n", v.ToolName, v.Content)
		}
	}

	return b.String()
}

func withoutThinking(m llm.Message) llm.Message {
	reply, ok := m.(llm.AssistantMessage)
	if !ok {
		return m
	}

	return llm.AssistantMessage{
		Content:    reply.Content,
		ToolCalls:  reply.ToolCalls,
		Stats:      reply.Stats,
		StopReason: reply.StopReason,
		Model:      reply.Model,
		Effort:     reply.Effort,
	}
}
