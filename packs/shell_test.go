package packs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runShellTool(t *testing.T, args map[string]any) (string, error) {
	t.Helper()

	return runShellToolWith(t, ShellConfig{}, args)
}

func runShellToolWith(t *testing.T, cfg ShellConfig, args map[string]any) (string, error) {
	t.Helper()

	toolBox := tools.NewToolBox()

	pack, err := ShellTools(toolBox, cfg)
	require.NoError(t, err)

	defer func() { _ = pack.Close() }()

	call := llm.ToolCall{ID: "call-1", Name: shellToolName, Arguments: args}

	message, err := toolBox.Execute(t.Context(), call)
	if err != nil {
		return "", err
	}

	return message.Content, nil
}

func TestShellTools(t *testing.T) {
	t.Run("registers the shell tool", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		// when
		pack, err := ShellTools(toolBox, ShellConfig{})
		require.NoError(t, err)

		defer func() { _ = pack.Close() }()
		// then
		require.Len(t, toolBox.Tools(), 1)
		assert.Equal(t, shellToolName, toolBox.Tools()[0].Name)
	})

	t.Run("names the configured folder to the model", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		dir := t.TempDir()
		// when
		pack, err := ShellTools(toolBox, ShellConfig{Dir: dir})
		// then
		require.NoError(t, err)
		t.Cleanup(func() { _ = pack.Close() })

		tool, found := toolBox.Tool(shellToolName)
		require.True(t, found)

		properties, isMap := tool.Schema["properties"].(map[string]any)
		require.True(t, isMap)

		workdir, isMap := properties[workdirArg].(map[string]any)
		require.True(t, isMap)
		assert.Contains(t, workdir["description"], dir)
	})

	t.Run("removes the tool on close", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := ShellTools(toolBox, ShellConfig{})
		require.NoError(t, err)
		// when
		err = pack.Close()
		// then
		require.NoError(t, err)
		assert.Empty(t, toolBox.Tools())
	})

	t.Run("leaves a newer pack's tool in place on a second close", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		oldPack, err := ShellTools(toolBox, ShellConfig{})
		require.NoError(t, err)
		require.NoError(t, oldPack.Close())

		newPack, err := ShellTools(toolBox, ShellConfig{})
		require.NoError(t, err)

		defer func() { _ = newPack.Close() }()
		// when
		err = oldPack.Close()
		// then
		require.NoError(t, err)
		require.Len(t, toolBox.Tools(), 1)
		assert.Equal(t, shellToolName, toolBox.Tools()[0].Name)
	})
}

func TestShellToolsInstructions(t *testing.T) {
	t.Run("returns the shell doctrine", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := ShellTools(toolBox, ShellConfig{})
		require.NoError(t, err)
		t.Cleanup(func() { _ = pack.Close() })
		// when
		result := pack.Instructions()
		// then
		expected := &mcp.Instruction{Name: "shell", Text: shellInstruction}
		assert.Equal(t, expected, result)
	})

	t.Run("still returns the shell doctrine after Close", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := ShellTools(toolBox, ShellConfig{})
		require.NoError(t, err)
		require.NoError(t, pack.Close())
		// when
		result := pack.Instructions()
		// then
		expected := &mcp.Instruction{Name: "shell", Text: shellInstruction}
		assert.Equal(t, expected, result)
	})
}

func TestShellRunTool(t *testing.T) {
	t.Run("returns the output and the exit status", func(t *testing.T) {
		// given
		args := map[string]any{"command": "echo hello"}
		// when
		result, err := runShellTool(t, args)
		// then
		require.NoError(t, err)
		expected := "exit status: 0\n<output>\nhello\n</output>"
		assert.Equal(t, expected, result)
	})

	t.Run("captures stdout and stderr in the order they were written", func(t *testing.T) {
		// given
		args := map[string]any{"command": "echo out1; echo err1 >&2; echo out2"}
		// when
		result, err := runShellTool(t, args)
		// then
		require.NoError(t, err)
		expected := "exit status: 0\n<output>\nout1\nerr1\nout2\n</output>"
		assert.Equal(t, expected, result)
	})

	t.Run("reports a non-zero exit without failing", func(t *testing.T) {
		// given
		args := map[string]any{"command": "echo broken >&2; exit 3"}
		// when
		result, err := runShellTool(t, args)
		// then
		require.NoError(t, err)
		expected := "exit status: 3\n<output>\nbroken\n</output>"
		assert.Equal(t, expected, result)
	})

	t.Run("runs in the requested folder", func(t *testing.T) {
		// given
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "data.txt"), []byte("payload"), 0o600))
		args := map[string]any{"command": "cat data.txt", "workdir": dir}
		// when
		result, err := runShellTool(t, args)
		// then
		require.NoError(t, err)
		expected := "exit status: 0\n<output>\npayload\n</output>"
		assert.Equal(t, expected, result)
	})

	t.Run("runs in the process folder by default", func(t *testing.T) {
		// given
		args := map[string]any{"command": "ls"}
		// when
		result, err := runShellTool(t, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, "shell_test.go")
	})

	t.Run("resolves the folder against the configured one", func(t *testing.T) {
		configured, other := t.TempDir(), t.TempDir()
		nested := filepath.Join(configured, "docs")
		require.NoError(t, os.Mkdir(nested, 0o750))

		for dir, content := range map[string]string{configured: "root", nested: "nested", other: "other"} {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "data.txt"), []byte(content), 0o600))
		}

		testCases := []struct {
			name     string
			args     map[string]any
			expected string
		}{
			{name: "no folder in the call", args: map[string]any{"command": "cat data.txt"}, expected: "root"},
			{name: "relative folder in the call", args: map[string]any{"command": "cat data.txt", "workdir": "docs"}, expected: "nested"},
			{name: "absolute folder in the call", args: map[string]any{"command": "cat data.txt", "workdir": other}, expected: "other"},
		}

		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				// when
				result, err := runShellToolWith(t, ShellConfig{Dir: configured}, testCase.args)
				// then
				require.NoError(t, err)
				assert.Equal(t, "exit status: 0\n<output>\n"+testCase.expected+"\n</output>", result)
			})
		}
	})

	t.Run("reports a timeout, with the output so far, without failing", func(t *testing.T) {
		// given
		args := map[string]any{"command": "echo building; sleep 5", "timeout_ms": float64(500)}
		// when
		result, err := runShellTool(t, args)
		// then
		require.NoError(t, err)
		expected := "timed out after 500 ms, retry with a larger timeout_ms if the command needs longer\n" +
			"exit status: -1\n<output>\nbuilding\n</output>"
		assert.Equal(t, expected, result)
	})

	t.Run("truncates output past the cap", func(t *testing.T) {
		// given
		args := map[string]any{"command": `awk 'BEGIN{for(i=0;i<1600;i++) printf "%1000s\n", "x"}'`}
		// when
		result, err := runShellTool(t, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, `<output truncated="true">`)
		assert.Less(t, len(result), maxShellOutputBytes+1024)
	})

	t.Run("fails on a folder it cannot run in", func(t *testing.T) {
		// given
		args := map[string]any{"command": "echo hello", "workdir": filepath.Join(t.TempDir(), "missing")}
		// when
		_, err := runShellTool(t, args)
		// then
		assert.Error(t, err)
	})

	t.Run("rejects a call it cannot run", func(t *testing.T) {
		testCases := []struct {
			name     string
			args     map[string]any
			expected error
		}{
			{
				name:     "without a command",
				args:     map[string]any{},
				expected: tools.ErrFieldNotFound,
			},
			{
				name:     "with a timeout over the ceiling",
				args:     map[string]any{"command": "echo hello", "timeout_ms": float64(600001)},
				expected: ErrInvalidTimeout,
			},
			{
				name:     "with a timeout too large for a duration",
				args:     map[string]any{"command": "echo hello", "timeout_ms": float64(18446744073710)},
				expected: ErrInvalidTimeout,
			},
			{
				name:     "with a timeout of zero",
				args:     map[string]any{"command": "echo hello", "timeout_ms": float64(0)},
				expected: ErrInvalidTimeout,
			},
			{
				name:     "with a negative timeout",
				args:     map[string]any{"command": "echo hello", "timeout_ms": float64(-1)},
				expected: ErrInvalidTimeout,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// when
				_, err := runShellTool(t, tc.args)
				// then
				assert.ErrorIs(t, err, tc.expected)
			})
		}
	})
}
