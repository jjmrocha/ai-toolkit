package subagent

import (
	"github.com/jjmrocha/ai-toolkit/agent"
	"github.com/jjmrocha/ai-toolkit/skills"
	"github.com/jjmrocha/ai-toolkit/tools"
)

// Config describes one sub-agent: its name, what it is for, how its
// conversations begin, and the model, tools and skills they use. Pass it to
// [Manager.Register].
type Config struct {
	// Name identifies the sub-agent in [Manager.Run]. Required.
	Name string
	// Description tells the model choosing a sub-agent what this one is for. See
	// [Manager.Agents].
	Description string
	// Prompt becomes the sub-agent's system message.
	Prompt string
	// LLM is the chat client every run uses, usually an [llm.LLM]. Runs can happen
	// at the same time, so it must be safe for concurrent use. Required.
	LLM agent.LLM
	// Agent configures the new [agent.Agent] that [Manager.Run] creates for each
	// run: its model, effort and iteration cap, for example. Its Interceptor, if
	// any, must be safe for concurrent use. Agent.Model is required.
	Agent agent.Config
	// ToolBox holds the tools the sub-agent may call. Each run works on its own
	// copy, taken when the run starts; see [tools.ToolBox.Clone]. Nil means no
	// tools, except those that load the skills in Skills. Its [tools.Interceptor],
	// if any, is the only one consulted for the sub-agent's calls.
	ToolBox *tools.ToolBox
	// Skills are the skills the sub-agent may load. Their tools are added to the
	// run's copy of ToolBox. Nil or empty means no skills.
	Skills *skills.Collection
}

// Info is what [Manager.Agents] reports about a registered sub-agent.
type Info struct {
	// Name is the sub-agent's Config.Name.
	Name string
	// Description is the sub-agent's Config.Description.
	Description string
}
