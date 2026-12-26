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

// Client runs one MCP server and keeps its tools registered in a
// [tools.ToolBox]. When the server changes its tool list, the Client updates
// the ToolBox. Create one with [NewClient] and always call [Client.Close]. It
// is safe for concurrent use.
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

// NewClient starts the MCP server described by cfg and registers its tools in
// tb. The server runs until [Client.Close]. ctx limits the startup, not the
// life of the server.
//
// Each tool is registered as "<Name>__<tool>", or under its own name when
// [ClientConfig.NoToolPrefix] is set. A name the providers would reject is
// changed to a valid one. [ClientConfig.IncludedTools] and
// [ClientConfig.ExcludedTools] choose which tools to register. A server that
// does not support tools runs without any.
//
// A nil tb registers nothing. Use it for a client you call only through
// [Client.CallTool].
//
// NewClient returns [ErrNameRequired] or [ErrCommandRequired] when cfg is
// incomplete, [tools.ErrToolNameTaken] when [ClientConfig.NoToolPrefix] is set
// and a name is already in tb, or an error when the server does not start or
// its tools cannot be registered. On an error, no server is left running.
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

// Name returns [ClientConfig.Name].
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

// Connected reports whether the client is still connected to the server. It is
// false after [Client.Close], and after the server exits.
func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.connected
}

// Instructions returns the instructions for the model that the server sent when
// it started, labeled with the client's name. It returns nil when the server
// sent none.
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

// Close stops the server and removes its tools from the [tools.ToolBox]. Calls
// in progress fail. It removes tools by name, so it also removes a tool that
// replaced one of them. It is safe to call more than once.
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

// CallTool calls a tool of the server and returns its result as text. tool is
// the server's own name for it, without the prefix. The filters in
// [ClientConfig] do not apply, so it can call a tool that is not registered. It
// returns [ErrRequestTimeout] when the call exceeds
// [ClientConfig.ToolCallTimeout], or an error when the call or the tool fails.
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
