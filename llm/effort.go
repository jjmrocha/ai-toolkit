package llm

// Effort sets how much the model reasons ("thinks") before it answers. The
// values are relative levels: each provider maps them onto its own scale, so
// the same Effort is sent as different values to different providers.
// [LLM.Chat] treats an empty Effort as [EffortOff].
type Effort string

const (
	// EffortOff asks for as little reasoning as the provider allows. OpenRouter and
	// Ollama turn reasoning off. For a model whose [Capabilities.Efforts] has no
	// EffortOff, OpenRouter rejects it and Ollama uses the model's lowest level.
	// llama.cpp asks the model not to reason, but some models still do, and a
	// model with no off level uses its default, which can be more than
	// [EffortLow]. Anthropic has no off switch that is safe with tool calls, so it
	// gets its lowest level, as with EffortLow.
	EffortOff Effort = "off"
	// EffortLow requests a small amount of reasoning.
	EffortLow Effort = "low"
	// EffortMedium requests a moderate amount of reasoning.
	EffortMedium Effort = "medium"
	// EffortMax requests the most reasoning the provider allows.
	EffortMax Effort = "max"
)

// Normalize returns e, or [EffortOff] when e is empty. It returns
// [ErrInvalidEffort] when e is not a known level.
func (e Effort) Normalize() (Effort, error) {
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

func reasoningEfforts(reasoning, required bool) []Effort {
	switch {
	case required:
		return []Effort{EffortLow, EffortMedium, EffortMax}
	case reasoning:
		return []Effort{EffortOff, EffortLow, EffortMedium, EffortMax}
	default:
		return []Effort{EffortOff}
	}
}
