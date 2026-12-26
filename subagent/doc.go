// Package subagent gives a task to a second agent, the sub-agent, and returns
// only its final answer.
//
// Describe each sub-agent with a [Config], add it to a [Manager] with
// [Manager.Register], and give it a task with [Manager.Run]. To let a model
// start sub-agents, use packs.SubAgentTools.
//
// Each run has its own [agent.Agent], a new conversation and a copy of the
// ToolBox. The sub-agent sees only its prompt and the task. It inherits nothing
// from the agent that calls it, so:
//
//   - Set a [tools.Interceptor] on the ToolBox of each sub-agent that needs a
//     policy. An interceptor on another ToolBox does not cover it.
//   - Do not give a sub-agent the ToolBox that holds the tool that starts
//     sub-agents. It could then start sub-agents with no limit.
//
// Runs can happen at the same time, also of the same sub-agent. They share the
// LLM client and the tool handlers, which must be safe for concurrent use.
//
// To follow runs in progress, install a [Feedback]. To review the whole
// conversation of a run after it ends, install a [Debugger].
package subagent
