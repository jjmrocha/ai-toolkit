package mcp

import (
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ClientConfig describes the MCP server a [Client] launches. Command and Args
// run through os/exec with no shell, so they are trusted input: take them from
// operator configuration, never from an untrusted source.
type ClientConfig struct {
	// Name namespaces this server's tools in the ToolBox as "<Name>__<tool>",
	// unless NoToolPrefix is set.
	Name string
	// NoToolPrefix registers this server's tools under the names the server
	// publishes, without the "<Name>__" prefix. The names are still sanitized and
	// shortened to fit [tools.MaxToolNameLength]. A name already in the ToolBox
	// makes [NewClient] fail with [tools.ErrToolNameTaken], so the server never
	// replaces another tool. When the server changes its tool list later, a tool
	// whose name is taken is left out and the rest are registered. Do not replace
	// one of the server's tools with [tools.ToolBox.Add]: the next change of the
	// server's tool list, or [Client.Close], removes the replacement.
	NoToolPrefix bool
	// Command is the server executable to launch. [Client.Close] signals only this
	// process, so a wrapper, such as a shell script, must pass SIGTERM on to the
	// server or replace itself with it, as the shell's exec does.
	Command string
	// Args are the arguments passed to Command.
	Args []string
	// ExcludedTools names server tools to leave unregistered, by the name the
	// server publishes, not the namespaced one. The filter applies every time the
	// tool list is read, so an excluded tool stays out when the server changes its
	// list. Names the server never publishes are ignored.
	ExcludedTools []string
	// IncludedTools, when not empty, names the only server tools to register, by
	// the name the server publishes, not the namespaced one. Empty registers every
	// tool. A tool named here and in ExcludedTools stays out. Like ExcludedTools,
	// the filter applies every time the tool list is read, so a tool the server
	// adds later stays out unless it is named here.
	IncludedTools []string
	// InheritEnv names environment variables to copy from the calling process to
	// the server. Every server already gets HOME, LOGNAME, PATH, SHELL, TERM, USER,
	// TMPDIR, LANG, TZ, SSL_CERT_DIR, SSL_CERT_FILE, the proxy variables in either
	// case, and every LC_ variable. Nothing else is passed, so the server does not
	// see credentials in the caller's environment unless they are named here. A
	// name the caller does not set is skipped, not passed empty.
	InheritEnv []string
	// ToolCallTimeout limits one call to one of the server's tools. It is an idle
	// timeout: each progress notification from the server restarts it, so a tool
	// that keeps reporting progress keeps running, and one that goes quiet fails
	// that call. It runs inside the caller's context and leaves the caller's
	// deadline alone. A call that times out fails with an error matching
	// [ErrRequestTimeout]. Zero or less means sixty seconds.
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
