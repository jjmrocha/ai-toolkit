// Package subagent lets a program hand a task to a second agent, the sub-agent,
// and get back only its final answer. A [Manager] holds the sub-agents the
// program offers. [Manager.Register] adds one as a [Config]: its name,
// description and prompt, the LLM client and [agent.Config] it runs with, and the
// tools and skills each run starts with. [Manager.Run] creates an agent, runs the
// task to its final answer and closes the agent's session.
//
// A sub-agent runs on an [agent.Agent], so it calls tools, loads skills and
// compacts its context the way any agent does. Every run starts with a new
// conversation. The sub-agent sees the task it was given, but not the
// conversation that asked for it, or earlier runs. Run blocks until the
// sub-agent answers.
//
// To follow runs while they block, install a [Feedback] with
// [Manager.SetFeedback]. It receives the start, end, tool calls and token usage
// of every run, with the sub-agent's name and the run's session ID.
// [Manager.RunningCount] tells how many runs are in progress.
//
// To review what a sub-agent did, install a [Debugger] with
// [Manager.SetDebugger]. It receives the whole conversation when a run ends: the
// system message, the task, and every reply, tool call and tool result. A failed
// run gives the conversation up to where the sub-agent stopped, with the error.
// The Debugger is separate from the Feedback, so a UI that follows runs and a
// host that saves them can both be installed.
//
// The program supplies everything a sub-agent uses, its model included. A
// sub-agent inherits nothing from the agent that asked for it. This has two
// consequences:
//
//   - A [tools.Interceptor] set on another ToolBox does not cover a sub-agent's
//     calls. Set one on the ToolBox of each sub-agent that needs a policy.
//   - Do not give a sub-agent the ToolBox that holds the tool that starts
//     sub-agents. It could then start sub-agents with no limit.
//
// Runs can happen at the same time, also of the same sub-agent. Each run has its
// own agent and its own copy of the ToolBox, so several sub-agents may share one
// ToolBox. The LLM client and the tool handlers are shared between runs, so they
// must be safe for concurrent use.
//
// To let a model start sub-agents, register the tool with packs.SubAgentTools.
package subagent
