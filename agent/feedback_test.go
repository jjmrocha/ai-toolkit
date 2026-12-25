package agent

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func exerciseAllEvents(fb Feedback) {
	fb.SessionStarted()
	fb.SessionResumed("abc")
	fb.ToolCalled("call-1", "echo", nil)
	fb.ToolReturned("call-1", "echo", "ok", nil, time.Millisecond)
	fb.InterimTextReceived("checking")
	fb.ContextCompacted()
	fb.ContextCompactionFailed(errors.New("boom"))
	fb.TokensUsed(5, 0)
	fb.SessionReset()
	fb.SessionClosed()
}

func TestNewWriterFeedback(t *testing.T) {
	events := []struct {
		name     string
		fire     func(Feedback)
		expected string
	}{
		{
			name:     "session started",
			fire:     func(fb Feedback) { fb.SessionStarted() },
			expected: "New session started\n",
		},
		{
			name:     "session resumed",
			fire:     func(fb Feedback) { fb.SessionResumed("abc") },
			expected: "Session resumed: abc\n",
		},
		{
			name:     "tool called",
			fire:     func(fb Feedback) { fb.ToolCalled("call-1", "get_weather", map[string]any{"city": "Lisbon"}) },
			expected: "Tool called: get_weather call-1 map[city:Lisbon]\n",
		},
		{
			name:     "tool called without arguments",
			fire:     func(fb Feedback) { fb.ToolCalled("call-1", "echo", nil) },
			expected: "Tool called: echo call-1\n",
		},
		{
			name: "tool failed",
			fire: func(fb Feedback) {
				fb.ToolReturned("call-1", "echo", "", errors.New("boom"), time.Millisecond)
			},
			expected: "Tool failed: echo call-1 boom 1ms\n",
		},
		{
			name:     "interim text received",
			fire:     func(fb Feedback) { fb.InterimTextReceived("Let me check the config") },
			expected: "Interim text received: Let me check the config\n",
		},
		{
			name:     "context compacted",
			fire:     func(fb Feedback) { fb.ContextCompacted() },
			expected: "Context was compacted\n",
		},
		{
			name:     "context compaction failed",
			fire:     func(fb Feedback) { fb.ContextCompactionFailed(errors.New("boom")) },
			expected: "Context compaction failed: boom\n",
		},
		{
			name: "tokens used",
			fire: func(fb Feedback) {
				fb.TokensUsed(115, 0)
			},
			expected: "Tokens used: 115\n",
		},
		{
			name:     "session reset",
			fire:     func(fb Feedback) { fb.SessionReset() },
			expected: "Session reset\n",
		},
		{
			name:     "session closed",
			fire:     func(fb Feedback) { fb.SessionClosed() },
			expected: "Session closed\n",
		},
	}

	for _, tc := range events {
		t.Run(tc.name, func(t *testing.T) {
			// given
			var out bytes.Buffer
			fb := NewWriterFeedback(&out)
			// when
			tc.fire(fb)
			// then
			result := out.String()
			assert.Equal(t, tc.expected, result)
		})
	}

	t.Run("writes one line per event, in the order they were fired", func(t *testing.T) {
		// given
		var out bytes.Buffer
		fb := NewWriterFeedback(&out)
		// when
		exerciseAllEvents(fb)
		// then
		result := out.String()
		expected := "New session started\n" +
			"Session resumed: abc\n" +
			"Tool called: echo call-1\n" +
			"Tool returned: echo call-1 ok 1ms\n" +
			"Interim text received: checking\n" +
			"Context was compacted\n" +
			"Context compaction failed: boom\n" +
			"Tokens used: 5\n" +
			"Session reset\n" +
			"Session closed\n"
		assert.Equal(t, expected, result)
	})

	t.Run("is safe for concurrent use", func(t *testing.T) {
		// given
		const calls = 50
		var out bytes.Buffer
		var wg sync.WaitGroup
		fb := NewWriterFeedback(&out)
		// when
		for range calls {
			wg.Go(func() {
				fb.ToolCalled("call-1", "echo", nil)
				fb.ToolReturned("call-1", "echo", "ok", nil, time.Millisecond)
			})
		}
		wg.Wait()
		// then
		result := out.String()
		assert.Equal(t, calls, strings.Count(result, "Tool called: echo call-1\n"))
		assert.Equal(t, calls, strings.Count(result, "Tool returned: echo call-1 ok 1ms\n"))
	})
}

type compactionFailureCounter struct {
	NopFeedback
	failed int
}

func (c *compactionFailureCounter) ContextCompactionFailed(_ error) {
	c.failed++
}

func TestNopFeedback(t *testing.T) {
	t.Run("an embedding type receives the events it overrides", func(t *testing.T) {
		// given
		counter := &compactionFailureCounter{}
		agt := failingCompactionAgent(t, counter)
		// when
		_, err := agt.CompactContext(t.Context())
		// then
		require.Error(t, err)
		assert.Equal(t, 1, counter.failed)
	})
}
