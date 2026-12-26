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
	// ErrInvalidQuestion is returned by [Decision.Ask], before it calls the
	// provider, for a [YesNo] that describes only one answer, a [Choice] with
	// fewer than two options, a [Score] with fewer than two levels, or a value
	// of any other type.
	ErrInvalidQuestion = errors.New("invalid question")
	// ErrMissingAnswer is returned by [Decision.Ask] when the provider does not
	// answer a question.
	ErrMissingAnswer = errors.New("missing answer")
)
