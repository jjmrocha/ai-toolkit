package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func noopHandler(context.Context, map[string]any) (string, error) { return "", nil }

func TestValidToolName(t *testing.T) {
	t.Run("accepts letters, digits, underscores and hyphens", func(t *testing.T) {
		// when
		result := ValidToolName("get_weather-2")
		// then
		assert.True(t, result)
	})

	t.Run("rejects a name carrying a character the providers reject", func(t *testing.T) {
		// when
		result := ValidToolName("github.create_issue")
		// then
		assert.False(t, result)
	})

	t.Run("rejects an empty name", func(t *testing.T) {
		// when
		result := ValidToolName("")
		// then
		assert.False(t, result)
	})

	t.Run("accepts a name of exactly MaxToolNameLength", func(t *testing.T) {
		// given
		name := strings.Repeat("a", MaxToolNameLength)
		// when
		result := ValidToolName(name)
		// then
		assert.True(t, result)
	})

	t.Run("rejects a name longer than MaxToolNameLength", func(t *testing.T) {
		// given
		name := strings.Repeat("a", MaxToolNameLength+1)
		// when
		result := ValidToolName(name)
		// then
		assert.False(t, result)
	})
}

func TestSanitizeToolName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "leaves an already valid name untouched", input: "get_weather-2", expected: "get_weather-2"},
		{name: "replaces a dot", input: "github.create_issue", expected: "github_create_issue"},
		{name: "replaces a space", input: "get weather", expected: "get_weather"},
		{name: "replaces a multi-byte rune with a single underscore", input: "café", expected: "caf_"},
		{name: "leaves an empty name empty", input: "", expected: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// given
			input := tc.input
			// when
			result := SanitizeToolName(input)
			// then
			assert.Equal(t, tc.expected, result)
		})
	}

	t.Run("does not bound the length", func(t *testing.T) {
		// given
		input := strings.Repeat(".", MaxToolNameLength+10)
		// when
		result := SanitizeToolName(input)
		// then
		assert.Len(t, result, MaxToolNameLength+10)
		assert.False(t, ValidToolName(result))
	})
}

func TestToolBoxClone(t *testing.T) {
	t.Run("copies the tools and their handlers", func(t *testing.T) {
		// given
		toolBox := NewToolBox()
		require.NoError(t, toolBox.Add(llm.Tool{Name: "read_file"}, func(context.Context, map[string]any) (string, error) {
			return "content", nil
		}))
		// when
		result := toolBox.Clone()
		// then
		assert.Equal(t, toolBox.Tools(), result.Tools())
		message, err := result.Execute(t.Context(), llm.ToolCall{ID: "call-1", Name: "read_file"})
		require.NoError(t, err)
		assert.Equal(t, "content", message.Content)
	})

	t.Run("copies the interceptor", func(t *testing.T) {
		// given
		errBlocked := errors.New("blocked")
		toolBox := NewToolBox()
		require.NoError(t, toolBox.Add(llm.Tool{Name: "read_file"}, noopHandler))
		toolBox.SetInterceptor(func(context.Context, llm.Tool, llm.ToolCall) error { return errBlocked })
		// when
		result := toolBox.Clone()
		// then
		_, err := result.Execute(t.Context(), llm.ToolCall{ID: "call-1", Name: "read_file"})
		assert.ErrorIs(t, err, errBlocked)
	})

	t.Run("gives the interceptor the definition of a tool added to the copy", func(t *testing.T) {
		// given
		var result llm.Tool

		toolBox := NewToolBox()
		toolBox.SetInterceptor(func(_ context.Context, tool llm.Tool, _ llm.ToolCall) error {
			result = tool
			return nil
		})
		expected := llm.Tool{Name: "skill_load", Description: "Load a skill"}
		clone := toolBox.Clone()
		require.NoError(t, clone.Add(expected, noopHandler))
		// when
		_, err := clone.Execute(t.Context(), llm.ToolCall{ID: "call-1", Name: "skill_load"})
		// then
		require.NoError(t, err)
		assert.Equal(t, expected, result)
	})

	t.Run("keeps later changes in one box out of the other", func(t *testing.T) {
		// given
		toolBox := NewToolBox()
		require.NoError(t, toolBox.Add(llm.Tool{Name: "read_file"}, noopHandler))
		// when
		result := toolBox.Clone()
		// then
		result.Remove("read_file")
		require.NoError(t, result.Add(llm.Tool{Name: "skill_load"}, noopHandler))
		require.NoError(t, toolBox.Add(llm.Tool{Name: "write_file"}, noopHandler))
		assert.Equal(t, []llm.Tool{{Name: "read_file"}, {Name: "write_file"}}, toolBox.Tools())
		assert.Equal(t, []llm.Tool{{Name: "skill_load"}}, result.Tools())
	})

	t.Run("accepts tools in the copy of an empty box", func(t *testing.T) {
		// given
		toolBox := NewToolBox()
		// when
		result := toolBox.Clone()
		// then
		require.NoError(t, result.Add(llm.Tool{Name: "read_file"}, noopHandler))
		assert.Len(t, result.Tools(), 1)
	})
}

func TestToolBoxAdd(t *testing.T) {
	t.Run("registers a tool with a valid name", func(t *testing.T) {
		// given
		box := NewToolBox()
		// when
		err := box.Add(llm.Tool{Name: "srv__echo-1"}, noopHandler)
		// then
		require.NoError(t, err)
		require.Len(t, box.Tools(), 1)
	})

	t.Run("re-registering a name replaces the previous tool", func(t *testing.T) {
		// given
		box := NewToolBox()
		require.NoError(t, box.Add(llm.Tool{Name: "x"}, func(context.Context, map[string]any) (string, error) { return "first", nil }))
		// when
		err := box.Add(llm.Tool{Name: "x"}, func(context.Context, map[string]any) (string, error) { return "second", nil })
		// then
		require.NoError(t, err)
		require.Len(t, box.Tools(), 1)
		result, err := box.Execute(t.Context(), llm.ToolCall{Name: "x"})
		require.NoError(t, err)
		assert.Equal(t, "second", result.Content)
	})

	t.Run("rejects a name with an illegal character and does not register it", func(t *testing.T) {
		// given
		box := NewToolBox()
		// when
		err := box.Add(llm.Tool{Name: "srv.echo"}, noopHandler)
		// then
		assert.ErrorIs(t, err, ErrInvalidToolName)
		assert.Empty(t, box.Tools())
	})

	t.Run("rejects a nil handler and does not register it", func(t *testing.T) {
		// given
		box := NewToolBox()
		// when
		err := box.Add(llm.Tool{Name: "echo"}, nil)
		// then
		assert.ErrorIs(t, err, ErrNilHandler)
		assert.Empty(t, box.Tools())
	})
}

func TestToolBoxAddNew(t *testing.T) {
	t.Run("registers a tool under a free name", func(t *testing.T) {
		// given
		box := NewToolBox()
		expected := llm.Tool{Name: "read", Description: "reads a file"}
		// when
		err := box.AddNew(expected, noopHandler)
		// then
		require.NoError(t, err)
		result, _ := box.Tool("read")
		assert.Equal(t, expected, result)
	})

	t.Run("returns ErrToolNameTaken and keeps the first tool for a taken name", func(t *testing.T) {
		// given
		box := NewToolBox()
		expected := llm.Tool{Name: "read", Description: "reads a file"}
		require.NoError(t, box.Add(expected, noopHandler))
		// when
		err := box.AddNew(llm.Tool{Name: "read", Description: "reads a page"}, noopHandler)
		// then
		require.ErrorIs(t, err, ErrToolNameTaken)
		result, _ := box.Tool("read")
		assert.Equal(t, expected, result)
	})

	t.Run("registers only one of many concurrent tools with the same name", func(t *testing.T) {
		// given
		box := NewToolBox()
		var (
			wg     sync.WaitGroup
			result atomic.Int32
		)
		// when
		for range 50 {
			wg.Go(func() {
				if box.AddNew(llm.Tool{Name: "read"}, noopHandler) == nil {
					result.Add(1)
				}
			})
		}
		wg.Wait()
		// then
		assert.Equal(t, int32(1), result.Load())
	})

	errorCases := []struct {
		name     string
		tool     llm.Tool
		handler  Handler
		expected error
	}{
		{name: "rejects an invalid name", tool: llm.Tool{Name: "read file"}, handler: noopHandler, expected: ErrInvalidToolName},
		{name: "rejects a nil handler", tool: llm.Tool{Name: "read"}, expected: ErrNilHandler},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			box := NewToolBox()
			// when
			err := box.AddNew(tc.tool, tc.handler)
			// then
			require.ErrorIs(t, err, tc.expected)
			assert.Empty(t, box.Tools())
		})
	}
}

func TestToolBoxRemove(t *testing.T) {
	t.Run("removes a registered tool", func(t *testing.T) {
		// given
		box := NewToolBox()
		require.NoError(t, box.Add(llm.Tool{Name: "a"}, noopHandler))
		// when
		box.Remove("a")
		// then
		assert.Empty(t, box.Tools())
		_, err := box.Execute(t.Context(), llm.ToolCall{Name: "a"})
		assert.ErrorIs(t, err, ErrToolNotFound)
	})

	t.Run("is a no-op for an unknown tool", func(t *testing.T) {
		// given
		box := NewToolBox()
		require.NoError(t, box.Add(llm.Tool{Name: "a"}, noopHandler))
		// when
		box.Remove("ghost")
		// then
		result := box.Tools()
		require.Len(t, result, 1)
		assert.Equal(t, "a", result[0].Name)
	})
}

func TestToolBoxTools(t *testing.T) {
	t.Run("returns the tools sorted by name", func(t *testing.T) {
		// given
		box := NewToolBox()
		require.NoError(t, box.Add(llm.Tool{Name: "zeta"}, noopHandler))
		require.NoError(t, box.Add(llm.Tool{Name: "alpha"}, noopHandler))
		require.NoError(t, box.Add(llm.Tool{Name: "mid"}, noopHandler))
		// when
		result := box.Tools()
		// then
		expected := []string{"alpha", "mid", "zeta"}
		names := []string{result[0].Name, result[1].Name, result[2].Name}
		assert.Equal(t, expected, names)
	})

	t.Run("returns nothing for an empty box", func(t *testing.T) {
		// given
		box := NewToolBox()
		// when
		result := box.Tools()
		// then
		assert.Empty(t, result)
	})
}

func TestToolBoxTool(t *testing.T) {
	t.Run("returns the definition of a registered tool", func(t *testing.T) {
		// given
		box := NewToolBox()
		expected := llm.Tool{
			Name:        "get_weather",
			Description: "reports the weather",
			Schema:      map[string]any{"type": "object"},
		}
		require.NoError(t, box.Add(expected, noopHandler))
		// when
		result, found := box.Tool("get_weather")
		// then
		require.True(t, found)
		assert.Equal(t, expected, result)
	})

	t.Run("returns false for an unknown tool", func(t *testing.T) {
		// given
		box := NewToolBox()
		require.NoError(t, box.Add(llm.Tool{Name: "a"}, noopHandler))
		// when
		result, found := box.Tool("ghost")
		// then
		assert.False(t, found)
		assert.Equal(t, llm.Tool{}, result)
	})

	t.Run("returns the replacement after a name is re-registered", func(t *testing.T) {
		// given
		box := NewToolBox()
		require.NoError(t, box.Add(llm.Tool{Name: "x", Description: "first"}, noopHandler))
		require.NoError(t, box.Add(llm.Tool{Name: "x", Description: "second"}, noopHandler))
		// when
		result, found := box.Tool("x")
		// then
		require.True(t, found)
		assert.Equal(t, "second", result.Description)
	})

	t.Run("returns false after the tool is removed", func(t *testing.T) {
		// given
		box := NewToolBox()
		require.NoError(t, box.Add(llm.Tool{Name: "a"}, noopHandler))
		box.Remove("a")
		// when
		result, found := box.Tool("a")
		// then
		assert.False(t, found)
		assert.Equal(t, llm.Tool{}, result)
	})
}

func TestToolBoxConcurrentAccess(t *testing.T) {
	// given
	const goroutines = 50

	box := NewToolBox()
	require.NoError(t, box.Add(llm.Tool{Name: "stable"}, noopHandler))

	var wg sync.WaitGroup
	// when
	for i := range goroutines {
		name := fmt.Sprintf("tool-%d", i)

		wg.Go(func() {
			_ = box.Add(llm.Tool{Name: name}, noopHandler)
			box.Remove(name)
		})
		wg.Go(func() {
			_ = box.Tools()
			_, _ = box.Tool("stable")
			_, _ = box.Execute(t.Context(), llm.ToolCall{Name: "stable"})
		})
	}

	wg.Wait()
	// then
	result, err := box.Execute(t.Context(), llm.ToolCall{Name: "stable"})
	require.NoError(t, err)
	assert.Equal(t, "stable", result.ToolName)
	assert.Len(t, box.Tools(), 1)
}

func TestToolBoxExecute(t *testing.T) {
	t.Run("runs the handler and wraps its result", func(t *testing.T) {
		// given
		box := NewToolBox()
		var gotArgs map[string]any
		require.NoError(t, box.Add(llm.Tool{Name: "echo"}, func(_ context.Context, args map[string]any) (string, error) {
			gotArgs = args
			return "sunny", nil
		}))
		call := llm.ToolCall{ID: "call_1", Name: "echo", Arguments: map[string]any{"city": "Lisbon"}}
		// when
		result, err := box.Execute(t.Context(), call)
		// then
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "call_1", result.ToolCallID)
		assert.Equal(t, "echo", result.ToolName)
		assert.Equal(t, "sunny", result.Content)
		assert.Equal(t, map[string]any{"city": "Lisbon"}, gotArgs)
	})

	t.Run("returns ErrToolNotFound for an unknown tool", func(t *testing.T) {
		// given
		box := NewToolBox()
		// when
		result, err := box.Execute(t.Context(), llm.ToolCall{Name: "missing"})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrToolNotFound)
		assert.ErrorContains(t, err, "missing")
	})

	t.Run("wraps the handler error", func(t *testing.T) {
		// given
		box := NewToolBox()
		expectedErr := errors.New("boom")
		require.NoError(t, box.Add(llm.Tool{Name: "fail"}, func(context.Context, map[string]any) (string, error) {
			return "", expectedErr
		}))
		// when
		result, err := box.Execute(t.Context(), llm.ToolCall{Name: "fail"})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, expectedErr)
	})

	t.Run("passes the caller's context to the handler", func(t *testing.T) {
		// given
		type ctxKey string
		const key ctxKey = "k"
		box := NewToolBox()
		var got any
		require.NoError(t, box.Add(llm.Tool{Name: "peek"}, func(ctx context.Context, _ map[string]any) (string, error) {
			got = ctx.Value(key)
			return "ok", nil
		}))
		ctx := context.WithValue(t.Context(), key, "v")
		// when
		_, err := box.Execute(ctx, llm.ToolCall{Name: "peek"})
		// then
		require.NoError(t, err)
		assert.Equal(t, "v", got)
	})

	t.Run("does not run the handler when the context is cancelled", func(t *testing.T) {
		// given
		box := NewToolBox()
		handlerRan := false
		require.NoError(t, box.Add(llm.Tool{Name: "write"}, func(context.Context, map[string]any) (string, error) {
			handlerRan = true
			return "written", nil
		}))
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		// when
		result, err := box.Execute(ctx, llm.ToolCall{Name: "write"})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, context.Canceled)
		assert.False(t, handlerRan)
	})
}

func TestToolBoxSetInterceptor(t *testing.T) {
	t.Run("runs the handler when the interceptor allows the call", func(t *testing.T) {
		// given
		box := NewToolBox()
		handlerRan := false
		expectedTool := llm.Tool{Name: "echo", Description: "Repeats the city"}
		require.NoError(t, box.Add(expectedTool, func(context.Context, map[string]any) (string, error) {
			handlerRan = true
			return "allowed", nil
		}))
		var (
			seenTool llm.Tool
			seen     llm.ToolCall
		)
		box.SetInterceptor(func(_ context.Context, tool llm.Tool, call llm.ToolCall) error {
			seenTool, seen = tool, call
			return nil
		})
		expected := llm.ToolCall{ID: "call_1", Name: "echo", Arguments: map[string]any{"city": "Braga"}}
		// when
		result, err := box.Execute(t.Context(), expected)
		// then
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "allowed", result.Content)
		assert.True(t, handlerRan)
		assert.Equal(t, expectedTool, seenTool)
		assert.Equal(t, expected, seen)
	})

	t.Run("blocks the call when the interceptor returns an error", func(t *testing.T) {
		// given
		box := NewToolBox()
		handlerRan := false
		require.NoError(t, box.Add(llm.Tool{Name: "shell"}, func(context.Context, map[string]any) (string, error) {
			handlerRan = true
			return "ok", nil
		}))
		expectedErr := errors.New("blocked by policy")
		box.SetInterceptor(func(context.Context, llm.Tool, llm.ToolCall) error {
			return expectedErr
		})
		// when
		result, err := box.Execute(t.Context(), llm.ToolCall{Name: "shell"})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, expectedErr)
		assert.False(t, handlerRan)
	})

	t.Run("does not run the handler when the context is cancelled while the interceptor runs", func(t *testing.T) {
		// given
		box := NewToolBox()
		handlerRan := false
		require.NoError(t, box.Add(llm.Tool{Name: "write"}, func(context.Context, map[string]any) (string, error) {
			handlerRan = true
			return "written", nil
		}))
		ctx, cancel := context.WithCancel(t.Context())
		box.SetInterceptor(func(context.Context, llm.Tool, llm.ToolCall) error {
			cancel()
			return nil
		})
		// when
		result, err := box.Execute(ctx, llm.ToolCall{Name: "write"})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, context.Canceled)
		assert.False(t, handlerRan)
	})

	t.Run("does not consult the interceptor for an unknown tool", func(t *testing.T) {
		// given
		box := NewToolBox()
		intercepted := false
		box.SetInterceptor(func(context.Context, llm.Tool, llm.ToolCall) error {
			intercepted = true
			return nil
		})
		// when
		result, err := box.Execute(t.Context(), llm.ToolCall{Name: "missing"})
		// then
		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrToolNotFound)
		assert.False(t, intercepted)
	})

	t.Run("clears a previously set interceptor when given nil", func(t *testing.T) {
		// given
		box := NewToolBox()
		require.NoError(t, box.Add(llm.Tool{Name: "echo"}, func(context.Context, map[string]any) (string, error) {
			return "cleared", nil
		}))
		box.SetInterceptor(func(context.Context, llm.Tool, llm.ToolCall) error {
			return errors.New("blocked by policy")
		})
		box.SetInterceptor(nil)
		// when
		result, err := box.Execute(t.Context(), llm.ToolCall{Name: "echo"})
		// then
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "cleared", result.Content)
	})

	t.Run("is safe to set while calls are executing", func(t *testing.T) {
		// given
		const goroutines = 50

		box := NewToolBox()
		require.NoError(t, box.Add(llm.Tool{Name: "stable"}, noopHandler))

		var wg sync.WaitGroup
		// when
		for range goroutines {
			wg.Go(func() {
				box.SetInterceptor(func(context.Context, llm.Tool, llm.ToolCall) error { return nil })
			})
			wg.Go(func() {
				_, _ = box.Execute(t.Context(), llm.ToolCall{Name: "stable"})
			})
		}

		wg.Wait()
		// then
		box.SetInterceptor(nil)
		result, err := box.Execute(t.Context(), llm.ToolCall{Name: "stable"})
		require.NoError(t, err)
		assert.Equal(t, "stable", result.ToolName)
	})
}
