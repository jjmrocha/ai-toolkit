package decision

import (
	"context"
	"fmt"
	"time"
)

// Decision is a client for one decision model on one provider. Create
// one with [New]. It is safe for concurrent use.
type Decision struct {
	provider decisionProvider
	model    string
}

// New creates a [Decision] for the provider named in cfg. It returns
// [ErrMissingProvider] or [ErrMissingModel] when those fields are empty,
// [ErrMissingAPIKey] when APIKey is empty for [ProviderOpenRouter], and
// [ErrUnsupportedProvider] for an unknown provider.
func New(cfg Config) (*Decision, error) {
	if cfg.Provider == "" {
		return nil, ErrMissingProvider
	}

	if cfg.Model == "" {
		return nil, ErrMissingModel
	}

	switch cfg.Provider {
	case ProviderOpenRouter:
		p, err := newOpenRouter(cfg)
		if err != nil {
			return nil, err
		}

		return &Decision{provider: p, model: cfg.Model}, nil
	case ProviderOllama:
		return &Decision{provider: newOllama(cfg), model: cfg.Model}, nil
	case ProviderLlamaCpp:
		return &Decision{provider: newLlamaCpp(cfg), model: cfg.Model}, nil
	default:
		return nil, ErrUnsupportedProvider
	}
}

// Ask sends req.Questions about req.State to the model and returns one answer
// per question, keyed by the request's identifiers, with the call's usage in
// [Stats]. It returns [ErrNoQuestions] when there are no questions,
// [ErrInvalidQuestion] when one is malformed, [ErrMissingAnswer] when the
// provider leaves one unanswered, or the provider's error.
func (d *Decision) Ask(ctx context.Context, req Request) (*Response, error) {
	if len(req.Questions) == 0 {
		return nil, ErrNoQuestions
	}

	for id, q := range req.Questions {
		if err := validateQuestion(id, q); err != nil {
			return nil, err
		}
	}

	start := time.Now()

	resp, err := d.provider.ask(ctx, d.model, req)
	if err != nil {
		return nil, err
	}

	resp.Stats.Duration = time.Since(start)

	return resp, nil
}

func validateQuestion(id string, q Question) error {
	switch question := q.(type) {
	case YesNo:
		if (question.True == "") != (question.False == "") {
			return fmt.Errorf("%w: yes/no question %q describes one answer, expected both or neither", ErrInvalidQuestion, id)
		}
	case Choice:
		if len(question.Options) < 2 {
			return fmt.Errorf("%w: choice question %q has %d options, expected 2 or more", ErrInvalidQuestion, id, len(question.Options))
		}
	case Score:
		if len(question.Levels) < 2 {
			return fmt.Errorf("%w: score question %q has %d levels, expected 2 or more", ErrInvalidQuestion, id, len(question.Levels))
		}
	default:
		return fmt.Errorf("%w: question %q is not a YesNo, Choice or Score value", ErrInvalidQuestion, id)
	}

	return nil
}

// CurrentModel returns the model the client uses.
func (d *Decision) CurrentModel() string {
	return d.model
}
