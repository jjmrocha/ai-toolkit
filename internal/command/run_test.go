package command

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRun(t *testing.T) {
	t.Run("returns the output and a zero exit code", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "echo first; echo second"}}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := &RunResult{ExitCode: 0, Output: []string{"first", "second"}}
		assert.Equal(t, expected, result)
	})

	t.Run("returns the exit code of a failing command", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "echo bad; exit 3"}}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := &RunResult{ExitCode: 3, Output: []string{"bad"}}
		assert.Equal(t, expected, result)
	})

	t.Run("merges stderr into the output", func(t *testing.T) {
		// given
		cfg := RunConfig{
			Path: "sh",
			Args: []string{"-c", "echo out1; echo err1 >&2; echo out2"},
		}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := []string{"out1", "err1", "out2"}
		assert.Equal(t, expected, result.Output)
	})

	t.Run("keeps blank lines", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", `printf 'a\n\nb\n'`}}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := []string{"a", "", "b"}
		assert.Equal(t, expected, result.Output)
	})

	t.Run("returns no output for a silent command", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "exit 0"}}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		assert.Empty(t, result.Output)
	})

	t.Run("does not wait on a command that reads stdin", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "cat"}}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		assert.Empty(t, result.Output)
	})

	t.Run("keeps the line that passes MaxOutputBytes and stops there", func(t *testing.T) {
		// given
		cfg := RunConfig{
			Path:           "sh",
			Args:           []string{"-c", "echo aaaa; echo bbbb; echo cccc; echo dddd"},
			MaxOutputBytes: 10,
		}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := &RunResult{ExitCode: 0, Output: []string{"aaaa", "bbbb", "cccc"}, Truncated: true}
		assert.Equal(t, expected, result)
	})

	t.Run("is not truncated when the output fits exactly", func(t *testing.T) {
		// given
		cfg := RunConfig{
			Path:           "sh",
			Args:           []string{"-c", "echo aaaa; echo bbbb"},
			MaxOutputBytes: 10,
		}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		assert.False(t, result.Truncated)
		assert.Len(t, result.Output, 2)
	})

	t.Run("keeps the exit code of a command that finished before the cap stopped it", func(t *testing.T) {
		// given
		cfg := RunConfig{
			Path:           "sh",
			Args:           []string{"-c", "echo aaaa; echo bbbb; echo cccc; exit 2"},
			MaxOutputBytes: 5,
		}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		assert.True(t, result.Truncated)
		assert.Equal(t, 2, result.ExitCode)
	})

	t.Run("stops a command that keeps running past MaxOutputBytes", func(t *testing.T) {
		// given
		cfg := RunConfig{
			Path:           "sh",
			Args:           []string{"-c", "echo aaaa; echo bbbb; sleep 30"},
			MaxOutputBytes: 5,
		}
		// when
		start := time.Now()
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		assert.True(t, result.Truncated)
		assert.Less(t, time.Since(start), 10*time.Second)
	})

	t.Run("bounds the output of a command that writes one long line", func(t *testing.T) {
		// given
		cfg := RunConfig{
			Path:           "sh",
			Args:           []string{"-c", "head -c 100000 /dev/zero | tr '\\0' x"},
			MaxOutputBytes: 1000,
		}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := []string{strings.Repeat("x", 1000)}
		assert.Equal(t, expected, result.Output)
		assert.True(t, result.Truncated)
	})

	t.Run("runs the command in Dir", func(t *testing.T) {
		// given
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "data.txt"), []byte("payload"), 0o600))
		cfg := RunConfig{Path: "cat", Args: []string{"data.txt"}, Dir: dir}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := []string{"payload"}
		assert.Equal(t, expected, result.Output)
	})

	t.Run("returns an error when the command cannot start", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: filepath.Join(t.TempDir(), "missing")}
		// when
		_, err := Run(t.Context(), cfg)
		// then
		assert.Error(t, err)
	})

	t.Run("stops when the context is done", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "sleep 30"}}
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		// when
		_, err := Run(ctx, cfg)
		// then
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("returns the output collected before the context is done", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "echo building; sleep 30"}}
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		defer cancel()
		// when
		result, err := Run(ctx, cfg)
		// then
		require.ErrorIs(t, err, context.DeadlineExceeded)
		expected := &RunResult{ExitCode: -1, Output: []string{"building"}}
		assert.Equal(t, expected, result)
	})

	t.Run("returns at once when the context is done while a child holds the output", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "sleep 30 & wait"}}
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		start := time.Now()
		// when
		_, err := Run(ctx, cfg)
		// then
		assert.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Less(t, time.Since(start), defaultStopTimeout)
	})

	t.Run("stops the processes the command started when it stops the command", func(t *testing.T) {
		// given
		cfg := RunConfig{
			Path:           "sh",
			Args:           []string{"-c", "sleep 30 & echo $!; wait"},
			MaxOutputBytes: 1,
		}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		require.Len(t, result.Output, 1)
		pid, err := strconv.Atoi(result.Output[0])
		require.NoError(t, err)
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
		assert.Eventually(t, func() bool {
			return syscall.Kill(pid, 0) != nil
		}, 2*time.Second, 10*time.Millisecond)
	})

	t.Run("leaves a background process with its own output running", func(t *testing.T) {
		// given
		const runs = 20
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "sleep 30 >/dev/null 2>&1 & echo $!"}}
		stopped := 0
		// when
		for range runs {
			result, err := Run(t.Context(), cfg)
			require.NoError(t, err)
			require.Len(t, result.Output, 1)
			pid, err := strconv.Atoi(result.Output[0])
			require.NoError(t, err)
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			time.Sleep(10 * time.Millisecond)

			if syscall.Kill(pid, 0) != nil {
				stopped++
			}
		}
		// then
		assert.Zero(t, stopped)
	})

	t.Run("returns soon after the command exits while a background process holds the output", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "sleep 30 & echo $!; exit 3"}}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		// when
		result, err := Run(ctx, cfg)
		// then
		require.NoError(t, err)
		require.Len(t, result.Output, 1)
		pid, err := strconv.Atoi(result.Output[0])
		require.NoError(t, err)
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
		assert.Equal(t, 3, result.ExitCode)
		assert.NoError(t, syscall.Kill(pid, 0))
	})

	t.Run("returns the exit status of a command that closes its output before it exits", func(t *testing.T) {
		// given
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "exec >&- 2>&-; sleep 0.2; exit 3"}}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := 3
		assert.Equal(t, expected, result.ExitCode)
	})

	t.Run("runs the command with only the given environment", func(t *testing.T) {
		// given
		t.Setenv("ANTHROPIC_API_KEY", "sk-secret")
		cfg := RunConfig{
			Path: "sh",
			Args: []string{"-c", "echo ${ANTHROPIC_API_KEY:-absent}; echo ${MARKER:-absent}"},
			Env:  []string{"MARKER=present"},
		}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := []string{"absent", "present"}
		assert.Equal(t, expected, result.Output)
	})

	t.Run("inherits the parent environment when Env is nil", func(t *testing.T) {
		// given
		t.Setenv("MARKER", "inherited")
		cfg := RunConfig{Path: "sh", Args: []string{"-c", "echo ${MARKER:-absent}"}}
		// when
		result, err := Run(t.Context(), cfg)
		// then
		require.NoError(t, err)
		expected := []string{"inherited"}
		assert.Equal(t, expected, result.Output)
	})
}

func TestRunResultString(t *testing.T) {
	t.Run("renders the exit status and the output", func(t *testing.T) {
		// given
		runResult := RunResult{ExitCode: 3, Output: []string{"one", "two"}}
		// when
		result := runResult.String()
		// then
		expected := "exit status: 3\n<output>\none\ntwo\n</output>"
		assert.Equal(t, expected, result)
	})

	t.Run("marks output that was cut", func(t *testing.T) {
		// given
		runResult := RunResult{Output: []string{"one"}, Truncated: true}
		// when
		result := runResult.String()
		// then
		expected := "exit status: 0\n<output truncated=\"true\">\none\n</output>"
		assert.Equal(t, expected, result)
	})
}
