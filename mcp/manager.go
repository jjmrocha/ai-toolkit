package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/jjmrocha/ai-toolkit/tools"
)

// Manager starts and stops MCP servers by name and keeps their tools in one
// [tools.ToolBox]. Add a server with [Manager.Register], then start it with
// [Manager.Start]. It is safe for concurrent use.
type Manager struct {
	toolBox *tools.ToolBox
	configs map[string]ClientConfig
	clients map[string]*Client
	mu      sync.Mutex
}

// NewManager returns a [Manager] with no servers. It registers the tools of
// each server it starts in tb.
func NewManager(tb *tools.ToolBox) *Manager {
	return &Manager{
		toolBox: tb,
		configs: make(map[string]ClientConfig),
		clients: make(map[string]*Client),
	}
}

// Close stops every running server and removes its tools from the
// [tools.ToolBox]. The configurations are kept, so [Manager.Start] can start a
// server again.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for name, client := range m.clients {
		delete(m.clients, name)
		client.Close()
	}
}

// Register stores cfg under cfg.Name and replaces any configuration with that
// name. It does not start the server, and a server that is already running
// keeps its old configuration. It returns [ErrNameRequired] or
// [ErrCommandRequired], and stores nothing, when cfg is incomplete.
func (m *Manager) Register(cfg ClientConfig) error {
	if err := cfg.validate(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.configs[cfg.Name] = cfg

	return nil
}

// Status returns the name of each registered server, sorted, and whether it is
// running.
func (m *Manager) Status() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()

	statuses := make([]Status, 0, len(m.configs))
	for name := range m.configs {
		client, ok := m.clients[name]
		status := Status{Name: name, Active: ok && client.Connected()}
		statuses = append(statuses, status)
	}

	slices.SortFunc(statuses, func(a, b Status) int {
		return strings.Compare(a.Name, b.Name)
	})

	return statuses
}

// Instructions returns the instructions that the running servers sent for the
// model, sorted by server name. It leaves out servers that sent none, and
// returns nil when there are no instructions.
func (m *Manager) Instructions() []Instruction {
	m.mu.Lock()
	defer m.mu.Unlock()

	instructions := make([]Instruction, 0, len(m.clients))

	for _, client := range m.clients {
		if !client.Connected() {
			continue
		}

		if instruction := client.Instructions(); instruction != nil {
			instructions = append(instructions, *instruction)
		}
	}

	if len(instructions) == 0 {
		return nil
	}

	slices.SortFunc(instructions, func(a, b Instruction) int {
		return strings.Compare(a.Name, b.Name)
	})

	return instructions
}

// Start starts the server registered under name and adds its tools to the
// [tools.ToolBox]. It does nothing when the server is already running. ctx
// limits the startup, not the life of the server. Other Manager calls wait
// until Start returns. It returns [ErrMCPNotRegistered] when no server is
// registered under name, or the error from [NewClient].
func (m *Manager) Start(ctx context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg, ok := m.configs[name]
	if !ok {
		return fmt.Errorf("%w: %q", ErrMCPNotRegistered, name)
	}

	if client, ok := m.clients[name]; ok {
		if client.Connected() {
			return nil
		}

		client.Close()
		delete(m.clients, name)
	}

	client, err := NewClient(ctx, cfg, m.toolBox)
	if err != nil {
		return err
	}

	m.clients[name] = client

	return nil
}

// Stop stops the server registered under name and removes its tools from the
// [tools.ToolBox]. It does nothing when the server is not running. The
// configuration is kept, so [Manager.Start] can start the server again. It
// returns [ErrMCPNotRegistered] when no server is registered under name.
func (m *Manager) Stop(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.configs[name]; !ok {
		return fmt.Errorf("%w: %q", ErrMCPNotRegistered, name)
	}

	client, ok := m.clients[name]
	if !ok {
		return nil
	}

	client.Close()
	delete(m.clients, name)

	return nil
}
