package agent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jjmrocha/ai-toolkit/llm"
)

const (
	keptRecentTurns                   = 2
	defaultCompactionThresholdPercent = 85
	summaryPrefix                     = "Summary of the conversation so far:\n"
	summarySystemPrompt               = "You compress a conversation into a concise summary. " +
		"Preserve the facts, decisions, and tool results needed to continue the task. " +
		"Reply with the summary only."
)

func recentTurnsStart(messages []llm.Message) int {
	start := len(messages) - 1
	var turns int

	for i, msg := range slices.Backward(messages) {
		if _, ok := msg.(llm.UserMessage); !ok {
			continue
		}

		start = i
		turns++

		if turns == keptRecentTurns {
			break
		}
	}

	return start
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
