package packs

import (
	"context"
	"time"

	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
)

const donsetchVersion = "4.10.5"

func donsetchMCPConfig() mcp.ClientConfig {
	return mcp.ClientConfig{
		Name:            "donsetch",
		Command:         npxCommand,
		Args:            []string{"-y", "donsetch@" + donsetchVersion, "mcp", "--supervised"},
		ExcludedTools:   []string{"web_screenshot"},
		ToolCallTimeout: 15 * time.Minute,
	}
}

// WebConfig configures [WebTools].
type WebConfig struct {
	// NoToolPrefix registers the tools under their own names, such as
	// "web_search" instead of "donsetch__web_search". See
	// [mcp.ClientConfig.NoToolPrefix].
	NoToolPrefix bool
}

// WebTools registers three tools of DonSeTch
// (https://github.com/dondai44423/donsetch) in m: "donsetch__web_search",
// "donsetch__web_fetch" and "donsetch__web_crawl". DonSeTch's screenshot tool
// is left out, because the model cannot see images from tools.
//
// It needs the npx executable on PATH and no API key. npx runs a fixed release
// of DonSeTch, not the latest. The first run also downloads a prebuilt binary
// from GitHub.
//
// WebTools returns [tools.ErrToolNameTaken] when [WebConfig.NoToolPrefix] is
// set and a name is already in m. On an error, no server is left running. If
// the server stops later, its tools are removed from m.
func WebTools(ctx context.Context, m *tools.ToolBox, cfg WebConfig) (ToolPack, error) {
	mcpConfig := donsetchMCPConfig()
	mcpConfig.NoToolPrefix = cfg.NoToolPrefix

	client, err := mcp.NewClient(ctx, mcpConfig, m)
	if err != nil {
		return nil, err
	}

	return &mcpPack{client: client}, nil
}
