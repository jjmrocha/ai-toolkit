package agent

import "errors"

// Errors returned by the agent package.
var (
	// ErrNoSession is returned by [Agent.Process] and [Agent.ResetSession] when no
	// session has been started, or it was closed.
	ErrNoSession = errors.New("no session started")
	// ErrNoLLM is returned by [New] when the client is nil.
	ErrNoLLM = errors.New("no LLM provided")
	// ErrMaxIterations is returned by [Agent.Process] when the model still asks
	// for tools after Config.MaxIterations model calls.
	ErrMaxIterations = errors.New("maximum tool iterations reached")
	// ErrInvalidThreshold is returned by [New] when
	// Config.CompactionThresholdPercent is outside 0 to 100.
	ErrInvalidThreshold = errors.New("compaction threshold percent must be between 0 and 100")
	// ErrEmptySummary is returned by [Agent.CompactContext] when the model replies
	// with no text to the request for a summary.
	ErrEmptySummary = errors.New("empty compaction summary")
)
