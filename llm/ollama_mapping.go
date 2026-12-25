package llm

import (
	"fmt"
	"slices"

	"github.com/jjmrocha/go-algo/fn"
	"github.com/jjmrocha/go-algo/token"
)

func toOllamaMessages(messages []Message) []ollamaMessage {
	convertedMessages := make([]ollamaMessage, 0, len(messages))

	for _, m := range messages {
		switch m.Role() {
		case SystemRole:
			msg := messageValue[SystemMessage](m)
			ollamaMsg := ollamaMessage{
				Role:    string(SystemRole),
				Content: msg.Content,
			}
			convertedMessages = append(convertedMessages, ollamaMsg)
		case UserRole:
			msg := messageValue[UserMessage](m)
			ollamaMsg := ollamaMessage{
				Role:    string(UserRole),
				Content: msg.Content,
			}
			convertedMessages = append(convertedMessages, ollamaMsg)
		case AssistantRole:
			msg := messageValue[AssistantMessage](m)
			ollamaMsg := ollamaMessage{
				Role:      string(AssistantRole),
				Content:   msg.Content,
				ToolCalls: fn.Map(msg.ToolCalls, toOllamaToolCall),
			}
			convertedMessages = append(convertedMessages, ollamaMsg)
		case ToolRole:
			msg := messageValue[ToolMessage](m)
			ollamaMsg := ollamaMessage{
				Role:     string(ToolRole),
				Content:  msg.Content,
				ToolName: msg.ToolName,
			}
			convertedMessages = append(convertedMessages, ollamaMsg)
		}
	}

	return convertedMessages
}

func toOllamaToolCall(call ToolCall) ollamaToolCall {
	return ollamaToolCall{
		Function: ollamaToolCallFunction{
			Name:      call.Name,
			Arguments: call.Arguments,
		},
	}
}

func toOllamaThink(e Effort) any {
	if e == EffortOff {
		return false
	}

	return e.reasoningLevel()
}

func toOllamaTools(tools []Tool) []ollamaTool {
	if len(tools) == 0 {
		return nil
	}

	return fn.Map(tools, func(t Tool) ollamaTool {
		return ollamaTool{
			Type: "function",
			Function: ollamaToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Schema,
			},
		}
	})
}

func fromOllamaToAssistantMessage(resp ollamaChatResponse) *AssistantMessage {
	return &AssistantMessage{
		Content:    resp.Message.Content,
		ToolCalls:  fn.Map(resp.Message.ToolCalls, fromOllamaToolCall),
		StopReason: resp.DoneReason,
		Stats: Stats{
			PromptTokens:    resp.PromptEvalCount,
			OutputTokens:    resp.EvalCount,
			TotalTokens:     resp.PromptEvalCount + resp.EvalCount,
			CacheReadTokens: resp.PromptEvalCachedCount,
		},
	}
}

func fromOllamaToolCall(call ollamaToolCall) ToolCall {
	return ToolCall{
		ID:        token.New(),
		Name:      call.Function.Name,
		Arguments: call.Function.Arguments,
	}
}

func fromOllamaToModelInfo(resp ollamaShowResponse, model string) (*ModelInfo, error) {
	arch, ok := resp.ModelInfo["general.architecture"].(string)
	if !ok {
		return nil, fmt.Errorf("ollama: %w: %q", ErrMissingContextLength, model)
	}

	ctxLen, ok := resp.ModelInfo[arch+".context_length"].(float64)
	if !ok || ctxLen == 0 {
		return nil, fmt.Errorf("ollama: %w: %q", ErrMissingContextLength, model)
	}

	contextSize := int(ctxLen)
	if resp.ServingContextLength > 0 {
		contextSize = min(contextSize, resp.ServingContextLength)
	}

	reasoning := slices.Contains(resp.Capabilities, "thinking")
	canTurnOff := slices.Contains(resp.Thinking.Values, any(false))
	required := len(resp.Thinking.Values) > 0 && !canTurnOff

	return &ModelInfo{
		Provider:    ProviderOllama,
		Name:        model,
		ContextSize: contextSize,
		Capabilities: Capabilities{
			Tools:   slices.Contains(resp.Capabilities, "tools"),
			Efforts: reasoningEfforts(reasoning, required),
			Images:  slices.Contains(resp.Capabilities, "vision"),
		},
	}, nil
}
