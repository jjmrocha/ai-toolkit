package llm

func toLlamaCppMessages(messages []Message) []llamaCppMessage {
	convertedMessages := make([]llamaCppMessage, 0, len(messages))

	for _, m := range messages {
		switch m.Role() {
		case SystemRole:
			msg := messageValue[SystemMessage](m)
			llamaCppMsg := llamaCppMessage{
				Role:    string(SystemRole),
				Content: msg.Content,
			}
			convertedMessages = append(convertedMessages, llamaCppMsg)
		case UserRole:
			msg := messageValue[UserMessage](m)
			llamaCppMsg := llamaCppMessage{
				Role:    string(UserRole),
				Content: msg.Content,
			}
			convertedMessages = append(convertedMessages, llamaCppMsg)
		case AssistantRole:
			msg := messageValue[AssistantMessage](m)
			llamaCppMsg := llamaCppMessage{
				Role:    string(AssistantRole),
				Content: msg.Content,
			}
			convertedMessages = append(convertedMessages, llamaCppMsg)
		}
	}

	return convertedMessages
}

func toLlamaCppReasoningEffort(e Effort) string {
	if e == EffortOff {
		return "none"
	}

	return e.reasoningLevel()
}

func fromLlamaCppToAssistantMessage(stream *llamaCppStream) *AssistantMessage {
	return &AssistantMessage{
		Content:    stream.content.String(),
		StopReason: stream.finishReason,
		Stats: Stats{
			PromptTokens:    stream.usage.PromptTokens,
			OutputTokens:    stream.usage.CompletionTokens,
			TotalTokens:     stream.usage.TotalTokens,
			CacheReadTokens: stream.usage.PromptTokensDetails.CachedTokens,
		},
	}
}
