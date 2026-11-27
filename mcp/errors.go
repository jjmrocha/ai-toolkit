package mcp

import (
	"errors"
)

// Errors reported by the mcp package.
var (
	// ErrNameRequired is returned by [NewClient] and [Manager.Register] when
	// ClientConfig.Name is empty.
	ErrNameRequired = errors.New("MCP name is required")
	// ErrCommandRequired is returned by [NewClient] and [Manager.Register] when
	// ClientConfig.Command is empty.
	ErrCommandRequired = errors.New("MCP command is required")
	// ErrMCPNotRegistered is returned by [Manager.Start] and [Manager.Stop] when no
	// MCP is registered under the name.
	ErrMCPNotRegistered = errors.New("MCP not registered")
	// ErrToolNameTaken is returned by [NewClient] when
	// [ClientConfig.NoToolPrefix] is set and one of the server's tool names is
	// already registered in the ToolBox.
	ErrToolNameTaken = errors.New("tool name already taken")
	// ErrRequestTimeout is returned by [Client.CallTool] and by the tools
	// [NewClient] registers when the server sends no progress for longer than
	// [ClientConfig.ToolCallTimeout]. The error also matches context.Canceled.
	ErrRequestTimeout = errors.New("request timeout")
)
