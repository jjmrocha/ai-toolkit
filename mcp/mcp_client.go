package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/tools"
	"github.com/jjmrocha/go-algo/token"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultToolCallTimeout = 60 * time.Second
	listToolsTimeout       = 30 * time.Second
	toolNameHashLength     = 6
)

// Client registers one MCP server's tools in a [tools.ToolBox] and owns the
// server's process. Create one with [NewClient] and always defer
// [Client.Close]. A server that changes its tool list gets its tools registered
// again automatically. It is safe for concurrent use.
type Client struct {
	config ClientConfig

	session  *sdk.ClientSession
	requests *pendingRequest

	registering sync.Mutex

	mu        sync.Mutex
	connected bool
	toolBox   *tools.ToolBox
	tools     []string
}

// NewClient launches the MCP server described by cfg, completes the handshake
// and registers the server's tools in tb, all bounded by ctx. Each tool is
// registered as "<ClientConfig.Name>__<tool>", or under its own name when
// [ClientConfig.NoToolPrefix] is set, with a handler that forwards the call to
// the server. A name the providers would reject is rewritten, not dropped; the
// server is still called by its own name. Tools in
// [ClientConfig.ExcludedTools] are skipped, and so are tools missing from a
// non-empty [ClientConfig.IncludedTools]. A server whose handshake declared
// no tools capability is not asked for a list: nothing is registered and the
// server keeps running for whatever else it offers. A server that declared no
// capabilities at all is asked anyway. A nil tb registers nothing, for a
// client used only through [Client.CallTool].
//
// The server runs until [Client.Close], which removes its tools from tb again.
// It returns [ErrNameRequired] or [ErrCommandRequired] if cfg is incomplete,
// [tools.ErrToolNameTaken] if [ClientConfig.NoToolPrefix] is set and a tool name
// is already in tb, or an error if the server fails to start, the handshake
// fails or its tools cannot be registered. On a registration error the server is
// stopped before NewClient returns.
func NewClient(ctx context.Context, cfg ClientConfig, tb *tools.ToolBox) (*Client, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	c := &Client{
		config:    cfg,
		connected: true,
		requests:  newPendingRequest(cfg.toolCallTimeout()),
	}

	if err := c.connect(ctx); err != nil {
		return nil, err
	}

	if tb == nil {
		return c, nil
	}

	c.mu.Lock()
	c.toolBox = tb
	c.mu.Unlock()

	if err := c.registerTools(ctx); err != nil {
		c.Close()
		return nil, err
	}

	return c, nil
}

// Name returns the client's name, which prefixes the tools it registers unless
// [ClientConfig.NoToolPrefix] is set.
func (c *Client) Name() string {
	return c.config.Name
}

func (c *Client) disconnected() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.removeTools(nil)
	c.connected = false
}

func (c *Client) refreshTools(parent context.Context) {
	c.mu.Lock()
	hasToolBox := c.toolBox != nil
	c.mu.Unlock()

	if !hasToolBox {
		return
	}

	ctx, cancel := context.WithTimeout(parent, listToolsTimeout)
	defer cancel()

	_ = c.registerTools(ctx)
}

// Connected reports whether the server process is still running. It is false
// once the process has exited, whether it was closed, died, or was stopped
// because its output could not be read.
func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.connected
}

// Instructions returns the instructions the server sent in its handshake,
// labeled with the client's name, or nil if it sent none. They are captured at
// startup and do not change.
func (c *Client) Instructions() *Instruction {
	instructions := c.instructions()
	if instructions == "" {
		return nil
	}

	return &Instruction{
		Name: c.config.Name,
		Text: instructions,
	}
}

// Close stops the server process and removes the client's tools from the
// [tools.ToolBox]. It removes them by name, so it also removes a tool that
// replaced one of them. Calls still waiting on the server are aborted. It is safe
// to call more than once.
func (c *Client) Close() {
	_ = c.session.Close()

	c.disconnected()
}

func (c *Client) registerTools(ctx context.Context) error {
	if !c.supportsTools() {
		return nil
	}

	c.registering.Lock()
	defer c.registering.Unlock()

	serverTools, err := c.listTools(ctx)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.connected {
		return nil
	}

	registered := make([]string, 0, len(serverTools))

	var clashes error

	for _, tool := range serverTools {
		serverName := tool.Name

		if c.excluded(serverName) {
			continue
		}

		tool.Name = c.toolName(serverName, registered)

		if err := c.addTool(tool, c.makeHandler(serverName)); err != nil {
			clashes = errors.Join(clashes, err)
			continue
		}

		registered = append(registered, tool.Name)
	}

	c.removeTools(registered)

	return clashes
}

func (c *Client) addTool(tool llm.Tool, handler tools.Handler) error {
	if c.config.NoToolPrefix && !slices.Contains(c.tools, tool.Name) {
		return c.toolBox.AddNew(tool, handler)
	}

	return c.toolBox.Add(tool, handler)
}

// CallTool calls the server's tool named tool with args and returns its text
// result, as a tool registered by [NewClient] would: under
// [ClientConfig.ToolCallTimeout], with nil args sent as an empty object. tool
// is the server's own name for it, not the namespaced one, and it is called
// even if [ClientConfig.ExcludedTools] lists it or [ClientConfig.IncludedTools]
// leaves it out. It returns an error when the call fails or the server reports
// one, and an error matching [ErrRequestTimeout] when the server goes quiet for
// longer than the timeout.
func (c *Client) CallTool(ctx context.Context, tool string, args map[string]any) (string, error) {
	return c.makeHandler(tool)(ctx, args)
}

func (c *Client) removeTools(kept []string) {
	for _, tool := range c.tools {
		if !slices.Contains(kept, tool) {
			c.toolBox.Remove(tool)
		}
	}

	c.tools = kept
}

func (c *Client) excluded(tool string) bool {
	if len(c.config.IncludedTools) > 0 && !slices.Contains(c.config.IncludedTools, tool) {
		return true
	}

	return slices.Contains(c.config.ExcludedTools, tool)
}

func (c *Client) toolName(tool string, taken []string) string {
	original := c.config.Name + "__" + tool
	if c.config.NoToolPrefix {
		original = tool
	}

	name := tools.SanitizeToolName(original)

	if len(name) <= tools.MaxToolNameLength && !slices.Contains(taken, name) {
		return name
	}

	suffix := "_" + hashToolName(original)
	keep := min(len(name), tools.MaxToolNameLength-len(suffix))

	return name[:keep] + suffix
}

func hashToolName(original string) string {
	sum := sha256.Sum256([]byte(original))

	return hex.EncodeToString(sum[:])[:toolNameHashLength]
}

func (c *Client) makeHandler(name string) tools.Handler {
	return func(parent context.Context, args map[string]any) (string, error) {
		requestToken := token.New()
		ctx := c.requests.newResettableTimeout(parent, requestToken)
		defer c.requests.stop(requestToken)

		if args == nil {
			args = map[string]any{}
		}

		result, err := c.execute(ctx, requestToken, name, args)
		if errors.Is(err, context.Canceled) && errors.Is(context.Cause(ctx), ErrRequestTimeout) {
			return "", fmt.Errorf("%w: %w", ErrRequestTimeout, err)
		}

		return result, err
	}
}
