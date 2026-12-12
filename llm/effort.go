package llm

// Effort sets how much the model reasons ("thinks") before it answers. The
// values are relative levels: each provider maps them onto its own scale, so
// the same Effort is sent as different values to different providers.
// [LLM.Chat] treats an empty Effort as [EffortOff].
type Effort string

const (
	// EffortOff asks for as little reasoning as the provider allows. OpenRouter and
	// Ollama turn reasoning off. An OpenRouter model with
	// [Capabilities.ReasoningRequired] rejects it. Anthropic has no off switch that
	// is safe with tool calls, so it gets its lowest level, as with [EffortLow].
	EffortOff Effort = "off"
	// EffortLow requests a small amount of reasoning.
	EffortLow Effort = "low"
	// EffortMedium requests a moderate amount of reasoning.
	EffortMedium Effort = "medium"
	// EffortMax requests the most reasoning the provider allows.
	EffortMax Effort = "max"
)

// Validate returns [ErrInvalidEffort] when e is not a known level. An empty e
// is valid, and means [EffortOff].
func (e Effort) Validate() error {
	_, err := e.validated()
	return err
}

func (e Effort) validated() (Effort, error) {
	switch e {
	case "":
		return EffortOff, nil
	case EffortOff, EffortLow, EffortMedium, EffortMax:
		return e, nil
	default:
		return "", ErrInvalidEffort
	}
}

var effortLevels = map[Effort]string{
	EffortLow:    "low",
	EffortMedium: "medium",
	EffortMax:    "high",
}

func (e Effort) reasoningLevel() string {
	return effortLevels[e]
}
