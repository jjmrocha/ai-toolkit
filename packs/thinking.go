package packs

import (
	"context"

	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
)

const sequentialThinkingVersion = "2.2.2"

func sequentialThinkingMCPConfig() mcp.ClientConfig {
	return mcp.ClientConfig{
		Name:    "thinking",
		Command: npxCommand,
		Args:    []string{"-y", "@modelcontextprotocol/server-sequential-thinking@" + sequentialThinkingVersion},
	}
}

// ThinkingConfig configures [ThinkingTools].
type ThinkingConfig struct {
	// NoToolPrefix registers the tool as "sequentialthinking" instead of
	// "thinking__sequentialthinking". See [mcp.ClientConfig.NoToolPrefix].
	NoToolPrefix bool
}

// ThinkingTools registers "thinking__sequentialthinking" in m, the tool of the
// sequential-thinking MCP server
// (https://github.com/modelcontextprotocol/servers/tree/main/src/sequentialthinking).
// With it, the model works on a problem as numbered thoughts that it can revise
// or branch from. The server keeps the thoughts in memory until the pack is
// closed.
//
// It needs the npx executable on PATH, Node.js 24 or newer and no API key. npx
// runs a fixed release of the server, not the latest.
//
// ThinkingTools returns [tools.ErrToolNameTaken] when
// [ThinkingConfig.NoToolPrefix] is set and the name is already in m. On an
// error, no server is left running. If the server stops later, its tool is
// removed from m.
func ThinkingTools(ctx context.Context, m *tools.ToolBox, cfg ThinkingConfig) (ToolPack, error) {
	mcpConfig := sequentialThinkingMCPConfig()
	mcpConfig.NoToolPrefix = cfg.NoToolPrefix

	client, err := mcp.NewClient(ctx, mcpConfig, m)
	if err != nil {
		return nil, err
	}

	return &mcpPack{client: client}, nil
}
