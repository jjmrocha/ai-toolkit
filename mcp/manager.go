package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/jjmrocha/ai-toolkit/tools"
)

// Manager runs MCP servers by name against one [tools.ToolBox]. Add a server
// with [Manager.Register], start and stop it with [Manager.Start] and
// [Manager.Stop], and see which are running with [Manager.Status]. It is safe
// for concurrent use.
type Manager struct {
	toolBox *tools.ToolBox
	configs map[string]ClientConfig
	clients map[string]*Client
	mu      sync.Mutex
}

// NewManager returns an empty [Manager] that registers each MCP's tools in tb.
func NewManager(tb *tools.ToolBox) *Manager {
	return &Manager{
		toolBox: tb,
		configs: make(map[string]ClientConfig),
		clients: make(map[string]*Client),
	}
}

// Close stops every running MCP and removes its tools from the
// [tools.ToolBox]. Registrations are kept, so [Manager.Start] can start a
// server again.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for name, client := range m.clients {
		delete(m.clients, name)
		client.Close()
	}
}

// Register stores cfg under cfg.Name, replacing any config with that name. It
// does not start the server. It returns [ErrNameRequired] or
// [ErrCommandRequired] if cfg is incomplete, and then stores nothing.
func (m *Manager) Register(cfg ClientConfig) error {
	if err := cfg.validate(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.configs[cfg.Name] = cfg

	return nil
}

// Status returns each registered MCP, sorted by name, and whether it is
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

// Instructions returns the handshake instructions of the running MCPs, sorted
// by name. MCPs that sent none, or are not running, are left out. It returns
// nil when there are none.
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

// Start launches the MCP registered under name and registers its tools in the
// [tools.ToolBox]. A running client is reused; a dead one is replaced. ctx
// bounds the handshake and the tools/list request. Other calls on the Manager
// wait until the server has started. It returns [ErrMCPNotRegistered] when
// nothing is registered under name, or the launch or registration error.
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

// Stop shuts down the MCP named name and removes its tools from the
// [tools.ToolBox]. Its config is kept, so it can be started again. It returns
// [ErrMCPNotRegistered] when nothing is registered under name.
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
