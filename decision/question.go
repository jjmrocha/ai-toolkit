package decision

// Question is a question to ask about a state. [Decision.Ask] accepts only
// [YesNo], [Choice] and [Score] values.
type Question interface {
	isQuestion()
}

// YesNo is a yes/no question. Its [YesNoAnswer] is the probability of yes.
type YesNo struct {
	// Instructions is the question.
	Instructions string
	// True describes what a yes means. Set both True and False, or neither.
	True string
	// False describes what a no means. Set both True and False, or neither.
	False string
}

func (YesNo) isQuestion() {}

// Choice asks the model to pick one of several options. Its [ChoiceAnswer]
// gives the option picked and each option's probability.
type Choice struct {
	// Instructions is what the model should decide.
	Instructions string
	// Options maps each option to its description, which may be empty. At least
	// two are required.
	Options map[string]string
}

func (Choice) isQuestion() {}

// Score asks the model to rate the state on ordered levels. Its [ScoreAnswer]
// gives a position on them.
type Score struct {
	// Instructions is what the model should rate.
	Instructions string
	// Levels describes each level, lowest first. At least two are required.
	Levels []string
}

func (Score) isQuestion() {}

// Request is a state and the questions to ask about it. The model answers each
// question on its own, without the other answers.
type Request struct {
	// State is the content to judge.
	State string
	// Questions maps an identifier, chosen by the caller, to each question.
	// [Response.Answers] uses the same identifiers. They are not sent to the
	// model.
	Questions map[string]Question
}
