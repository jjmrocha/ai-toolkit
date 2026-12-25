package llm

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/jjmrocha/go-algo/fn"
)

const (
	orTypeFunction = "function"
	orEffortNone   = "none"
)

var orEffortLevels = map[Effort]string{
	EffortLow:    "minimal",
	EffortMedium: "medium",
	EffortMax:    "max",
}

var orCacheEphemeral = &orCacheControl{Type: "ephemeral"}

func toORMessages(messages []Message) ([]orMessage, error) {
	convertedMessages := make([]orMessage, 0, len(messages))

	for _, m := range messages {
		switch m.Role() {
		case SystemRole:
			msg := messageValue[SystemMessage](m)
			orMsg := orMessage{
				Role:    string(SystemRole),
				Content: msg.Content,
			}
			convertedMessages = append(convertedMessages, orMsg)
		case UserRole:
			msg := messageValue[UserMessage](m)
			orMsg := orMessage{
				Role:    string(UserRole),
				Content: msg.Content,
			}
			convertedMessages = append(convertedMessages, orMsg)
		case AssistantRole:
			msg := messageValue[AssistantMessage](m)
			toolCalls, err := toORToolCalls(msg.ToolCalls)
			if err != nil {
				return nil, err
			}

			orMsg := orMessage{
				Role:      string(AssistantRole),
				Content:   msg.Content,
				ToolCalls: toolCalls,
			}
			convertedMessages = append(convertedMessages, orMsg)
		case ToolRole:
			msg := messageValue[ToolMessage](m)
			orMsg := orMessage{
				Role:       string(ToolRole),
				Content:    msg.Content,
				ToolCallID: msg.ToolCallID,
			}
			convertedMessages = append(convertedMessages, orMsg)
		}
	}

	return convertedMessages, nil
}

func toORToolCalls(calls []ToolCall) ([]orToolCall, error) {
	var toolCalls []orToolCall

	for _, call := range calls {
		arguments := call.Arguments
		if arguments == nil {
			arguments = map[string]any{}
		}

		args, err := json.Marshal(arguments)
		if err != nil {
			return nil, fmt.Errorf("openrouter: encoding tool call arguments: %w", err)
		}

		toolCall := orToolCall{
			ID:   call.ID,
			Type: orTypeFunction,
			Function: orToolCallFunction{
				Name:      call.Name,
				Arguments: string(args),
			},
		}
		toolCalls = append(toolCalls, toolCall)
	}

	return toolCalls, nil
}

func toORReasoning(e Effort) *orReasoning {
	if e == EffortOff {
		disabled := false
		return &orReasoning{Enabled: &disabled}
	}

	return &orReasoning{Effort: orEffortLevels[e]}
}

func toORTools(tools []Tool) []orTool {
	if len(tools) == 0 {
		return nil
	}

	return fn.Map(tools, func(t Tool) orTool {
		return orTool{
			Type: orTypeFunction,
			Function: orToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Schema,
			},
		}
	})
}

func fromORToAssistantMessage(stream *orStream) (*AssistantMessage, error) {
	result := AssistantMessage{
		Content:    stream.content.String(),
		StopReason: stream.finishReason,
		Stats: Stats{
			PromptTokens:     stream.usage.PromptTokens,
			OutputTokens:     stream.usage.CompletionTokens,
			TotalTokens:      stream.usage.TotalTokens,
			CacheWriteTokens: stream.usage.PromptTokensDetails.CacheWriteTokens,
			CacheReadTokens:  stream.usage.PromptTokensDetails.CachedTokens,
		},
	}

	for _, call := range stream.toolCalls {
		var args map[string]any

		if call.Function.Arguments != "" {
			byteArgs := []byte(call.Function.Arguments)
			if err := json.Unmarshal(byteArgs, &args); err != nil {
				return nil, fmt.Errorf("openrouter: decoding tool call arguments: %w", err)
			}
		}

		call := ToolCall{
			ID:        call.ID,
			Name:      call.Function.Name,
			Arguments: args,
		}
		result.ToolCalls = append(result.ToolCalls, call)
	}

	return &result, nil
}

func fromORToModelInfo(models []orModel, id string) (*ModelInfo, error) {
	model, found := fn.Find(models, func(m orModel) bool { return m.ID == id })
	if !found {
		return nil, fmt.Errorf("openrouter: %w: %q", ErrModelNotFound, id)
	}

	if model.ContextLength == 0 {
		return nil, fmt.Errorf("openrouter: %w: %q", ErrMissingContextLength, id)
	}

	return &ModelInfo{
		Provider:    ProviderOpenRouter,
		Name:        id,
		ContextSize: model.ContextLength,
		Capabilities: Capabilities{
			Tools:   slices.Contains(model.SupportedParameters, "tools"),
			Efforts: toOREfforts(model),
			Images:  slices.Contains(model.Architecture.InputModalities, "image"),
		},
	}, nil
}

func toOREfforts(model orModel) []Effort {
	mandatory := model.Reasoning.Mandatory
	if !mandatory && !slices.Contains(model.SupportedParameters, "reasoning") {
		return []Effort{EffortOff}
	}

	var efforts []Effort
	if !mandatory {
		efforts = append(efforts, EffortOff)
	}

	levels := fn.Filter(model.Reasoning.SupportedEfforts, func(level string) bool {
		return level != orEffortNone
	})
	switch len(levels) {
	case 0, 1:
		return append(efforts, EffortMax)
	case 2:
		return append(efforts, EffortLow, EffortMax)
	default:
		return append(efforts, EffortLow, EffortMedium, EffortMax)
	}
}
