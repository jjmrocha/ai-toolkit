package packs

import (
	"sync"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
)

const (
	npxCommand = "npx"
	uvxCommand = "uvx"
)

// ToolPack is a set of registered tools, with the server behind them, if any.
type ToolPack interface {
	// Close removes the tools of the pack and stops its server, if any. Without
	// Close, the server runs until the program exits. Close removes tools by
	// name, so it also removes a tool that replaced one of them. It is safe to
	// call more than once.
	Close() error
	// Instructions returns guidance for the model on how to use the tools, or
	// nil when the pack has none. Add it to the system prompt yourself.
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
		if err := m.AddNew(reg.tool, reg.handler); err != nil {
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
