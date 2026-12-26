package packs

import (
	"context"
	"strings"

	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
)

const (
	yfmcpVersion = "0.14.1"
	yfinanceName = "yfinance"
)

const yfinanceInstruction = `The yfinance tools read market data from Yahoo
Finance. Quotes may be delayed, so give the time of a price when it matters.
Leave chart_type unset when you call yfinance__yfinance_get_price_history. A
chart reaches you only as a placeholder, not as an image you can read, so ask
for the price table and read the numbers instead. When a tool reports a rate
limit, wait before calling it again.`

func yfinanceMCPConfig() mcp.ClientConfig {
	return mcp.ClientConfig{
		Name:    yfinanceName,
		Command: uvxCommand,
		Args:    []string{"--from", "yfmcp==" + yfmcpVersion, "yfmcp"},
	}
}

// FinanceConfig configures [FinanceTools].
type FinanceConfig struct {
	// NoToolPrefix registers the tools under their own names, such as
	// "yfinance_get_price_history" instead of
	// "yfinance__yfinance_get_price_history". See
	// [mcp.ClientConfig.NoToolPrefix].
	NoToolPrefix bool
}

// FinanceTools registers the tools of yfmcp
// (https://github.com/narumiruna/yfinance-mcp) in m. They read market data from
// Yahoo Finance: quotes, price history, financial statements, analyst
// estimates, news, holders, funds, options and screeners. Every symbol and
// search from the model is sent to Yahoo.
//
// It needs the uvx executable on PATH and no API key. uvx runs a fixed release
// of yfmcp, not the latest. The first run downloads the package, its
// dependencies and, if needed, Python 3.12 or newer.
//
// The tools are named "yfinance__yfinance_<name>", or "yfinance_<name>" when
// [FinanceConfig.NoToolPrefix] is set.
//
// FinanceTools returns [tools.ErrToolNameTaken] when
// [FinanceConfig.NoToolPrefix] is set and a name is already in m. On an error,
// no server is left running. If the server stops later, its tools are removed
// from m.
func FinanceTools(ctx context.Context, m *tools.ToolBox, cfg FinanceConfig) (ToolPack, error) {
	mcpConfig := yfinanceMCPConfig()
	mcpConfig.NoToolPrefix = cfg.NoToolPrefix

	client, err := mcp.NewClient(ctx, mcpConfig, m)
	if err != nil {
		return nil, err
	}

	return &mcpPack{client: client, instruction: financeInstruction(cfg.NoToolPrefix)}, nil
}

func financeInstruction(noToolPrefix bool) *mcp.Instruction {
	text := yfinanceInstruction
	if noToolPrefix {
		text = strings.ReplaceAll(text, yfinanceName+"__", "")
	}

	return &mcp.Instruction{
		Name: yfinanceName,
		Text: text,
	}
}
