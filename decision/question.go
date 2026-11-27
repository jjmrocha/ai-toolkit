package decision

// Question is a question to ask about a state. [Decision.Ask] accepts only
// [YesNo], [Choice] and [Score] values.
type Question interface {
	isQuestion()
}

// YesNo is a yes/no question. Its [YesNoAnswer] is the probability of yes.
type YesNo struct {
	// Instructions is the yes/no question.
	Instructions string
	// True describes what a yes means. Optional, but set it together with False:
	// [Decision.Ask] rejects a question that describes only one answer.
	True string
	// False describes what a no means. Optional, but set together with True.
	False string
}

func (YesNo) isQuestion() {}

// Choice asks the model to pick one of several options. Its [ChoiceAnswer]
// gives the option picked and each option's probability.
type Choice struct {
	// Instructions is what the model should decide.
	Instructions string
	// Options maps each option to its description, which may be empty.
	// [Decision.Ask] rejects a question with fewer than two options.
	Options map[string]string
}

func (Choice) isQuestion() {}

// Score asks the model to rate the state on ordered levels. Its [ScoreAnswer]
// gives a probability-weighted position across them.
type Score struct {
	// Instructions is what the model should rate.
	Instructions string
	// Levels describes each level, lowest first. [Decision.Ask] rejects a
	// question with fewer than two levels.
	Levels []string
}

func (Score) isQuestion() {}

// Request is a state and the questions to ask about it. The questions are
// answered in parallel, and none sees another's answer.
type Request struct {
	// State is the content to judge.
	State string
	// Questions maps an identifier of the caller's choosing to each question. The
	// identifiers key [Response.Answers] and are not sent to the model.
	Questions map[string]Question
}
