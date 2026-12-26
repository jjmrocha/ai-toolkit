package mcp

// Status tells whether a registered server is running. [Manager.Status] returns
// it.
type Status struct {
	// Name is the server's [ClientConfig.Name].
	Name string
	// Active is true while the server is running.
	Active bool
}

// Instruction is guidance for a model on how to use the tools of an MCP server
// or a tool pack.
type Instruction struct {
	// Name is the name of the MCP server or the tool pack.
	Name string
	// Text is the guidance.
	Text string
}
