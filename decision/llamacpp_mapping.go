package decision

import "fmt"

const (
	llamaCppTypeYesNo  = "noul"
	llamaCppTypeChoice = "choice"
	llamaCppTypeScore  = "score"
)

func toLlamaCppQuestions(questions map[string]Question) map[string]llamaCppQuestion {
	converted := make(map[string]llamaCppQuestion, len(questions))

	for id, q := range questions {
		switch question := q.(type) {
		case YesNo:
			converted[id] = llamaCppQuestion{
				Type:         llamaCppTypeYesNo,
				Instructions: question.Instructions,
				Criteria:     toLlamaCppYesNoCriteria(question),
			}
		case Choice:
			converted[id] = llamaCppQuestion{
				Type:         llamaCppTypeChoice,
				Instructions: question.Instructions,
				Criteria:     toLlamaCppChoiceCriteria(question),
			}
		case Score:
			converted[id] = llamaCppQuestion{
				Type:         llamaCppTypeScore,
				Instructions: question.Instructions,
				Criteria:     question.Levels,
			}
		}
	}

	return converted
}

func toLlamaCppYesNoCriteria(question YesNo) any {
	if question.True == "" && question.False == "" {
		return nil
	}

	return llamaCppYesNoCriteria{True: question.True, False: question.False}
}

func toLlamaCppChoiceCriteria(question Choice) map[string]*string {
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

func fromLlamaCppToResponse(resp llamaCppDecisionResponse, questions map[string]Question) (*Response, error) {
	answers := make(map[string]Answer, len(questions))

	for id, q := range questions {
		apiAnswer, ok := resp.Answers[id]
		if !ok {
			return nil, fmt.Errorf("llamacpp: %w for question %q", ErrMissingAnswer, id)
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
			answer, err := fromLlamaCppToScoreAnswer(apiAnswer, question)
			if err != nil {
				return nil, fmt.Errorf("llamacpp: question %q: %w", id, err)
			}

			answers[id] = answer
		}
	}

	return &Response{
		Answers: answers,
		Stats:   Stats{PromptTokens: resp.Usage.InputTokens},
	}, nil
}

func fromLlamaCppToScoreAnswer(apiAnswer llamaCppAnswer, question Score) (ScoreAnswer, error) {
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
