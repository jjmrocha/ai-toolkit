// Package tools connects the tool calls of a model to Go code. A [ToolBox]
// holds each [llm.Tool] definition with the [Handler] that runs it.
// [ObjectBuilder] builds the JSON Schema of a tool's parameters, and
// [Arguments] reads the arguments of a call.
package tools
