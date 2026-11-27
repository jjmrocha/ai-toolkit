package decision

import "fmt"

func toORQuestions(questions map[string]Question) map[string]orQuestion {
	converted := make(map[string]orQuestion, len(questions))

	for id, q := range questions {
		switch question := q.(type) {
		case YesNo:
			converted[id] = orQuestion{
				Type:         "noul",
				Instructions: question.Instructions,
				Criteria:     toORYesNoCriteria(question),
			}
		case Choice:
			converted[id] = orQuestion{
				Type:         "choice",
				Instructions: question.Instructions,
				Criteria:     toORChoiceCriteria(question),
			}
		case Score:
			converted[id] = orQuestion{
				Type:         "score",
				Instructions: question.Instructions,
				Criteria:     question.Levels,
			}
		}
	}

	return converted
}

func toORYesNoCriteria(question YesNo) any {
	if question.True == "" && question.False == "" {
		return nil
	}

	return map[string]string{"true": question.True, "false": question.False}
}

func toORChoiceCriteria(question Choice) map[string]*string {
	criteria := make(map[string]*string, len(question.Options))

	for option, description := range question.Options {
		if description == "" {
			criteria[option] = nil
			continue
		}

		criteria[option] = &description
	}

	return criteria
}

func fromORToResponse(resp orDecisionResponse, questions map[string]Question) (*Response, error) {
	answers := make(map[string]Answer, len(questions))

	for id, q := range questions {
		apiAnswer, ok := resp.Answers[id]
		if !ok {
			return nil, fmt.Errorf("openrouter: %w for question %q", ErrMissingAnswer, id)
		}

		switch question := q.(type) {
		case YesNo:
			answers[id] = YesNoAnswer{Value: apiAnswer.Noul}
		case Choice:
			answers[id] = ChoiceAnswer{
				Selected:      apiAnswer.Choice,
				Probabilities: apiAnswer.Probabilities,
				Confidence:    apiAnswer.Confidence,
			}
		case Score:
			answer, err := fromORToScoreAnswer(apiAnswer, question)
			if err != nil {
				return nil, fmt.Errorf("openrouter: question %q: %w", id, err)
			}

			answers[id] = answer
		}
	}

	return &Response{
		Answers: answers,
		Stats:   Stats{PromptTokens: resp.Usage.InputTokens},
	}, nil
}

func fromORToScoreAnswer(apiAnswer orAnswer, question Score) (ScoreAnswer, error) {
	probabilities := make([]float64, len(question.Levels))

	for key, probability := range apiAnswer.Probabilities {
		level, err := toLevel(key, len(probabilities))
		if err != nil {
			return ScoreAnswer{}, err
		}

		probabilities[level] = probability
	}

	return ScoreAnswer{
		Score:         apiAnswer.Score,
		Probabilities: probabilities,
		Confidence:    apiAnswer.Confidence,
	}, nil
}
