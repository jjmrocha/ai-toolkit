package llm

// ChatRequest is one call to [LLM.Chat].
type ChatRequest struct {
	// Model is the id of the model to use. Required.
	Model string
	// Effort sets how much the model reasons before it answers. Empty means
	// [EffortOff].
	Effort Effort
	// Messages is the conversation to send.
	Messages []Message
	// Tools are the tools the model may call. Nil means none.
	Tools []Tool
}

// Tool describes a function the model may call. It is sent to the provider as a
// definition and runs nothing itself.
type Tool struct {
	// Name is the name the model calls the tool by.
	Name string
	// Description tells the model what the tool does and when to use it.
	Description string
	// Schema is the JSON Schema of the tool's parameters.
	Schema map[string]any
}

// ModelInfo describes a model offered by a provider.
type ModelInfo struct {
	// Provider is the model's provider.
	Provider Provider
	// Name is the model's id, as passed to [LLM.ModelInfo].
	Name string
	// ContextSize is the model's context window, in tokens. For [ProviderOllama]
	// it is the window the server uses for the model, when the server reports it,
	// as it does for a model with num_ctx. Otherwise it is the model's maximum,
	// and the server may use less. For [ProviderLlamaCpp] it is always the window
	// the server uses.
	ContextSize int
	// Capabilities lists the features the model supports.
	Capabilities Capabilities
}

// Capabilities tells which features a model supports. A false field means the
// provider did not report the feature.
type Capabilities struct {
	// Tools is true when the model can call the tools passed to [LLM.Chat].
	Tools bool
	// Reasoning is true when the model can think before it answers.
	Reasoning bool
	// ReasoningRequired is true when [EffortOff] cannot stop the model from
	// reasoning. [ProviderOpenRouter] then rejects EffortOff, [ProviderLlamaCpp]
	// uses the model's default level, and the other providers use their lowest
	// level. It is always true for [ProviderAnthropic].
	ReasoningRequired bool
	// Images is true when the model accepts images as input.
	Images bool
}

// Efforts returns the efforts the model accepts, from the least reasoning to the
// most. A model with ReasoningRequired has no [EffortOff], and a model without
// Reasoning has only EffortOff. It is never empty.
func (c Capabilities) Efforts() []Effort {
	switch {
	case c.ReasoningRequired:
		return []Effort{EffortLow, EffortMedium, EffortMax}
	case c.Reasoning:
		return []Effort{EffortOff, EffortLow, EffortMedium, EffortMax}
	default:
		return []Effort{EffortOff}
	}
}
