package llm

// Effort sets how much the model reasons before it answers. Each provider gets
// its own equivalent of the level. An empty Effort means [EffortOff].
type Effort string

const (
	// EffortOff asks for as little reasoning as the provider allows:
	//
	//   - OpenRouter turns reasoning off, and rejects the request when the
	//     model cannot stop reasoning.
	//   - Ollama turns reasoning off, or uses the lowest level when the model
	//     cannot stop reasoning.
	//   - Anthropic uses the same level as [EffortLow], because turning
	//     reasoning off is not safe with tool calls.
	//   - llama.cpp asks the model not to reason, but some models still do. A
	//     model with no off level uses its default, which can be more than
	//     [EffortLow].
	//
	// [Capabilities.Efforts] tells whether a model accepts EffortOff.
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
