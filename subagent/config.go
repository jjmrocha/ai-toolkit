package subagent

import (
	"github.com/jjmrocha/ai-toolkit/agent"
	"github.com/jjmrocha/ai-toolkit/skills"
	"github.com/jjmrocha/ai-toolkit/tools"
)

// Config describes one sub-agent: its name, what it is for, how its
// conversations begin, and the agent that runs them. Pass it to
// [Manager.Register].
type Config struct {
	// Name identifies the sub-agent in [Manager.Run]. Required.
	Name string
	// Description tells the model choosing a sub-agent what this one is for. See
	// [Manager.Agents].
	Description string
	// Prompt becomes the sub-agent's system message.
	Prompt string
	// Agent runs the tasks: every [Manager.Run] starts a new session on it and
	// closes it afterwards. It brings its own model and iteration cap.
	// [Manager.Run] replaces its [agent.Feedback] with one that reports to the
	// manager's [Feedback]. It must not be the agent that asks for the sub-agent,
	// whose conversation the run would replace. Required.
	Agent *agent.Agent
	// ToolBox holds the tools the sub-agent may call. Nil means no tools, except
	// those that load the skills in Skills. Its [tools.Interceptor], if any, is the
	// only one consulted for the sub-agent's calls.
	ToolBox *tools.ToolBox
	// Skills are the skills the sub-agent may load, registered in ToolBox for the
	// length of a run. Nil or empty means no skills.
	Skills *skills.Collection
}

// Info is what [Manager.Agents] reports about a registered sub-agent.
type Info struct {
	// Name is the sub-agent's Config.Name.
	Name string
	// Description is the sub-agent's Config.Description.
	Description string
}
