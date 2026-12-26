package packs

import "errors"

// ErrInvalidTimeout is returned by the tool of [ShellTools] when the timeout is
// less than 1 millisecond or more than 10 minutes.
var ErrInvalidTimeout = errors.New("invalid timeout")

// ErrInvalidRange is returned by the read and search tools of [FileTools] when
// the offset or the limit is less than 1.
var ErrInvalidRange = errors.New("invalid range")

// ErrNoMatch is returned by the edit tool of [FileTools] when the text to
// replace is not in the file.
var ErrNoMatch = errors.New("no match")

// ErrManyMatches is returned by the edit tool of [FileTools] when the text to
// replace is in the file more than once.
var ErrManyMatches = errors.New("more than one match")

// ErrInvalidPattern is returned by the search tool of [FileTools] when the
// regular expression or the file name pattern is not valid.
var ErrInvalidPattern = errors.New("invalid pattern")

// ErrNoAgents is returned by [SubAgentTools] when the [subagent.Manager] has no
// sub-agents.
var ErrNoAgents = errors.New("no agents registered")

// ErrNoProject is returned by [CodingTools] when [CodingConfig.Project] is
// empty.
var ErrNoProject = errors.New("no project")
