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

// Manager holds the sub-agents a program offers, by name. Add one with
// [Manager.Register], list them with [Manager.Agents] and give one a task with
// [Manager.Run]. [Manager.RunningCount] tells how many runs are in progress. It is
// safe for concurrent use.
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
	if d == nil {
		d = nopDebugger
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.debugger = d
}

// Register stores cfg under cfg.Name, replacing any sub-agent with that name.
// See [Config] for what each field means. A run in progress keeps the Config it
// started with.
//
// Register returns [ErrNoName], registering nothing, when cfg.Name is empty. It
// does not check cfg.LLM and cfg.Agent: [Manager.Run] returns the error when they
// are not valid.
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
// by name. It is empty when there are none.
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

// RunningCount returns how many runs are in progress, of all sub-agents together.
// Two runs of the same sub-agent count as two. A run is counted from just before
// its [Feedback.SubagentStarted] until just before its
// [Feedback.SubagentFinished], so a [Feedback] that calls RunningCount in either
// method gets the new number. It is 0 when nothing runs.
func (m *Manager) RunningCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.running
}

// Run gives prompt to the sub-agent registered under name and returns its final
// answer, which may be empty. It creates a new [agent.Agent] from the sub-agent's
// [Config], starts a session with its prompt, tools and skills, sends prompt as
// the first user message under ctx, and closes the session before it returns. So
// the sub-agent sees nothing but prompt, and no conversation outlives the call.
//
// Runs can happen at the same time, also of the same sub-agent. Each run has its
// own agent and its own copy of Config.ToolBox. The tool handlers are shared, so
// they must be safe for concurrent use.
//
// Run reports the run's events to the manager's [Feedback]; see
// [Manager.SetFeedback]. When a [Debugger] is set, Run also gives it the
// conversation and the error, on success or failure; see [Manager.SetDebugger].
//
// Run returns [ErrNoPrompt] when prompt is empty, [ErrAgentNotFound] when no
// sub-agent is registered under name, and the error from [agent.New] when it
// cannot create the agent, such as [agent.ErrNoLLM]. In each case it does not
// start the sub-agent. An error from [agent.Agent.Process], such as
// [agent.ErrMaxIterations], is returned unchanged.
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
