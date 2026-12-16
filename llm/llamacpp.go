package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-resty/resty/v2"
	"github.com/jjmrocha/ai-toolkit/internal/rest"
)

const (
	llamaCppBaseURL       = "http://localhost:9931"
	llamaCppChatEndpoint  = "/v1/chat/completions"
	llamaCppPropsEndpoint = "/props"
)

type llamaCpp struct {
	client    *resty.Client
	maxTokens int
}

func newLlamaCpp(cfg Config) *llamaCpp {
	if cfg.BaseURL == "" {
		cfg.BaseURL = llamaCppBaseURL
	}

	client := rest.NewClient(cfg.BaseURL)
	if cfg.APIKey != "" {
		client.SetAuthToken(cfg.APIKey)
	}

	return &llamaCpp{
		client:    client,
		maxTokens: cfg.MaxTokens,
	}
}

func (l *llamaCpp) chat(ctx context.Context, model string, effort Effort, messages []Message, tools []Tool) (*AssistantMessage, error) {
	convertedMessages, err := toLlamaCppMessages(messages)
	if err != nil {
		return nil, err
	}

	props, err := l.props(ctx, model)
	if err != nil {
		return nil, err
	}

	request := llamaCppChatRequest{
		Model:           model,
		Messages:        convertedMessages,
		Tools:           toLlamaCppTools(tools),
		MaxTokens:       l.maxTokens,
		ReasoningEffort: toLlamaCppReasoningEffort(effort, props.ChatTemplateCaps.ReasoningEffortLevels),
		Stream:          true,
		StreamOptions:   llamaCppStreamOptions{IncludeUsage: true},
	}

	resp, err := l.client.R().
		SetContext(ctx).
		SetBody(request).
		SetDoNotParseResponse(true).
		Post(llamaCppChatEndpoint)
	if err != nil {
		return nil, fmt.Errorf("llamacpp: sending request: %w", err)
	}

	body := rest.WithIdleTimeout(resp.RawBody(), rest.IdleTimeout)
	defer func() { _ = body.Close() }()

	if resp.IsError() {
		message, _ := io.ReadAll(body)
		return nil, fmt.Errorf("llamacpp: unexpected status %d: %s", resp.StatusCode(), message)
	}

	return readLlamaCppStream(body)
}

func readLlamaCppStream(body io.Reader) (*AssistantMessage, error) {
	var stream llamaCppStream

	for data, err := range rest.Events(body) {
		if err != nil {
			return nil, fmt.Errorf("llamacpp: reading stream: %w", err)
		}

		if data == "[DONE]" {
			return fromLlamaCppToAssistantMessage(&stream)
		}

		var chunk llamaCppStreamChunk
		err = json.Unmarshal([]byte(data), &chunk)
		if err != nil {
			return nil, fmt.Errorf("llamacpp: reading stream: %w", err)
		}

		err = stream.apply(chunk)
		if err != nil {
			return nil, err
		}
	}

	return nil, errors.New("llamacpp: stream ended before done")
}

type llamaCppStream struct {
	content      strings.Builder
	toolCalls    []llamaCppToolCall
	finishReason string
	usage        llamaCppUsage
}

func (s *llamaCppStream) apply(chunk llamaCppStreamChunk) error {
	if chunk.Error != nil {
		return fmt.Errorf("llamacpp: api error: %s", chunk.Error.Message)
	}

	if chunk.Usage != nil {
		s.usage = *chunk.Usage
	}

	for _, choice := range chunk.Choices {
		s.content.WriteString(choice.Delta.Content)

		if choice.FinishReason != "" {
			s.finishReason = choice.FinishReason
		}

		toolCalls, err := mergeLlamaCppToolCalls(s.toolCalls, choice.Delta.ToolCalls)
		if err != nil {
			return err
		}

		s.toolCalls = toolCalls
	}

	return nil
}

func mergeLlamaCppToolCalls(toolCalls []llamaCppToolCall, fragments []llamaCppStreamToolCall) ([]llamaCppToolCall, error) {
	for _, fragment := range fragments {
		if fragment.Index < 0 || fragment.Index > len(toolCalls) {
			return nil, fmt.Errorf("llamacpp: tool call index %d out of order", fragment.Index)
		}

		if fragment.Index == len(toolCalls) {
			var toolCall llamaCppToolCall
			toolCalls = append(toolCalls, toolCall)
		}

		toolCall := &toolCalls[fragment.Index]
		if fragment.ID != "" {
			toolCall.ID = fragment.ID
		}

		if fragment.Function.Name != "" {
			toolCall.Function.Name = fragment.Function.Name
		}

		toolCall.Function.Arguments += fragment.Function.Arguments
	}

	return toolCalls, nil
}

func (l *llamaCpp) modelInfo(ctx context.Context, model string) (*ModelInfo, error) {
	props, err := l.props(ctx, model)
	if err != nil {
		return nil, err
	}

	return fromLlamaCppToModelInfo(*props, model)
}

func (l *llamaCpp) props(ctx context.Context, model string) (*llamaCppPropsResponse, error) {
	var apiResp llamaCppPropsResponse
	resp, err := l.client.R().
		SetContext(ctx).
		SetQueryParam("model", model).
		SetResult(&apiResp).
		Get(llamaCppPropsEndpoint)
	if err != nil {
		return nil, fmt.Errorf("llamacpp: sending request: %w", err)
	}

	if isLlamaCppModelNotFound(resp) {
		return nil, fmt.Errorf("llamacpp: %w: %q", ErrModelNotFound, model)
	}

	if resp.IsError() {
		return nil, fmt.Errorf("llamacpp: unexpected status %d: %s", resp.StatusCode(), resp.String())
	}

	return &apiResp, nil
}

func isLlamaCppModelNotFound(resp *resty.Response) bool {
	return resp.StatusCode() == http.StatusBadRequest && strings.Contains(resp.String(), "not found")
}
