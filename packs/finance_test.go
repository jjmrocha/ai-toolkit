package packs

import (
	"testing"

	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/stretchr/testify/assert"
)

func TestYfinanceMCPConfig(t *testing.T) {
	t.Run("starts the yfinance server with uvx", func(t *testing.T) {
		// when
		result := yfinanceMCPConfig()
		// then
		assert.Equal(t, "yfinance", result.Name)
		assert.Equal(t, "uvx", result.Command)
	})

	t.Run("shares nothing between calls", func(t *testing.T) {
		// given
		expected := yfinanceMCPConfig()
		// when
		result := yfinanceMCPConfig()
		result.Args[1] = "yfmcp==0.1.0"
		// then
		assert.NotEqual(t, result.Args, expected.Args)
	})
}

func TestFinanceInstruction(t *testing.T) {
	t.Run("returns the yfinance guidance", func(t *testing.T) {
		// when
		result := financeInstruction(false)
		// then
		expected := &mcp.Instruction{Name: "yfinance", Text: yfinanceInstruction}
		assert.Equal(t, expected, result)
	})

	t.Run("names the tool without the prefix when asked", func(t *testing.T) {
		// when
		result := financeInstruction(true)
		// then
		assert.NotContains(t, result.Text, "yfinance__")
		assert.Contains(t, result.Text, "yfinance_get_price_history")
	})
}
