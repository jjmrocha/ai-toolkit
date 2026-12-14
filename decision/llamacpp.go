package decision

import (
	"context"
	"fmt"

	"github.com/go-resty/resty/v2"
	"github.com/jjmrocha/ai-toolkit/internal/rest"
)

const (
	llamaCppBaseURL          = "http://localhost:9931"
	llamaCppDecisionEndpoint = "/v1/systemone"
)

type llamaCpp struct {
	client *resty.Client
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
		client: client,
	}
}

func (l *llamaCpp) ask(ctx context.Context, model string, req Request) (*Response, error) {
	request := llamaCppDecisionRequest{
		Model:     model,
		State:     req.State,
		Questions: toLlamaCppQuestions(req.Questions),
	}

	var apiResp llamaCppDecisionResponse
	resp, err := l.client.R().
		SetContext(ctx).
		SetBody(request).
		SetResult(&apiResp).
		Post(llamaCppDecisionEndpoint)
	if err != nil {
		return nil, fmt.Errorf("llamacpp: sending request: %w", err)
	}

	if resp.IsError() {
		return nil, fmt.Errorf("llamacpp: unexpected status %d: %s", resp.StatusCode(), resp.String())
	}

	return fromLlamaCppToResponse(apiResp, req.Questions)
}
