package packs

import (
	"fmt"
	"sync"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
)

const (
	npxCommand = "npx"
	uvxCommand = "uvx"
)

// ToolPack owns the tools one constructor registered, and whatever serves them.
type ToolPack interface {
	// Close removes the pack's tools and stops the server behind them, if any.
	// It is safe to call more than once. A pack backed by its own process that is
	// dropped without Close leaves that process running until the program exits.
	Close() error
	// Instructions returns usage guidance for the model, labeled by
	// [mcp.Instruction.Name], or nil if the pack has none. It complements the tool
	// descriptions. A pack served by an MCP server returns the server's handshake
	// instructions or its own fixed text; the other packs return fixed text.
	Instructions() *mcp.Instruction
}

type registration struct {
	tool    llm.Tool
	handler tools.Handler
}

type registeredTools struct {
	toolBox *tools.ToolBox
	names   []string
	once    sync.Once
}

func (r *registeredTools) register(m *tools.ToolBox, registrations []registration) error {
	r.toolBox = m

	for _, reg := range registrations {
		if _, taken := m.Tool(reg.tool.Name); taken {
			_ = r.Close()
			return fmt.Errorf("%w: %q", mcp.ErrToolNameTaken, reg.tool.Name)
		}

		if err := m.Add(reg.tool, reg.handler); err != nil {
			_ = r.Close()
			return err
		}

		r.names = append(r.names, reg.tool.Name)
	}

	return nil
}

func (r *registeredTools) Close() error {
	r.once.Do(func() {
		for _, name := range r.names {
			r.toolBox.Remove(name)
		}
	})

	return nil
}

type mcpPack struct {
	client      *mcp.Client
	instruction *mcp.Instruction
}

func (p *mcpPack) Instructions() *mcp.Instruction {
	if p.instruction != nil {
		return p.instruction
	}

	return p.client.Instructions()
}

func (p *mcpPack) Close() error {
	p.client.Close()

	return nil
}
