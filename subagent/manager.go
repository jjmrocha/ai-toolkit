package subagent

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/jjmrocha/ai-toolkit/agent"
	"github.com/jjmrocha/go-algo/fn"
	"github.com/jjmrocha/go-algo/token"
)

// Manager holds sub-agents by name and runs them. Add one with
// [Manager.Register] and give it a task with [Manager.Run]. It is safe for
// concurrent use.
type Manager struct {
	mu       sync.RWMutex
	agents   map[string]Config
	fb       Feedback
	debugger Debugger
	running  int
}

// NewManager returns an empty [Manager].
func NewManager() *Manager {
	return &Manager{
		agents:   make(map[string]Config),
		fb:       NopFeedback{},
		debugger: nopDebugger,
	}
}

// SetFeedback replaces the [Feedback] that receives the events of every run. A
// nil fb installs [NopFeedback], the default. A run in progress keeps the
// Feedback it started with.
func (m *Manager) SetFeedback(fb Feedback) {
	if fb == nil {
		fb = NopFeedback{}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.fb = fb
}

// SetDebugger replaces the [Debugger] that receives the conversation of every
// run. A nil d removes it. There is none by default. A run in progress keeps
// the Debugger it started with.
func (m *Manager) SetDebugger(d Debugger) {
	if d == nil {
		d = nopDebugger
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.debugger = d
}

// Register stores cfg under cfg.Name and replaces any sub-agent with that name.
// A run in progress keeps the Config it started with. It returns [ErrNoName]
// when cfg.Name is empty. It does not check the other fields: [Manager.Run]
// returns an error when cfg.LLM or cfg.Agent is not valid.
func (m *Manager) Register(cfg Config) error {
	if cfg.Name == "" {
		return ErrNoName
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.agents[cfg.Name] = cfg

	return nil
}

// Agents returns the name and description of every registered sub-agent, sorted
// by name.
func (m *Manager) Agents() []Info {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return fn.Map(slices.Sorted(maps.Keys(m.agents)), func(name string) Info {
		return Info{
			Name:        name,
			Description: m.agents[name].Description,
		}
	})
}

// RunningCount returns how many runs are in progress, for all sub-agents
// together. During [Feedback.SubagentStarted] the count includes the new run,
// and during [Feedback.SubagentFinished] it no longer includes the ended one.
func (m *Manager) RunningCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.running
}

// Run gives prompt to the sub-agent registered under name, waits for its final
// answer and returns it. The answer may be empty. Each run starts a new
// conversation, so the sub-agent sees only its own prompt and this one.
//
// Runs can happen at the same time, also of the same sub-agent. They share the
// tool handlers, which must be safe for concurrent use.
//
// Run returns [ErrNoPrompt] when prompt is empty, [ErrAgentNotFound] when no
// sub-agent is registered under name, or the error of [agent.New] or
// [agent.Agent.Process], such as [agent.ErrMaxIterations].
func (m *Manager) Run(ctx context.Context, name string, prompt string) (string, error) {
	if prompt == "" {
		return "", ErrNoPrompt
	}

	cfg, fb, debugger, err := m.lookup(name)
	if err != nil {
		return "", err
	}

	subagent, err := agent.New(ctx, cfg.Agent, cfg.LLM)
	if err != nil {
		return "", err
	}
	defer subagent.Close()

	sessionID := token.New()
	m.changeRunningCount(1)

	feedbackWrapper := newFeedbackWrapper(sessionID, name, fb)
	subagent.SetFeedback(feedbackWrapper)

	subagent.StartSession(newSession(sessionID, cfg))

	fb.SubagentStarted(sessionID, name)

	response, err := subagent.Process(ctx, prompt)

	debugger(name, subagent.Messages(), err)

	m.changeRunningCount(-1)
	fb.SubagentFinished(sessionID, name, err)

	if err != nil {
		return "", err
	}

	return response.Content, nil
}

func (m *Manager) changeRunningCount(change int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.running += change
}

func (m *Manager) lookup(name string) (Config, Feedback, Debugger, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	cfg, ok := m.agents[name]
	if !ok {
		return Config{}, nil, nil, fmt.Errorf("subagent: %w: %s", ErrAgentNotFound, name)
	}

	return cfg, m.fb, m.debugger, nil
}

func newSession(sessionID string, cfg Config) agent.SessionConfig {
	session := agent.SessionConfig{
		ID:     sessionID,
		Prompt: cfg.Prompt,
		Skills: cfg.Skills,
	}

	if cfg.ToolBox != nil {
		session.ToolBox = cfg.ToolBox.Clone()
	}

	return session
}
