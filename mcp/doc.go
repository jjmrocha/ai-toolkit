// Package mcp adds the tools of MCP (Model Context Protocol) servers to a
// [tools.ToolBox], so a model calls them like any other tool.
//
// A [Client] starts one server as a child process and talks to it over stdin
// and stdout. It registers the server's tools, and updates them when the server
// changes its tool list. A [Manager] starts and stops several servers by name,
// with all their tools in one ToolBox.
package mcp
