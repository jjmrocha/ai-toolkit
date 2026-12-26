package subagent

import (
	"github.com/jjmrocha/ai-toolkit/agent"
	"github.com/jjmrocha/ai-toolkit/skills"
	"github.com/jjmrocha/ai-toolkit/tools"
)

// Config describes one sub-agent. Pass it to [Manager.Register].
type Config struct {
	// Name identifies the sub-agent in [Manager.Run]. Required.
	Name string
	// Description tells a model what the sub-agent is for, so it can choose
	// one.
	Description string
	// Prompt becomes the sub-agent's system message.
	Prompt string
	// LLM is the chat client of every run, usually an [llm.LLM]. It must be
	// safe for concurrent use. Required.
	LLM agent.LLM
	// Agent configures the [agent.Agent] of each run. Agent.Model is required.
	// Agent.Interceptor, if set, must be safe for concurrent use.
	Agent agent.Config
	// ToolBox holds the tools the sub-agent may call. Each run uses a copy of
	// it, made when the run starts, with the same [tools.Interceptor]. Nil
	// means no tools, except those that load the skills in Skills.
	ToolBox *tools.ToolBox
	// Skills are the skills the sub-agent may load. Nil or empty means no
	// skills.
	Skills *skills.Collection
}

// Info is the name and description of a registered sub-agent. [Manager.Agents]
// returns it.
type Info struct {
	// Name is the sub-agent's Config.Name.
	Name string
	// Description is the sub-agent's Config.Description.
	Description string
}
