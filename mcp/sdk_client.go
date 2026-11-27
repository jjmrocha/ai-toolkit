package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/jjmrocha/ai-toolkit/internal/command"
	"github.com/jjmrocha/ai-toolkit/llm"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	mcpClientName           = "ai-toolkit"
	mcpClientVersion        = "0.1.0"
	defaultToolErrorText    = "MCP tool returned an error"
	defaultResourceMIMEType = "application/octet-stream"
)

func (cfg ClientConfig) newTransport() sdk.Transport {
	if cfg.transport != nil {
		return cfg.transport()
	}

	return commandTransport(cfg)
}

func commandTransport(cfg ClientConfig) sdk.Transport {
	cmd := exec.Command(cfg.Command, cfg.Args...) //nolint:gosec // command and args are operator-provided configuration
	cmd.Env = command.InheritedEnv(cfg.InheritEnv)

	return &sdk.CommandTransport{Command: cmd}
}

func (c *Client) connect(ctx context.Context) error {
	impl := sdk.Implementation{
		Name:    mcpClientName,
		Version: mcpClientVersion,
	}

	options := sdk.ClientOptions{
		ToolListChangedHandler:      c.toolListChanged,
		ProgressNotificationHandler: c.progressNotification,
	}

	client := sdk.NewClient(&impl, &options)

	session, err := client.Connect(ctx, c.config.newTransport(), nil)
	if err != nil {
		return fmt.Errorf("error starting mcp %s: %w", c.config.Name, err)
	}

	c.session = session

	go c.wait()

	return nil
}

func (c *Client) toolListChanged(ctx context.Context, _ *sdk.ToolListChangedRequest) {
	go c.refreshTools(context.WithoutCancel(ctx))
}

func (c *Client) progressNotification(_ context.Context, req *sdk.ProgressNotificationClientRequest) {
	if token, ok := req.Params.ProgressToken.(string); ok {
		c.requests.reset(token)
	}
}

func (c *Client) wait() {
	_ = c.session.Wait()

	c.disconnected()
}

func (c *Client) supportsTools() bool {
	res := c.session.InitializeResult()
	if res == nil || res.Capabilities == nil {
		return true
	}

	return res.Capabilities.Tools != nil
}

func (c *Client) instructions() string {
	res := c.session.InitializeResult()
	if res == nil {
		return ""
	}

	return res.Instructions
}

func (c *Client) listTools(ctx context.Context) ([]llm.Tool, error) {
	var tools []llm.Tool

	for tool, err := range c.session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}

		schema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("unexpected schema type %T", tool.InputSchema)
		}

		spec := llm.Tool{
			Name:        tool.Name,
			Description: tool.Description,
			Schema:      schema,
		}

		tools = append(tools, spec)
	}

	return tools, nil
}

func (c *Client) execute(ctx context.Context, token string, name string, args map[string]any) (string, error) {
	params := sdk.CallToolParams{
		Meta:      sdk.Meta{"progressToken": token},
		Name:      name,
		Arguments: args,
	}

	res, err := c.session.CallTool(ctx, &params)
	if err != nil {
		return "", fmt.Errorf("calling tool %s: %w", name, err)
	}

	if res.IsError {
		return "", fmt.Errorf("tool %s reported an error: %s", name, errorText(res))
	}

	return contentText(res), nil
}

func errorText(res *sdk.CallToolResult) string {
	parts := make([]string, 0, len(res.Content))

	for _, c := range res.Content {
		if t, ok := c.(*sdk.TextContent); ok {
			if text := strings.TrimSpace(t.Text); text != "" {
				parts = append(parts, text)
			}
		}
	}

	if len(parts) == 0 {
		return defaultToolErrorText
	}

	return strings.Join(parts, "\n\n")
}

func contentText(res *sdk.CallToolResult) string {
	parts := make([]string, 0, len(res.Content))

	for _, c := range res.Content {
		switch t := c.(type) {
		case *sdk.TextContent:
			parts = append(parts, t.Text)
		case *sdk.ImageContent:
			parts = append(parts, fmt.Sprintf("[image: %s, %d bytes]", t.MIMEType, len(t.Data)))
		case *sdk.AudioContent:
			parts = append(parts, fmt.Sprintf("[audio: %s, %d bytes]", t.MIMEType, len(t.Data)))
		case *sdk.ResourceLink:
			parts = append(parts, fmt.Sprintf("[resource: %s]", t.URI))
		case *sdk.EmbeddedResource:
			parts = append(parts, embeddedResourceText(t))
		}
	}

	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}

	if res.StructuredContent != nil {
		if encoded, err := json.Marshal(res.StructuredContent); err == nil {
			return string(encoded)
		}
	}

	return ""
}

func embeddedResourceText(resource *sdk.EmbeddedResource) string {
	if resource.Resource == nil {
		return "[embedded resource]"
	}

	if resource.Resource.Text != "" {
		return resource.Resource.Text
	}

	mimeType := resource.Resource.MIMEType
	if mimeType == "" {
		mimeType = defaultResourceMIMEType
	}

	return fmt.Sprintf("[embedded resource: %s (%s, %d bytes)]",
		resource.Resource.URI,
		mimeType,
		len(resource.Resource.Blob))
}
