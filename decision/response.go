package decision

import (
	"fmt"
	"strconv"
	"time"
)

// Answer is a [YesNoAnswer], a [ChoiceAnswer] or a [ScoreAnswer], depending on
// the type of the question. Read it with a type assertion or a type switch.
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
	// Confidence tells how sure the model is, from 0 to 1. It does not tell how
	// likely the answer is to be right.
	Confidence float64
}

func (ChoiceAnswer) isAnswer() {}

// ScoreAnswer is the answer to a [Score] question.
type ScoreAnswer struct {
	// Score is the average of the level indexes, weighted by their
	// probabilities. It goes from 0 to the index of the last level and can fall
	// between two levels.
	Score float64
	// Probabilities holds the probability of each level, in the order of the
	// question's Levels. They sum to 1.
	Probabilities []float64
	// Confidence tells how sure the model is, from 0 to 1. It does not tell how
	// likely the answer is to be right.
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
	// Duration is how long the provider call took.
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
