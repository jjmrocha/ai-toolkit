package subagent

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/jjmrocha/ai-toolkit/agent"
	"github.com/jjmrocha/go-algo/fn"
)

type childFeedback struct {
	agent.NopFeedback
	name string
	fb   Feedback
}

func (c *childFeedback) ToolCalled(_, toolName string, _ map[string]any) {
	c.fb.ToolCalled(c.name, toolName)
}

func (c *childFeedback) TokensUsed(totalTokens, cacheReadTokens int) {
	c.fb.TokensUsed(c.name, totalTokens, cacheReadTokens)
}

// Manager holds the sub-agents a program offers, by name. Add one with
// [Manager.Register], list them with [Manager.Agents] and give one a task with
// [Manager.Run]. It is safe for concurrent use.
type Manager struct {
	mu       sync.RWMutex
	agents   map[string]Config
	running  map[*agent.Agent]bool
	fb       Feedback
	debugger Debugger
}

// NewManager returns an empty [Manager].
func NewManager() *Manager {
	return &Manager{
		agents:  make(map[string]Config),
		running: make(map[*agent.Agent]bool),
		fb:      NopFeedback{},
	}
}

// SetFeedback replaces the [Feedback] that receives the events of every run,
// for example with a chat UI's own. A nil fb installs [NopFeedback], which is
// the default. A run in progress keeps the Feedback it started with.
func (m *Manager) SetFeedback(fb Feedback) {
	if fb == nil {
		fb = NopFeedback{}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.fb = fb
}

// SetDebugger sets d as the [Debugger] that receives the conversation and error
// of every run, replacing the previous one. A nil d removes it, which is the
// default. A run in progress keeps the Debugger it started with.
func (m *Manager) SetDebugger(d Debugger) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.debugger = d
}

// Register stores cfg under cfg.Name, replacing any sub-agent with that name.
// See [Config] for what each field means.
//
// Register returns [ErrNoName] when cfg.Name is empty and [ErrNoAgent] when
// cfg.Agent is nil, registering nothing.
func (m *Manager) Register(cfg Config) error {
	if cfg.Name == "" {
		return ErrNoName
	}

	if cfg.Agent == nil {
		return ErrNoAgent
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.agents[cfg.Name] = cfg

	return nil
}

// Agents returns the name and description of every registered sub-agent, sorted
// by name. It is empty when there are none.
func (m *Manager) Agents() []Info {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return fn.Map(slices.Sorted(maps.Keys(m.agents)), func(name string) Info {
		return Info{Name: name, Description: m.agents[name].Description}
	})
}

// Run gives prompt to the sub-agent registered under name and returns its final
// answer, which may be empty. It starts a new session on Config.Agent with the
// sub-agent's prompt, tools and skills, sends prompt as the first user message
// under ctx, and closes the session before it returns. So the sub-agent sees
// nothing but prompt, and no conversation outlives the call.
//
// Run reports the run's events to the manager's [Feedback]; see
// [Manager.SetFeedback]. When a [Debugger] is set, Run also gives it the
// conversation and the error, on success or failure; see [Manager.SetDebugger].
//
// Run returns [ErrNoPrompt] when prompt is empty, [ErrAgentNotFound] when no
// sub-agent is registered under name, and [ErrAgentBusy] when another run on the
// same [agent.Agent] is still in progress, even one started under a different
// name. In each case it does not call the model. An error from
// [agent.Agent.Process], such as [agent.ErrMaxIterations], is returned
// unchanged.
func (m *Manager) Run(ctx context.Context, name string, prompt string) (string, error) {
	if prompt == "" {
		return "", ErrNoPrompt
	}

	run, err := m.startRun(name)
	if err != nil {
		return "", err
	}
	defer m.endRun(run)

	return run.process(ctx, prompt)
}

type childRun struct {
	cfg      Config
	fb       Feedback
	debugger Debugger
}

func (m *Manager) startRun(name string) (*childRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg, ok := m.agents[name]
	if !ok {
		return nil, fmt.Errorf("subagent: %w: %s", ErrAgentNotFound, name)
	}

	if m.running[cfg.Agent] {
		return nil, fmt.Errorf("subagent: %w: %s", ErrAgentBusy, name)
	}

	m.running[cfg.Agent] = true

	return &childRun{cfg: cfg, fb: m.fb, debugger: m.debugger}, nil
}

func (m *Manager) endRun(run *childRun) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.running, run.cfg.Agent)
}

func (r *childRun) process(ctx context.Context, prompt string) (string, error) {
	child := r.cfg.Agent
	defer child.Close()

	child.SetFeedback(&childFeedback{name: r.cfg.Name, fb: r.fb})
	r.fb.SubagentStarted(r.cfg.Name)

	session := agent.SessionConfig{
		Prompt:  r.cfg.Prompt,
		ToolBox: r.cfg.ToolBox,
		Skills:  r.cfg.Skills,
	}
	child.StartSession(session)

	response, err := child.Process(ctx, prompt)

	if r.debugger != nil {
		r.debugger(r.cfg.Name, child.Messages(), err)
	}

	r.fb.SubagentFinished(r.cfg.Name, err)

	if err != nil {
		return "", err
	}

	return response.Content, nil
}
