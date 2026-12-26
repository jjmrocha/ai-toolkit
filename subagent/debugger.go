package subagent

import "github.com/jjmrocha/ai-toolkit/llm"

// Debugger receives the whole conversation of each run when it ends, so you can
// review how the sub-agent followed its instructions. Install one with
// [Manager.SetDebugger].
//
// messages holds the system message, the task, and every reply, tool call and
// tool result. It is a copy, so the Debugger may keep it. err is the error
// [Manager.Run] returns, or nil. After an error, messages ends where the
// sub-agent stopped.
//
// A run that fails before the sub-agent starts, such as one with an unknown
// name, does not call the Debugger.
//
// [Manager.Run] waits for the Debugger, so a slow one delays the answer. Runs
// can happen at the same time, so it must be safe for concurrent use.
type Debugger func(agentName string, messages []llm.Message, err error)

func nopDebugger(string, []llm.Message, error) {}
