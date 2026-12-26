package packs

import (
	"context"
	"strings"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/subagent"
	"github.com/jjmrocha/ai-toolkit/tools"
	"github.com/jjmrocha/go-algo/fn"
)

const (
	subagentToolName = "subagent"
	agentArg         = "agent"
	promptArg        = "prompt"
	subagentNoText   = "Subagent completed without a text response."
)

const subagentDescription = "Hand a self-contained task to a subagent and get back its final answer. " +
	"The subagent starts with an empty conversation and sees nothing of this one, so the prompt must " +
	"carry everything it needs: the goal, the facts and paths that matter, and what to report back. " +
	"The call blocks until the subagent finishes, and returns only its final answer, not the steps it " +
	"took. Pick the subagent whose description fits the task."

type subagentPack struct {
	registeredTools
	manager *subagent.Manager
}

func (p *subagentPack) Instructions() *mcp.Instruction {
	return nil
}

// SubAgentTools registers one tool in m, "subagent", which gives a task to a
// sub-agent of manager and returns its final answer. The call blocks until the
// sub-agent answers; see [subagent.Manager.Run].
//
// The tool's description lists the sub-agents in manager and is not updated
// later, so register every sub-agent first. To change the list, close the pack
// and call SubAgentTools again.
//
// Do not use m as the ToolBox of a sub-agent. The sub-agent could then start
// more sub-agents with no limit.
//
// SubAgentTools returns [ErrNoAgents] when manager has no sub-agents, and
// [tools.ErrToolNameTaken] when "subagent" is already in m.
func SubAgentTools(m *tools.ToolBox, manager *subagent.Manager) (ToolPack, error) {
	agents := manager.Agents()
	if len(agents) == 0 {
		return nil, ErrNoAgents
	}

	subagentTool := llm.Tool{
		Name:        subagentToolName,
		Description: subagentDescription + "\n\nAvailable subagents:\n" + renderAgents(agents),
		Schema: tools.NewObjectBuilder().
			String(agentArg, "the name of the subagent to run, from the available subagents", true).
			String(promptArg, "the task for the subagent, with all the context it needs", true).
			Build(),
	}

	pack := &subagentPack{manager: manager}
	subagentRegistration := registration{tool: subagentTool, handler: pack.runSubAgent}

	err := pack.register(m, []registration{subagentRegistration})
	if err != nil {
		return nil, err
	}

	return pack, nil
}

func renderAgents(agents []subagent.Info) string {
	lines := fn.Map(agents, func(agent subagent.Info) string {
		if agent.Description == "" {
			return "- " + agent.Name
		}

		return "- " + agent.Name + ": " + agent.Description
	})

	return strings.Join(lines, "\n")
}

func (p *subagentPack) runSubAgent(ctx context.Context, args map[string]any) (string, error) {
	arguments := tools.NewArguments(args)

	name, err := arguments.GetString(agentArg)
	if err != nil {
		return "", err
	}

	prompt, err := arguments.GetString(promptArg)
	if err != nil {
		return "", err
	}

	answer, err := p.manager.Run(ctx, name, prompt)
	if err != nil {
		return "", err
	}

	if answer == "" {
		return subagentNoText, nil
	}

	return answer, nil
}
