package llm

// RoleName identifies the role of a chat [Message].
type RoleName string

const (
	// SystemRole marks a [SystemMessage].
	SystemRole RoleName = "system"
	// UserRole marks a [UserMessage].
	UserRole RoleName = "user"
	// AssistantRole marks an [AssistantMessage].
	AssistantRole RoleName = "assistant"
	// ToolRole marks a [ToolMessage].
	ToolRole RoleName = "tool"
)

// Message is a chat message. Only the message types in this package implement
// it. Role returns the message's role.
type Message interface {
	Role() RoleName
	isMessage()
}

func messageValue[T Message](m Message) T {
	if v, ok := m.(T); ok {
		return v
	}

	return *(any(m).(*T))
}

// SystemMessage carries instructions that steer the model's behavior.
type SystemMessage struct {
	// Content is the instruction text.
	Content string
}

// Role returns [SystemRole].
func (SystemMessage) Role() RoleName {
	return SystemRole
}

func (SystemMessage) isMessage() {}

// UserMessage carries input from the end user.
type UserMessage struct {
	// Content is the user's input text.
	Content string
}

// Role returns [UserRole].
func (UserMessage) Role() RoleName {
	return UserRole
}

func (UserMessage) isMessage() {}

// AssistantMessage is a reply from the model. Only a message returned by
// [LLM.Chat] has Stats, StopReason, Model and Effort.
type AssistantMessage struct {
	// Content is the reply text, empty when the model only asked for tool calls.
	Content string
	// ToolCalls are the tools the model asks the caller to run. Empty for a
	// final answer.
	ToolCalls []ToolCall
	// Stats is the token usage of the request that produced this message.
	Stats Stats

	// StopReason is the reason the provider gave for the end of the reply, in
	// the provider's own words. For example, Anthropic uses "end_turn" and
	// "max_tokens", and OpenRouter and llama.cpp use "stop" and "length".
	StopReason string

	// Model is the id of the model named in the request.
	Model string
	// Effort is the effort named in the request, or [EffortOff] when it was
	// empty.
	Effort Effort

	raw any
}

// ToolCall is the model's request to run a [Tool].
type ToolCall struct {
	// ID links the call to its [ToolMessage].
	ID string
	// Name is the tool's name.
	Name string
	// Arguments are the arguments from the model, decoded from JSON.
	Arguments map[string]any
}

// Stats is the token usage of one response.
type Stats struct {
	// PromptTokens is the number of tokens in the request, cached ones
	// included.
	PromptTokens int
	// OutputTokens is the number of tokens generated in the response.
	OutputTokens int
	// TotalTokens is the number of tokens in the request and the response.
	TotalTokens int
	// CacheWriteTokens is the number of prompt tokens written to the prompt
	// cache. Always zero for [ProviderOllama] and [ProviderLlamaCpp], which do
	// not report it.
	CacheWriteTokens int
	// CacheReadTokens is the number of prompt tokens read from the prompt cache.
	// Zero when the provider does not report it.
	CacheReadTokens int
}

// Role returns [AssistantRole].
func (AssistantMessage) Role() RoleName {
	return AssistantRole
}

func (AssistantMessage) isMessage() {}

// ToolMessage gives the result of a [ToolCall] to the model. Set both
// ToolCallID and ToolName, because Ollama matches the result by name and the
// other providers match it by ID.
type ToolMessage struct {
	// ToolCallID is the ID of the [ToolCall].
	ToolCallID string
	// ToolName is the name of the tool that produced the result.
	ToolName string
	// Content is the tool's result.
	Content string
}

// Role returns [ToolRole].
func (ToolMessage) Role() RoleName {
	return ToolRole
}

func (ToolMessage) isMessage() {}
