package tools

import "errors"

// Errors returned by the tools package.
var (
	// ErrToolNotFound is returned by [ToolBox.Execute] when no tool has the
	// name in the call.
	ErrToolNotFound = errors.New("tool not found")

	// ErrInvalidToolName is returned by [ToolBox.Add] and [ToolBox.AddNew] when
	// [ValidToolName] rejects the tool's name.
	ErrInvalidToolName = errors.New("invalid tool name")

	// ErrNilHandler is returned by [ToolBox.Add] and [ToolBox.AddNew] when the
	// handler is nil.
	ErrNilHandler = errors.New("tool handler is nil")

	// ErrToolNameTaken is returned by [ToolBox.AddNew] when the ToolBox already
	// has a tool with the same name.
	ErrToolNameTaken = errors.New("tool name already taken")

	// ErrFieldNotFound is returned by the methods of [Arguments] that read a
	// required field, when the field is missing.
	ErrFieldNotFound = errors.New("missing required argument")

	// ErrInvalidFieldType is returned by the methods of [Arguments] when the
	// field, or an element of an array field, has another type.
	ErrInvalidFieldType = errors.New("invalid field type")
)
