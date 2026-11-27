package decision

import "errors"

// Errors returned by the decision package.
var (
	// ErrMissingProvider is returned by [New] when Config.Provider is empty.
	ErrMissingProvider = errors.New("missing provider")
	// ErrUnsupportedProvider is returned by [New] when Config.Provider is not a
	// known [Provider].
	ErrUnsupportedProvider = errors.New("unsupported provider")
	// ErrMissingAPIKey is returned by [New] when Config.APIKey is empty for
	// [ProviderOpenRouter].
	ErrMissingAPIKey = errors.New("missing api_key")
	// ErrMissingModel is returned by [New] when Config.Model is empty.
	ErrMissingModel = errors.New("missing model")
	// ErrNoQuestions is returned by [Decision.Ask] when Request.Questions
	// is empty.
	ErrNoQuestions = errors.New("no questions")
	// ErrInvalidQuestion is returned by [Decision.Ask], before calling the
	// provider, when a question is not a [YesNo], [Choice] or [Score] value, a
	// [YesNo] describes one answer but not the other, a [Choice] has fewer than
	// two options or a [Score] fewer than two levels.
	ErrInvalidQuestion = errors.New("invalid question")
	// ErrMissingAnswer is returned by [Decision.Ask] when the provider
	// answers fewer questions than were asked.
	ErrMissingAnswer = errors.New("missing answer")
)
