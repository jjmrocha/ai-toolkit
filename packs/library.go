package packs

import (
	"context"

	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
)

const context7Version = "4.9.15"

func context7MCPConfig() mcp.ClientConfig {
	return mcp.ClientConfig{
		Name:       "context7",
		Command:    npxCommand,
		Args:       []string{"-y", "@upstash/context7-mcp@" + context7Version},
		InheritEnv: []string{"CONTEXT7_API_KEY"},
	}
}

// LibraryConfig configures [LibraryTools].
type LibraryConfig struct {
	// NoToolPrefix registers the tools under their own names, such as
	// "query-docs" instead of "context7__query-docs". See
	// [mcp.ClientConfig.NoToolPrefix].
	NoToolPrefix bool
}

// LibraryTools registers the tools of context7
// (https://github.com/upstash/context7) in m. They give the model current
// documentation and code examples for libraries and frameworks:
//
//   - "context7__resolve-library-id" finds the context7 id of a library
//   - "context7__query-docs" answers a question from the library's
//     documentation
//
// It needs the npx executable on PATH and Node.js 20.18.1 or newer. npx runs a
// fixed release of context7, not the latest. An API key is optional: set the
// CONTEXT7_API_KEY environment variable to get higher rate limits.
//
// LibraryTools returns [tools.ErrToolNameTaken] when
// [LibraryConfig.NoToolPrefix] is set and a name is already in m. On an error,
// no server is left running. If the server stops later, its tools are removed
// from m.
func LibraryTools(ctx context.Context, m *tools.ToolBox, cfg LibraryConfig) (ToolPack, error) {
	mcpConfig := context7MCPConfig()
	mcpConfig.NoToolPrefix = cfg.NoToolPrefix

	client, err := mcp.NewClient(ctx, mcpConfig, m)
	if err != nil {
		return nil, err
	}

	return &mcpPack{client: client}, nil
}
