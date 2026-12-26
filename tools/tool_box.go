package tools

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/jjmrocha/ai-toolkit/llm"
)

// MaxToolNameLength is the longest tool name that every provider accepts.
const MaxToolNameLength = 64

// Handler runs a tool call and returns the result for the model. The arguments
// are decoded from JSON, so numbers are float64. Read them with [Arguments]. An
// agent can run several calls at the same time, so a Handler must be safe for
// concurrent use.
type Handler func(context.Context, map[string]any) (string, error)

// Interceptor decides whether a tool call may run. [ToolBox.Execute] calls it
// before the [Handler], with the definition of the tool and the call from the
// model. To block the call, return an error. Do not change the schema or the
// arguments. An Interceptor must be safe for concurrent use.
type Interceptor func(ctx context.Context, tool llm.Tool, call llm.ToolCall) error

// ToolBox holds tools: each [llm.Tool] definition with the [Handler] that runs
// it. Add tools with [ToolBox.Add], pass [ToolBox.Tools] to the model, and run
// its calls with [ToolBox.Execute]. It is safe for concurrent use, so tools can
// change while others run.
type ToolBox struct {
	mu          sync.RWMutex
	tools       map[string]entry
	interceptor Interceptor
}

type entry struct {
	tool    llm.Tool
	handler Handler
}

// NewToolBox returns an empty [ToolBox].
func NewToolBox() *ToolBox {
	return &ToolBox{
		tools: make(map[string]entry),
	}
}

// Clone returns a copy with the same tools and [Interceptor]. Later changes to
// one ToolBox do not affect the other. Both share the handlers.
func (tb *ToolBox) Clone() *ToolBox {
	tb.mu.RLock()
	defer tb.mu.RUnlock()

	return &ToolBox{
		tools:       maps.Clone(tb.tools),
		interceptor: tb.interceptor,
	}
}

// ValidToolName reports whether every provider accepts name. A valid name has 1
// to [MaxToolNameLength] characters, each a letter from a to z in either case,
// a digit, an underscore or a hyphen.
func ValidToolName(name string) bool {
	if name == "" || len(name) > MaxToolNameLength {
		return false
	}

	for _, r := range name {
		if !validToolNameRune(r) {
			return false
		}
	}

	return true
}

// SanitizeToolName replaces every character that [ValidToolName] rejects with
// an underscore. It does not shorten a name longer than [MaxToolNameLength].
func SanitizeToolName(name string) string {
	return strings.Map(func(r rune) rune {
		if validToolNameRune(r) {
			return r
		}

		return '_'
	}, name)
}

func validToolNameRune(r rune) bool {
	return r == '_' || r == '-' ||
		(r >= '0' && r <= '9') ||
		(r >= 'a' && r <= 'z') ||
		(r >= 'A' && r <= 'Z')
}

// Add registers tool with the handler that runs it, and replaces any tool with
// the same name. It returns [ErrInvalidToolName] when [ValidToolName] rejects
// the name, and [ErrNilHandler] when handler is nil.
func (tb *ToolBox) Add(tool llm.Tool, handler Handler) error {
	e, err := newEntry(tool, handler)
	if err != nil {
		return err
	}

	tb.mu.Lock()
	defer tb.mu.Unlock()

	tb.tools[tool.Name] = e

	return nil
}

// AddNew registers tool as [ToolBox.Add] does, but returns [ErrToolNameTaken]
// when the name is already registered.
func (tb *ToolBox) AddNew(tool llm.Tool, handler Handler) error {
	e, err := newEntry(tool, handler)
	if err != nil {
		return err
	}

	tb.mu.Lock()
	defer tb.mu.Unlock()

	if _, taken := tb.tools[tool.Name]; taken {
		return fmt.Errorf("%w: %q", ErrToolNameTaken, tool.Name)
	}

	tb.tools[tool.Name] = e

	return nil
}

func newEntry(tool llm.Tool, handler Handler) (entry, error) {
	if !ValidToolName(tool.Name) {
		return entry{}, fmt.Errorf("%w: %q", ErrInvalidToolName, tool.Name)
	}

	if handler == nil {
		return entry{}, fmt.Errorf("%w: %q", ErrNilHandler, tool.Name)
	}

	return entry{tool: tool, handler: handler}, nil
}

// Remove removes the tool called name. It does nothing when there is none.
func (tb *ToolBox) Remove(name string) {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	delete(tb.tools, name)
}

// Tools returns the definitions of all tools, for llm.ChatRequest.Tools. They
// are sorted by name, because prompt caching needs the same order in every
// request.
func (tb *ToolBox) Tools() []llm.Tool {
	tb.mu.RLock()
	defer tb.mu.RUnlock()

	tools := make([]llm.Tool, 0, len(tb.tools))

	for _, name := range slices.Sorted(maps.Keys(tb.tools)) {
		tools = append(tools, tb.tools[name].tool)
	}

	return tools
}

// SetInterceptor sets the [Interceptor] that checks every call to a tool in
// this ToolBox, including the tools of packs and MCP servers. It replaces the
// previous one, and a nil i removes it. When i returns an error,
// [ToolBox.Execute] returns that error wrapped.
func (tb *ToolBox) SetInterceptor(i Interceptor) {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	tb.interceptor = i
}

// Execute runs the handler for call and returns its result as an
// [llm.ToolMessage], ready to add to the conversation. It returns
// [ErrToolNotFound] when no tool has the name in call, or a wrapped error when
// the [Interceptor] blocks the call, the handler fails, or ctx ends before the
// handler starts.
func (tb *ToolBox) Execute(ctx context.Context, call llm.ToolCall) (*llm.ToolMessage, error) {
	tb.mu.RLock()
	e, ok := tb.tools[call.Name]
	interceptor := tb.interceptor
	tb.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrToolNotFound, call.Name)
	}

	if interceptor != nil {
		if err := interceptor(ctx, e.tool, call); err != nil {
			return nil, fmt.Errorf("tool call %s blocked: %w", call.Name, err)
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("tool call %s: %w", call.Name, err)
	}

	result, err := e.handler(ctx, call.Arguments)
	if err != nil {
		return nil, fmt.Errorf("error executing tool %s: %w", call.Name, err)
	}

	return &llm.ToolMessage{
		ToolCallID: call.ID,
		ToolName:   call.Name,
		Content:    result,
	}, nil
}

// Tool returns the definition of the tool called name, or false when there is
// none. Do not change its Schema, which the ToolBox shares.
func (tb *ToolBox) Tool(name string) (llm.Tool, bool) {
	tb.mu.RLock()
	defer tb.mu.RUnlock()

	e, ok := tb.tools[name]
	if !ok {
		return llm.Tool{}, false
	}

	return e.tool, true
}
