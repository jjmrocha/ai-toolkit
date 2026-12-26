package mcp

import (
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ClientConfig describes the MCP server a [Client] launches. Command and Args
// run a program directly, with no shell. Take them only from trusted
// configuration.
type ClientConfig struct {
	// Name identifies the server. Its tools are registered as "<Name>__<tool>",
	// unless NoToolPrefix is set. Required.
	Name string
	// NoToolPrefix registers the tools under the server's own names, without
	// the "<Name>__" prefix. Names are still changed when the providers would
	// reject them.
	//
	// [NewClient] fails with [tools.ErrToolNameTaken] when a name is already in
	// the ToolBox. When the server changes its tool list later, a tool whose
	// name is taken is left out.
	//
	// Do not use [tools.ToolBox.Add] to replace one of the server's tools. The
	// replacement is removed when the server changes its tool list, or on
	// [Client.Close].
	NoToolPrefix bool
	// Command is the program that runs the server. Required. [Client.Close]
	// signals only this process. A wrapper, such as a shell script, must pass
	// SIGTERM on to the server, or start the server with exec.
	Command string
	// Args are the arguments passed to Command.
	Args []string
	// ExcludedTools names the tools not to register. Use the server's own
	// names, without the prefix. The filter also applies when the server
	// changes its tool list. Unknown names are ignored.
	ExcludedTools []string
	// IncludedTools names the only tools to register. Empty registers every
	// tool. Use the server's own names, without the prefix. The filter also
	// applies when the server changes its tool list. A tool that is also in
	// ExcludedTools is not registered.
	IncludedTools []string
	// InheritEnv names environment variables to pass to the server, in addition
	// to the basic ones: HOME, LOGNAME, PATH, SHELL, TERM, USER, TMPDIR, LANG,
	// TZ, SSL_CERT_DIR, SSL_CERT_FILE, the proxy variables in upper and lower
	// case, and every LC_ variable. The server gets no other variable, so it
	// does not see your credentials unless you name them here. A variable that
	// is not set is skipped.
	InheritEnv []string
	// ToolCallTimeout is how long a tool call may run without a progress
	// notification from the server. Each notification restarts the timer. The
	// deadline of the caller's context still applies. A call that times out
	// fails with [ErrRequestTimeout]. Zero or less means sixty seconds.
	ToolCallTimeout time.Duration

	transport func() sdk.Transport
}

func (cfg ClientConfig) validate() error {
	if cfg.Name == "" {
		return ErrNameRequired
	}

	if cfg.Command == "" {
		return ErrCommandRequired
	}

	return nil
}

func (cfg ClientConfig) toolCallTimeout() time.Duration {
	if cfg.ToolCallTimeout > 0 {
		return cfg.ToolCallTimeout
	}

	return defaultToolCallTimeout
}
