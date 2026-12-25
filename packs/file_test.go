package packs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/tools"
	"github.com/jjmrocha/go-algo/fn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileToolsInstructions(t *testing.T) {
	t.Run("returns the file doctrine naming the confined folder", func(t *testing.T) {
		// given
		folder := t.TempDir()
		toolBox := tools.NewToolBox()
		pack, err := FileTools(toolBox, FileConfig{Path: folder})
		require.NoError(t, err)
		t.Cleanup(func() { _ = pack.Close() })
		// when
		result := pack.Instructions()
		// then
		assert.Equal(t, "file", result.Name)
		assert.Contains(t, result.Text, folder)
	})

	t.Run("still names the confined folder after Close", func(t *testing.T) {
		// given
		folder := t.TempDir()
		toolBox := tools.NewToolBox()
		pack, err := FileTools(toolBox, FileConfig{Path: folder})
		require.NoError(t, err)
		require.NoError(t, pack.Close())
		// when
		result := pack.Instructions()
		// then
		assert.Equal(t, "file", result.Name)
		assert.Contains(t, result.Text, folder)
	})

	t.Run("covers editing and deleting when not read-only", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := FileTools(toolBox, FileConfig{Path: t.TempDir()})
		require.NoError(t, err)
		t.Cleanup(func() { _ = pack.Close() })
		// when
		result := pack.Instructions()
		// then
		assert.Contains(t, result.Text, "file_edit")
		assert.Contains(t, result.Text, "delete")
	})

	t.Run("leaves out editing and deleting when read-only", func(t *testing.T) {
		// given
		folder := t.TempDir()
		toolBox := tools.NewToolBox()
		pack, err := FileTools(toolBox, FileConfig{Path: folder, ReadOnly: true})
		require.NoError(t, err)
		t.Cleanup(func() { _ = pack.Close() })
		// when
		result := pack.Instructions()
		// then
		assert.Contains(t, result.Text, folder)
		assert.Contains(t, result.Text, "file_search")
		assert.NotContains(t, result.Text, "file_edit")
		assert.NotContains(t, result.Text, "delete")
	})

	t.Run("labels the instructions with the prefix", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := FileTools(toolBox, FileConfig{Path: t.TempDir(), ToolPrefix: "kb"})
		require.NoError(t, err)
		t.Cleanup(func() { _ = pack.Close() })
		// when
		result := pack.Instructions()
		// then
		assert.Equal(t, "kb", result.Name)
	})

	t.Run("names the tools by the prefix", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := FileTools(toolBox, FileConfig{Path: t.TempDir(), ToolPrefix: "kb"})
		require.NoError(t, err)
		t.Cleanup(func() { _ = pack.Close() })
		// when
		result := pack.Instructions()
		// then
		assert.Contains(t, result.Text, "kb_search")
		assert.Contains(t, result.Text, "kb_edit")
		assert.NotContains(t, result.Text, "file_")
	})
}

func rootWith(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for name, content := range files {
		full := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o700))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}

	return dir
}

func runFileTool(t *testing.T, root string, name string, args map[string]any) (string, error) {
	t.Helper()

	return executeFileTool(t, fileToolBox(t, root), name, args)
}

func fileToolBox(t *testing.T, root string) *tools.ToolBox {
	t.Helper()

	toolBox := tools.NewToolBox()

	pack, err := FileTools(toolBox, FileConfig{Path: root})
	require.NoError(t, err)
	t.Cleanup(func() { _ = pack.Close() })

	return toolBox
}

func executeFileTool(t *testing.T, toolBox *tools.ToolBox, name string, args map[string]any) (string, error) {
	t.Helper()

	call := llm.ToolCall{ID: "call-1", Name: defaultToolPrefix + "_" + name, Arguments: args}

	message, err := toolBox.Execute(t.Context(), call)
	if err != nil {
		return "", err
	}

	return message.Content, nil
}

func TestFileTools(t *testing.T) {
	t.Run("registers the file tools", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		// when
		pack, err := FileTools(toolBox, FileConfig{Path: t.TempDir()})
		require.NoError(t, err)

		defer func() { _ = pack.Close() }()
		// then
		var names []string
		for _, tool := range toolBox.Tools() {
			names = append(names, tool.Name)
		}

		expected := []string{
			"file_delete", "file_edit", "file_list", "file_read",
			"file_search", "file_workdir", "file_write",
		}
		assert.Equal(t, expected, names)
	})

	t.Run("registers only the read tools when read-only", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		// when
		pack, err := FileTools(toolBox, FileConfig{Path: t.TempDir(), ReadOnly: true})
		require.NoError(t, err)

		defer func() { _ = pack.Close() }()
		// then
		expected := []string{"file_list", "file_read", "file_search", "file_workdir"}
		result := fn.Map(toolBox.Tools(), func(tool llm.Tool) string { return tool.Name })
		assert.Equal(t, expected, result)
	})

	t.Run("removes the read tools on close when read-only", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := FileTools(toolBox, FileConfig{Path: t.TempDir(), ReadOnly: true})
		require.NoError(t, err)
		// when
		err = pack.Close()
		// then
		require.NoError(t, err)
		assert.Empty(t, toolBox.Tools())
	})

	t.Run("removes the tools on close", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		pack, err := FileTools(toolBox, FileConfig{Path: t.TempDir()})
		require.NoError(t, err)
		// when
		err = pack.Close()
		// then
		require.NoError(t, err)
		assert.Empty(t, toolBox.Tools())
	})

	t.Run("leaves a newer pack's tools in place on a second close", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		oldPack, err := FileTools(toolBox, FileConfig{Path: t.TempDir()})
		require.NoError(t, err)
		require.NoError(t, oldPack.Close())
		newPack, err := FileTools(toolBox, FileConfig{Path: t.TempDir()})
		require.NoError(t, err)
		defer func() { _ = newPack.Close() }()
		// when
		err = oldPack.Close()
		// then
		require.NoError(t, err)
		expected := []string{
			"file_delete", "file_edit", "file_list", "file_read",
			"file_search", "file_workdir", "file_write",
		}
		result := fn.Map(toolBox.Tools(), func(tool llm.Tool) string { return tool.Name })
		assert.ElementsMatch(t, expected, result)
	})

	t.Run("rejects a root it cannot open", func(t *testing.T) {
		// given
		root := filepath.Join(t.TempDir(), "missing")
		toolBox := tools.NewToolBox()
		// when
		pack, err := FileTools(toolBox, FileConfig{Path: root})
		// then
		require.Error(t, err)
		assert.Nil(t, pack)
		assert.Empty(t, toolBox.Tools())
	})

	t.Run("registers the tools under the given prefix", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		// when
		pack, err := FileTools(toolBox, FileConfig{Path: t.TempDir(), ToolPrefix: "kb"})
		require.NoError(t, err)

		defer func() { _ = pack.Close() }()
		// then
		expected := []string{
			"kb_delete", "kb_edit", "kb_list", "kb_read",
			"kb_search", "kb_workdir", "kb_write",
		}
		result := fn.Map(toolBox.Tools(), func(tool llm.Tool) string { return tool.Name })
		assert.Equal(t, expected, result)
	})

	t.Run("runs a tool registered under the given prefix", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "one\n"})
		toolBox := tools.NewToolBox()
		pack, err := FileTools(toolBox, FileConfig{Path: root, ToolPrefix: "kb"})
		require.NoError(t, err)

		defer func() { _ = pack.Close() }()

		call := llm.ToolCall{ID: "call-1", Name: "kb_read", Arguments: map[string]any{"path": "notes.md"}}
		// when
		result, err := toolBox.Execute(t.Context(), call)
		// then
		require.NoError(t, err)
		expected := "<file lines=\"1-1 of 1\">\none\n</file>"
		assert.Equal(t, expected, result.Content)
	})

	t.Run("rejects a prefix that makes an invalid tool name", func(t *testing.T) {
		// given
		toolBox := tools.NewToolBox()
		// when
		pack, err := FileTools(toolBox, FileConfig{Path: t.TempDir(), ToolPrefix: "k b"})
		// then
		require.ErrorIs(t, err, tools.ErrInvalidToolName)
		assert.Nil(t, pack)
		assert.Empty(t, toolBox.Tools())
	})
}

func TestFileWorkdirTool(t *testing.T) {
	t.Run("returns the absolute path of the folder the tools are confined to", func(t *testing.T) {
		// given
		root := rootWith(t, nil)
		// when
		result, err := runFileTool(t, root, workdirToolName, map[string]any{})
		// then
		require.NoError(t, err)
		assert.Equal(t, root, result)
	})

	t.Run("returns an absolute path for a pack rooted at a relative one", func(t *testing.T) {
		// given
		root := rootWith(t, nil)
		t.Chdir(root)
		// when
		result, err := runFileTool(t, ".", workdirToolName, map[string]any{})
		// then
		require.NoError(t, err)
		assert.True(t, filepath.IsAbs(result))

		wanted, err := os.Stat(root)
		require.NoError(t, err)

		got, err := os.Stat(result)
		require.NoError(t, err)
		assert.True(t, os.SameFile(wanted, got))
	})
}

func TestFileReadTool(t *testing.T) {
	t.Run("returns the file with the range it read", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "one\ntwo\nthree\n"})
		// when
		result, err := runFileTool(t, root, readToolName, map[string]any{"path": "notes.md"})
		// then
		require.NoError(t, err)
		expected := "<file lines=\"1-3 of 3\">\none\ntwo\nthree\n</file>"
		assert.Equal(t, expected, result)
	})

	t.Run("reads a file in a subfolder", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"reports/q1.md": "payload\n"})
		// when
		result, err := runFileTool(t, root, readToolName, map[string]any{"path": "reports/q1.md"})
		// then
		require.NoError(t, err)
		expected := "<file lines=\"1-1 of 1\">\npayload\n</file>"
		assert.Equal(t, expected, result)
	})

	t.Run("reads the page the call asks for", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "one\ntwo\nthree\nfour\nfive\n"})
		args := map[string]any{"path": "notes.md", "offset": float64(2), "limit": float64(2)}
		// when
		result, err := runFileTool(t, root, readToolName, args)
		// then
		require.NoError(t, err)
		expected := "<file lines=\"2-3 of 5\">\ntwo\nthree\n</file>"
		assert.Equal(t, expected, result)
	})

	t.Run("reads a page before a line too long to read", func(t *testing.T) {
		// given
		long := strings.Repeat("x", 2*maxFileReadBytes)
		root := rootWith(t, map[string]string{"log.txt": "one\ntwo\nthree\n" + long})
		args := map[string]any{"path": "log.txt", "limit": float64(2)}
		// when
		result, err := runFileTool(t, root, readToolName, args)
		// then
		require.NoError(t, err)
		expected := "<file lines=\"1-2 of 4\">\none\ntwo\n</file>"
		assert.Equal(t, expected, result)
	})

	t.Run("stops at the byte cap", func(t *testing.T) {
		// given
		line := strings.Repeat("x", 999) + "\n"
		root := rootWith(t, map[string]string{"big.txt": strings.Repeat(line, 2000)})
		args := map[string]any{"path": "big.txt", "limit": float64(2000)}
		// when
		result, err := runFileTool(t, root, readToolName, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, ` of 2000">`)
		assert.NotContains(t, result, `"1-2000 of 2000"`)
		assert.Less(t, len(result), maxFileReadBytes+1024)
	})

	t.Run("rejects a call it cannot read", func(t *testing.T) {
		testCases := []struct {
			name     string
			args     map[string]any
			expected error
		}{
			{
				name:     "without a path",
				args:     map[string]any{},
				expected: tools.ErrFieldNotFound,
			},
			{
				name:     "with an offset below one",
				args:     map[string]any{"path": "notes.md", "offset": float64(0)},
				expected: ErrInvalidRange,
			},
			{
				name:     "with a limit below one",
				args:     map[string]any{"path": "notes.md", "limit": float64(0)},
				expected: ErrInvalidRange,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// given
				root := rootWith(t, map[string]string{"notes.md": "one\n"})
				// when
				_, err := runFileTool(t, root, readToolName, tc.args)
				// then
				assert.ErrorIs(t, err, tc.expected)
			})
		}
	})

	t.Run("fails on a file it cannot reach", func(t *testing.T) {
		testCases := []struct {
			name string
			path string
		}{
			{name: "outside the root", path: "../outside.txt"},
			{name: "absolute", path: "/etc/hosts"},
			{name: "missing", path: "missing.md"},
			{name: "a folder", path: "reports"},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// given
				root := rootWith(t, map[string]string{"reports/q1.md": "payload\n"})
				// when
				_, err := runFileTool(t, root, readToolName, map[string]any{"path": tc.path})
				// then
				require.Error(t, err)
			})
		}
	})
}

func TestFileWriteTool(t *testing.T) {
	t.Run("writes a new file", func(t *testing.T) {
		// given
		root := rootWith(t, nil)
		args := map[string]any{"path": "notes.md", "content": "one\ntwo\n"}
		// when
		result, err := runFileTool(t, root, writeToolName, args)
		// then
		require.NoError(t, err)
		assert.Equal(t, "wrote 8 bytes to notes.md - "+filepath.Join(root, "notes.md"), result)
		written, err := os.ReadFile(filepath.Join(root, "notes.md"))
		require.NoError(t, err)
		assert.Equal(t, "one\ntwo\n", string(written))
	})

	t.Run("overwrites an existing file", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "old content\n"})
		args := map[string]any{"path": "notes.md", "content": "new\n"}
		// when
		_, err := runFileTool(t, root, writeToolName, args)
		// then
		require.NoError(t, err)
		written, err := os.ReadFile(filepath.Join(root, "notes.md"))
		require.NoError(t, err)
		assert.Equal(t, "new\n", string(written))
	})

	t.Run("creates the folders the path needs", func(t *testing.T) {
		// given
		root := rootWith(t, nil)
		args := map[string]any{"path": "reports/2026/q1.md", "content": "payload\n"}
		// when
		result, err := runFileTool(t, root, writeToolName, args)
		// then
		require.NoError(t, err)
		assert.Equal(t, "wrote 8 bytes to reports/2026/q1.md - "+filepath.Join(root, "reports/2026/q1.md"), result)
		written, err := os.ReadFile(filepath.Join(root, "reports/2026/q1.md"))
		require.NoError(t, err)
		assert.Equal(t, "payload\n", string(written))
	})

	t.Run("rejects a call it cannot write", func(t *testing.T) {
		testCases := []struct {
			name     string
			args     map[string]any
			expected error
		}{
			{
				name:     "without a path",
				args:     map[string]any{"content": "payload"},
				expected: tools.ErrFieldNotFound,
			},
			{
				name:     "without content",
				args:     map[string]any{"path": "notes.md"},
				expected: tools.ErrFieldNotFound,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// given
				root := rootWith(t, nil)
				// when
				_, err := runFileTool(t, root, writeToolName, tc.args)
				// then
				assert.ErrorIs(t, err, tc.expected)
			})
		}
	})

	t.Run("fails on a path it cannot reach", func(t *testing.T) {
		testCases := []struct {
			name string
			path string
		}{
			{name: "outside the root", path: "../outside.txt"},
			{name: "absolute", path: "/tmp/outside.txt"},
			{name: "a folder", path: "reports"},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// given
				root := rootWith(t, map[string]string{"reports/q1.md": "payload\n"})
				args := map[string]any{"path": tc.path, "content": "payload"}
				// when
				_, err := runFileTool(t, root, writeToolName, args)
				// then
				require.Error(t, err)
			})
		}
	})

	t.Run("never shows a half-written file to a read or a search", func(t *testing.T) {
		testCases := []struct {
			name string
			tool string
			args map[string]any
		}{
			{name: "read", tool: readToolName, args: map[string]any{"path": "notes.md"}},
			{name: "search", tool: searchToolName, args: map[string]any{patternArg: "last line"}},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// given
				const rounds = 200

				content := strings.Repeat("a line of notes\n", 1000) + "last line\n"
				toolBox := fileToolBox(t, rootWith(t, map[string]string{"notes.md": content}))
				expected, err := executeFileTool(t, toolBox, tc.tool, tc.args)
				require.NoError(t, err)

				halfWritten := 0

				var wg sync.WaitGroup
				// when
				wg.Go(func() {
					for range rounds {
						_, err := executeFileTool(t, toolBox, writeToolName, map[string]any{"path": "notes.md", "content": content})
						assert.NoError(t, err)
					}
				})
				wg.Go(func() {
					for range rounds {
						result, err := executeFileTool(t, toolBox, tc.tool, tc.args)
						assert.NoError(t, err)

						if result != expected {
							halfWritten++
						}
					}
				})
				wg.Wait()
				// then
				assert.Zero(t, halfWritten)
			})
		}
	})
}

func TestFileEditTool(t *testing.T) {
	t.Run("replaces the text it was given", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "one\ntwo\nthree\n"})
		args := map[string]any{"path": "notes.md", "old_string": "two", "new_string": "four"}
		// when
		result, err := runFileTool(t, root, editToolName, args)
		// then
		require.NoError(t, err)
		assert.Equal(t, "edited notes.md", result)
		written, err := os.ReadFile(filepath.Join(root, "notes.md"))
		require.NoError(t, err)
		assert.Equal(t, "one\nfour\nthree\n", string(written))
	})

	t.Run("removes the text when the replacement is empty", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "one\ntwo\n"})
		args := map[string]any{"path": "notes.md", "old_string": "two\n", "new_string": ""}
		// when
		_, err := runFileTool(t, root, editToolName, args)
		// then
		require.NoError(t, err)
		written, err := os.ReadFile(filepath.Join(root, "notes.md"))
		require.NoError(t, err)
		assert.Equal(t, "one\n", string(written))
	})

	t.Run("leaves the file alone when it cannot place the edit", func(t *testing.T) {
		testCases := []struct {
			name     string
			old      string
			expected error
		}{
			{name: "no match", old: "missing", expected: ErrNoMatch},
			{name: "several matches", old: "one", expected: ErrManyMatches},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// given
				content := "one\ntwo\none\n"
				root := rootWith(t, map[string]string{"notes.md": content})
				args := map[string]any{"path": "notes.md", "old_string": tc.old, "new_string": "four"}
				// when
				_, err := runFileTool(t, root, editToolName, args)
				// then
				assert.ErrorIs(t, err, tc.expected)
				written, readErr := os.ReadFile(filepath.Join(root, "notes.md"))
				require.NoError(t, readErr)
				assert.Equal(t, content, string(written))
			})
		}
	})

	t.Run("rejects a call it cannot edit", func(t *testing.T) {
		testCases := []struct {
			name     string
			args     map[string]any
			expected error
		}{
			{
				name:     "without a path",
				args:     map[string]any{"old_string": "one", "new_string": "two"},
				expected: tools.ErrFieldNotFound,
			},
			{
				name:     "without the text to replace",
				args:     map[string]any{"path": "notes.md", "new_string": "two"},
				expected: tools.ErrFieldNotFound,
			},
			{
				name:     "without the replacement",
				args:     map[string]any{"path": "notes.md", "old_string": "one"},
				expected: tools.ErrFieldNotFound,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// given
				root := rootWith(t, map[string]string{"notes.md": "one\n"})
				// when
				_, err := runFileTool(t, root, editToolName, tc.args)
				// then
				assert.ErrorIs(t, err, tc.expected)
			})
		}
	})

	t.Run("fails on a file it cannot reach", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "one\n"})
		args := map[string]any{"path": "../outside.txt", "old_string": "one", "new_string": "two"}
		// when
		_, err := runFileTool(t, root, editToolName, args)
		// then
		require.Error(t, err)
	})

	t.Run("keeps every edit of one file when they run at the same time", func(t *testing.T) {
		// given
		const edits = 50

		var before, expected strings.Builder

		for i := range edits {
			fmt.Fprintf(&before, "task %02d: open\n", i)
			fmt.Fprintf(&expected, "task %02d: done\n", i)
		}

		root := rootWith(t, map[string]string{"tasks.md": before.String()})
		toolBox := fileToolBox(t, root)

		var wg sync.WaitGroup
		// when
		for i := range edits {
			wg.Go(func() {
				task := fmt.Sprintf("task %02d: ", i)
				args := map[string]any{"path": "tasks.md", "old_string": task + "open", "new_string": task + "done"}
				_, err := executeFileTool(t, toolBox, editToolName, args)
				assert.NoError(t, err)
			})
		}

		wg.Wait()
		// then
		result, err := os.ReadFile(filepath.Join(root, "tasks.md"))
		require.NoError(t, err)
		assert.Equal(t, expected.String(), string(result))
	})
}

func TestFileListTool(t *testing.T) {
	t.Run("lists the root by default", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "one\ntwo\n", "reports/q1.md": "payload\n"})
		// when
		result, err := runFileTool(t, root, listToolName, map[string]any{})
		// then
		require.NoError(t, err)
		expected := "<dir path=\".\">\n" +
			"<file name=\"notes.md\" size=\"8\" path=\"" + filepath.Join(root, "notes.md") + "\"/>\n" +
			"<dir name=\"reports\" path=\"" + filepath.Join(root, "reports") + "\"/>\n" +
			"</dir>"
		assert.Equal(t, expected, result)
	})

	t.Run("escapes a quote in a file name", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{`a".md`: "one\n"})
		// when
		result, err := runFileTool(t, root, listToolName, map[string]any{})
		// then
		require.NoError(t, err)
		expected := "<dir path=\".\">\n" +
			`<file name="a\".md" size="4" path="` + strings.ReplaceAll(filepath.Join(root, `a".md`), `"`, `\"`) + "\"/>\n" +
			"</dir>"
		assert.Equal(t, expected, result)
	})

	t.Run("lists the folder the call asks for", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"reports/q1.md": "payload\n"})
		// when
		result, err := runFileTool(t, root, listToolName, map[string]any{"path": "reports"})
		// then
		require.NoError(t, err)
		expected := "<dir path=\"reports\">\n" +
			"<file name=\"q1.md\" size=\"8\" path=\"" + filepath.Join(root, "reports/q1.md") + "\"/>\n" +
			"</dir>"
		assert.Equal(t, expected, result)
	})

	t.Run("lists a folder named with a trailing slash or a leading dot", func(t *testing.T) {
		testCases := []string{"reports/", "./reports"}

		for _, path := range testCases {
			t.Run(path, func(t *testing.T) {
				// given
				root := rootWith(t, map[string]string{"reports/q1.md": "payload\n"})
				// when
				result, err := runFileTool(t, root, listToolName, map[string]any{"path": path})
				// then
				require.NoError(t, err)
				expected := "<dir path=\"" + path + "\">\n" +
					"<file name=\"q1.md\" size=\"8\" path=\"" + filepath.Join(root, "reports/q1.md") + "\"/>\n" +
					"</dir>"
				assert.Equal(t, expected, result)
			})
		}
	})

	t.Run("lists an empty folder", func(t *testing.T) {
		// given
		root := rootWith(t, nil)
		// when
		result, err := runFileTool(t, root, listToolName, map[string]any{})
		// then
		require.NoError(t, err)
		expected := "<dir path=\".\">\n</dir>"
		assert.Equal(t, expected, result)
	})

	t.Run("fails on a folder it cannot reach", func(t *testing.T) {
		testCases := []struct {
			name string
			path string
		}{
			{name: "outside the root", path: "../"},
			{name: "absolute", path: "/etc"},
			{name: "missing", path: "missing"},
			{name: "a file", path: "notes.md"},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// given
				root := rootWith(t, map[string]string{"notes.md": "one\n"})
				// when
				_, err := runFileTool(t, root, listToolName, map[string]any{"path": tc.path})
				// then
				require.Error(t, err)
			})
		}
	})
}

func TestFileSearchTool(t *testing.T) {
	t.Run("returns the matching lines with a path relative to the root", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes/q3.md": "alpha\nbeta\n"})
		args := map[string]any{patternArg: "beta"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		expected := "<search matches=\"1\" files=\"1\">\n" +
			"<match path=\"notes/q3.md\" line=\"2\">beta</match>\n" +
			"</search>"
		assert.Equal(t, expected, result)
	})

	t.Run("names the file on every match it holds", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes/q3.md": "beta\nalpha\nbeta\n"})
		args := map[string]any{patternArg: "beta"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		expected := "<search matches=\"2\" files=\"1\">\n" +
			"<match path=\"notes/q3.md\" line=\"1\">beta</match>\n" +
			"<match path=\"notes/q3.md\" line=\"3\">beta</match>\n" +
			"</search>"
		assert.Equal(t, expected, result)
	})

	t.Run("marks a match cut short", func(t *testing.T) {
		// given
		long := "beta " + strings.Repeat("x", maxMatchTextBytes)
		root := rootWith(t, map[string]string{"notes.md": long + "\n"})
		args := map[string]any{patternArg: "beta"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		expected := "<match path=\"notes.md\" line=\"1\" truncated=\"true\">" + long[:maxMatchTextBytes] + "</match>"
		assert.Contains(t, result, expected)
	})

	t.Run("returns an empty result when nothing matches", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "alpha\n"})
		args := map[string]any{patternArg: "beta"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		expected := "<search matches=\"0\" files=\"0\">\n</search>"
		assert.Equal(t, expected, result)
	})

	t.Run("counts the files the matches came from", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"a.md": "beta\nbeta\n", "b.md": "beta\n"})
		args := map[string]any{patternArg: "beta"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, "<search matches=\"3\" files=\"2\">")
	})

	t.Run("searches below the root by default", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"deep/down/low.md": "beta\n"})
		args := map[string]any{patternArg: "beta"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, "path=\"deep/down/low.md\"")
	})

	t.Run("searches one folder when recursive is false", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"top.md": "beta\n", "deep/low.md": "beta\n"})
		args := map[string]any{patternArg: "beta", recursiveArg: false}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, "path=\"top.md\"")
		assert.NotContains(t, result, "deep/low.md")
	})

	t.Run("searches the folder named by path", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"in/hit.md": "beta\n", "out/miss.md": "beta\n"})
		args := map[string]any{patternArg: "beta", pathArg: "in"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, "path=\"in/hit.md\"")
		assert.NotContains(t, result, "miss.md")
	})

	t.Run("searches only the files the glob names", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "beta\n", "data.csv": "beta\n"})
		args := map[string]any{patternArg: "beta", globArg: "*.md"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, "path=\"notes.md\"")
		assert.NotContains(t, result, "data.csv")
	})

	t.Run("marks a result cut short by limit", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "beta\nbeta\nbeta\n"})
		args := map[string]any{patternArg: "beta", limitArg: 2}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, "<search matches=\"2\" files=\"1\" truncated=\"true\">")
	})

	t.Run("counts the files it could not read, but not the binary ones", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{
			"bundle.js": "beta\n" + strings.Repeat("x", 2*1024*1024),
			"image.png": "beta\x00",
		})
		args := map[string]any{patternArg: "beta"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		expected := "<search matches=\"0\" files=\"0\" skipped=\"1\">\n</search>"
		assert.Equal(t, expected, result)
	})

	t.Run("does not mention skipped files when it read every one", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "beta\n"})
		args := map[string]any{patternArg: "beta"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		assert.NotContains(t, result, "skipped")
	})

	t.Run("does not mark a result that fits the limit exactly", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "beta\nbeta\n"})
		args := map[string]any{patternArg: "beta", limitArg: 2}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		assert.NotContains(t, result, "truncated")
	})

	t.Run("honours an inline case-insensitive flag", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "BETA\n"})
		args := map[string]any{patternArg: "(?i)beta"}
		// when
		result, err := runFileTool(t, root, searchToolName, args)
		// then
		require.NoError(t, err)
		assert.Contains(t, result, "<match path=\"notes.md\" line=\"1\">BETA</match>")
	})

	t.Run("rejects a pattern that does not compile", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "beta\n"})
		args := map[string]any{patternArg: "beta("}
		// when
		_, err := runFileTool(t, root, searchToolName, args)
		// then
		assert.ErrorIs(t, err, ErrInvalidPattern)
	})

	t.Run("rejects a glob that does not compile", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "beta\n"})
		args := map[string]any{patternArg: "beta", globArg: "["}
		// when
		_, err := runFileTool(t, root, searchToolName, args)
		// then
		assert.ErrorIs(t, err, ErrInvalidPattern)
	})

	t.Run("rejects a glob that fails only against a file name", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"xy.md": "beta\n"})
		args := map[string]any{patternArg: "beta", globArg: "x*[z"}
		// when
		_, err := runFileTool(t, root, searchToolName, args)
		// then
		assert.ErrorIs(t, err, ErrInvalidPattern)
	})

	t.Run("rejects a limit below one", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "beta\n"})
		args := map[string]any{patternArg: "beta", limitArg: 0}
		// when
		_, err := runFileTool(t, root, searchToolName, args)
		// then
		assert.ErrorIs(t, err, ErrInvalidRange)
	})

	t.Run("refuses a path that leaves the root", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "beta\n"})
		args := map[string]any{patternArg: "beta", pathArg: "../"}
		// when
		_, err := runFileTool(t, root, searchToolName, args)
		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "searching")
	})

	t.Run("returns an error when the folder does not exist", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "beta\n"})
		args := map[string]any{patternArg: "beta", pathArg: "missing"}
		// when
		_, err := runFileTool(t, root, searchToolName, args)
		// then
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestFileDeleteTool(t *testing.T) {
	t.Run("deletes a file", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"notes.md": "one\n"})
		// when
		result, err := runFileTool(t, root, deleteToolName, map[string]any{"path": "notes.md"})
		// then
		require.NoError(t, err)
		assert.Equal(t, "deleted notes.md", result)
		assert.NoFileExists(t, filepath.Join(root, "notes.md"))
	})

	t.Run("deletes an empty folder", func(t *testing.T) {
		// given
		root := rootWith(t, nil)
		require.NoError(t, os.Mkdir(filepath.Join(root, "reports"), 0o700))
		// when
		_, err := runFileTool(t, root, deleteToolName, map[string]any{"path": "reports"})
		// then
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(root, "reports"))
	})

	t.Run("keeps a folder that still holds something", func(t *testing.T) {
		// given
		root := rootWith(t, map[string]string{"reports/q1.md": "payload\n"})
		// when
		_, err := runFileTool(t, root, deleteToolName, map[string]any{"path": "reports"})
		// then
		require.Error(t, err)
		assert.FileExists(t, filepath.Join(root, "reports/q1.md"))
	})

	t.Run("rejects a call without a path", func(t *testing.T) {
		// given
		root := rootWith(t, nil)
		// when
		_, err := runFileTool(t, root, deleteToolName, map[string]any{})
		// then
		assert.ErrorIs(t, err, tools.ErrFieldNotFound)
	})

	t.Run("fails on a path it cannot reach", func(t *testing.T) {
		testCases := []struct {
			name string
			path string
		}{
			{name: "outside the root", path: "../outside.txt"},
			{name: "absolute", path: "/etc/hosts"},
			{name: "missing", path: "missing.md"},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				// given
				root := rootWith(t, map[string]string{"notes.md": "one\n"})
				// when
				_, err := runFileTool(t, root, deleteToolName, map[string]any{"path": tc.path})
				// then
				require.Error(t, err)
			})
		}
	})
}
