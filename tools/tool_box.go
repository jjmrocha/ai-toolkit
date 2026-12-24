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

// MaxToolNameLength is the longest tool name every provider accepts. It is
// Anthropic's limit, the strictest.
const MaxToolNameLength = 64

// Handler runs a tool call and returns the result sent back to the model, or an
// error. The context is the caller's; honor it in any I/O. The arguments are
// decoded from JSON, so numbers arrive as float64. [Arguments] reads them with
// typed accessors. An agent can run several calls at the same time, also of one
// tool, so a Handler must be safe for concurrent use.
type Handler func(context.Context, map[string]any) (string, error)

// Interceptor decides whether a tool call may run. [ToolBox.Execute] calls it
// after finding the tool and before the [Handler] runs, with the same context,
// the definition of the tool that will run and the call the model made.
// Returning an error blocks the call. It must not modify the tool's schema or
// the call's arguments. Several calls can run at the same time, so it must be
// safe for concurrent use.
type Interceptor func(ctx context.Context, tool llm.Tool, call llm.ToolCall) error

// ToolBox pairs [llm.Tool] definitions with the handlers that run them.
// [ToolBox.Add] registers a tool, replacing one of the same name, and
// [ToolBox.AddNew] registers it only when the name is free. [ToolBox.Tools]
// lists the definitions for the model, and [ToolBox.Execute] runs a call the
// model made.
//
// A ToolBox is safe for concurrent use. Tools can be added and removed while
// other goroutines list or run them, which is what happens when an MCP server
// changes its tools at runtime.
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

// Clone returns a new ToolBox with the same tools, handlers and [Interceptor].
// Adding or removing tools, or setting the interceptor, in one does not change
// the other. The handlers themselves are shared.
func (tb *ToolBox) Clone() *ToolBox {
	tb.mu.RLock()
	defer tb.mu.RUnlock()

	return &ToolBox{
		tools:       maps.Clone(tb.tools),
		interceptor: tb.interceptor,
	}
}

// ValidToolName reports whether [ToolBox.Add] accepts name: 1 to
// [MaxToolNameLength] characters, each a letter, digit, underscore or hyphen.
// Use it to check a name that comes from outside, such as an MCP server.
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

// SanitizeToolName replaces every character the providers reject with an
// underscore. The result is pure ASCII, so it can be truncated by byte. It does
// not enforce [MaxToolNameLength]; the caller shortens the result if needed.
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

// Add registers tool with the handler that runs it, replacing any tool of the
// same name. It returns [ErrInvalidToolName], registering nothing, if
// [ValidToolName] rejects tool.Name, and [ErrNilHandler] if handler is nil.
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

// AddNew registers tool as [ToolBox.Add] does, but returns [ErrToolNameTaken],
// registering nothing, if a tool of the same name is already registered.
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

// Remove unregisters the tool named name. It does nothing if there is none.
func (tb *ToolBox) Remove(name string) {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	delete(tb.tools, name)
}

// Tools returns every registered tool's definition, sorted by name, for
// [llm.LLM.Chat]. The fixed order keeps the tools section of the prompt the same
// across requests, which prompt caching relies on.
func (tb *ToolBox) Tools() []llm.Tool {
	tb.mu.RLock()
	defer tb.mu.RUnlock()

	tools := make([]llm.Tool, 0, len(tb.tools))

	for _, name := range slices.Sorted(maps.Keys(tb.tools)) {
		tools = append(tools, tb.tools[name].tool)
	}

	return tools
}

// SetInterceptor sets i as the [Interceptor] [ToolBox.Execute] consults before
// it runs any tool, replacing the previous one. A nil i removes it, which is
// the default.
//
// It covers every tool in the box, whether a pack, an MCP server or the caller
// registered it, so it is the one place to enforce a policy. Execute wraps and
// returns the error i returns. An agent loop that reports failed calls to the
// model reports a blocked one the same way, so the model learns the call was
// refused.
func (tb *ToolBox) SetInterceptor(i Interceptor) {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	tb.interceptor = i
}

// Execute runs the handler for call and wraps the result in an
// [llm.ToolMessage] ready to append to the conversation. ctx is passed to the
// handler. It returns [ErrToolNotFound] if no tool matches call.Name, and a
// wrapped error if the [Interceptor] blocks the call or the handler fails. If
// ctx is done once the [Interceptor] returns, it returns the wrapped context
// error and does not run the handler. The message carries both ToolCallID and
// ToolName, so it works with every provider.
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

// Tool returns the definition of the tool named name, or false if there is
// none. The Schema map is the one the tool was registered with; do not modify
// it.
func (tb *ToolBox) Tool(name string) (llm.Tool, bool) {
	tb.mu.RLock()
	defer tb.mu.RUnlock()

	e, ok := tb.tools[name]
	if !ok {
		return llm.Tool{}, false
	}

	return e.tool, true
}
