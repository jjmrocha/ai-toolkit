package decision

import (
	"fmt"
	"strconv"
	"time"
)

// Answer is the answer to one question: a [YesNoAnswer] for a [YesNo], a
// [ChoiceAnswer] for a [Choice] and a [ScoreAnswer] for a [Score]. Read it with
// a type assertion or a type switch.
type Answer interface {
	isAnswer()
}

// YesNoAnswer is the answer to a [YesNo] question.
type YesNoAnswer struct {
	// Value is the probability that the answer is yes, from 0 (no) to 1 (yes).
	Value float64
}

func (YesNoAnswer) isAnswer() {}

// ChoiceAnswer is the answer to a [Choice] question.
type ChoiceAnswer struct {
	// Selected is the most probable option.
	Selected string
	// Probabilities maps each option to its probability. They sum to 1.
	Probabilities map[string]float64
	// Confidence is how concentrated Probabilities is, from 0 to 1: how sure the
	// model is, not how likely it is to be right.
	Confidence float64
}

func (ChoiceAnswer) isAnswer() {}

// ScoreAnswer is the answer to a [Score] question.
type ScoreAnswer struct {
	// Score is the probability-weighted position across the levels, from 0 to the
	// last level's index. It can fall between two levels.
	Score float64
	// Probabilities is each level's probability, indexed like the question's
	// Levels. They sum to 1.
	Probabilities []float64
	// Confidence is how concentrated Probabilities is, from 0 to 1: how sure the
	// model is, not how likely it is to be right.
	Confidence float64
}

func (ScoreAnswer) isAnswer() {}

// Response holds the answers to a [Request].
type Response struct {
	// Answers maps each identifier from Request.Questions to its answer.
	Answers map[string]Answer
	// Stats is the usage of the request.
	Stats Stats
}

// Stats is the usage of one request.
type Stats struct {
	// PromptTokens is the number of tokens in the request.
	PromptTokens int
	// Duration is how long the provider call took, timed by
	// [Decision.Ask].
	Duration time.Duration
}

func toLevel(key string, levels int) (int, error) {
	level, err := strconv.Atoi(key)
	if err != nil {
		return 0, fmt.Errorf("level %q is not a number", key)
	}

	if level < 0 || level >= levels {
		return 0, fmt.Errorf("level %d is outside the %d levels asked", level, levels)
	}

	return level, nil
}
