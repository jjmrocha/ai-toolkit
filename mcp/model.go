package mcp

// Status is one registered MCP and whether it is running, as returned by
// [Manager.Status].
type Status struct {
	// Name is the MCP's registered name.
	Name string
	// Active is true while the MCP's process is running.
	Active bool
}

// Instruction is usage guidance for a model, labeled with the name of the MCP
// server or tool pack it came from.
type Instruction struct {
	// Name is the registered name of the MCP server, or the name of the tool pack.
	Name string
	// Text is the guidance.
	Text string
}
