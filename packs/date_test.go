package packs

import (
	"context"
	"testing"
	"time"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
	"github.com/jjmrocha/go-algo/fn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDateToolsInstructions(t *testing.T) {
	t.Run("returns the date doctrine", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := DateTools(toolBox)
		require.NoError(t, err)
		t.Cleanup(func() { _ = pack.Close() })
		// when
		result := pack.Instructions()
		// then
		expected := &mcp.Instruction{Name: "date", Text: dateInstruction}
		assert.Equal(t, expected, result)
	})

	t.Run("still returns the date doctrine after Close", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := DateTools(toolBox)
		require.NoError(t, err)
		require.NoError(t, pack.Close())
		// when
		result := pack.Instructions()
		// then
		expected := &mcp.Instruction{Name: "date", Text: dateInstruction}
		assert.Equal(t, expected, result)
	})
}

func runDateTool(t *testing.T, name string, instant time.Time) string {
	t.Helper()

	toolBox := tools.NewToolBox()

	pack, err := dateTools(toolBox, func() time.Time { return instant })
	require.NoError(t, err)

	defer func() { _ = pack.Close() }()

	call := llm.ToolCall{ID: "call-1", Name: name}

	message, err := toolBox.Execute(t.Context(), call)
	require.NoError(t, err)

	return message.Content
}

func TestDateTools(t *testing.T) {
	t.Run("registers the three tools", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		// when
		pack, err := DateTools(toolBox)
		require.NoError(t, err)

		defer func() { _ = pack.Close() }()
		// then
		expected := []string{currentDateToolName, currentTimeToolName, timeZoneToolName}
		result := fn.Map(toolBox.Tools(), func(tool llm.Tool) string { return tool.Name })
		assert.ElementsMatch(t, expected, result)
	})

	t.Run("leaves a newer pack's tools in place on a second close", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		oldPack, err := DateTools(toolBox)
		require.NoError(t, err)
		require.NoError(t, oldPack.Close())
		newPack, err := DateTools(toolBox)
		require.NoError(t, err)
		defer func() { _ = newPack.Close() }()
		// when
		err = oldPack.Close()
		// then
		require.NoError(t, err)
		expected := []string{currentDateToolName, currentTimeToolName, timeZoneToolName}
		result := fn.Map(toolBox.Tools(), func(tool llm.Tool) string { return tool.Name })
		assert.ElementsMatch(t, expected, result)
	})

	t.Run("returns ErrToolNameTaken and registers nothing when a tool name is taken", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		taken := llm.Tool{Name: currentTimeToolName, Schema: tools.NewObjectBuilder().Build()}
		require.NoError(t, toolBox.Add(taken, func(context.Context, map[string]any) (string, error) { return "", nil }))
		// when
		pack, err := DateTools(toolBox)
		// then
		require.ErrorIs(t, err, tools.ErrToolNameTaken)
		assert.Nil(t, pack)
		expected := []string{currentTimeToolName}
		result := fn.Map(toolBox.Tools(), func(tool llm.Tool) string { return tool.Name })
		assert.Equal(t, expected, result)
	})

	t.Run("removes the three tools on close", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()

		pack, err := DateTools(toolBox)
		require.NoError(t, err)
		// when
		require.NoError(t, pack.Close())
		// then
		assert.Empty(t, toolBox.Tools())
	})

	t.Run("reports the date as year, month and day", func(t *testing.T) {
		// given
		instant := time.Date(2026, time.September, 20, 15, 4, 5, 0, time.UTC)
		// when
		result := runDateTool(t, currentDateToolName, instant)
		// then
		assert.Equal(t, "2026-09-20", result)
	})

	t.Run("reports the time to the millisecond on a 24 hour clock", func(t *testing.T) {
		testCases := []struct {
			name     string
			value    time.Time
			expected string
		}{
			{
				name:     "afternoon",
				value:    time.Date(2026, time.September, 20, 15, 4, 5, 250_000_000, time.UTC),
				expected: "15:04:05.250",
			},
			{
				name:     "single digits padded",
				value:    time.Date(2026, time.September, 20, 9, 5, 3, 7_000_000, time.UTC),
				expected: "09:05:03.007",
			},
			{
				name:     "midnight",
				value:    time.Date(2026, time.September, 20, 0, 0, 0, 0, time.UTC),
				expected: "00:00:00.000",
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				// given
				instant := testCase.value
				// when
				result := runDateTool(t, currentTimeToolName, instant)
				// then
				assert.Equal(t, testCase.expected, result)
			})
		}
	})

	t.Run("reports the host zone with its offset from utc", func(t *testing.T) {
		testCases := []struct {
			name     string
			zone     *time.Location
			expected string
		}{
			{
				name:     "named ahead of utc",
				zone:     time.FixedZone("WEST", 3600),
				expected: "WEST (UTC+01:00)",
			},
			{
				name:     "named behind utc",
				zone:     time.FixedZone("EST", -5*3600),
				expected: "EST (UTC-05:00)",
			},
			{
				name:     "utc itself",
				zone:     time.UTC,
				expected: "UTC (UTC+00:00)",
			},
			{
				name:     "half hour offset",
				zone:     time.FixedZone("IST", 5*3600+1800),
				expected: "IST (UTC+05:30)",
			},
			{
				name:     "negative half hour offset",
				zone:     time.FixedZone("NST", -(3*3600 + 1800)),
				expected: "NST (UTC-03:30)",
			},
			{
				name:     "unnamed zone",
				zone:     time.FixedZone("", 45*60),
				expected: "UTC+00:45",
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				// given
				instant := time.Date(2026, time.September, 20, 15, 4, 5, 0, testCase.zone)
				// when
				result := runDateTool(t, timeZoneToolName, instant)
				// then
				assert.Equal(t, testCase.expected, result)
			})
		}
	})
}
