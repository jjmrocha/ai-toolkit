package skills

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jjmrocha/ai-toolkit/internal/command"
	ictx "github.com/jjmrocha/ai-toolkit/internal/context"
	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/tools"
)

const (
	loadToolName        = "skill_load"
	loadFileToolName    = "skill_load_file"
	executeFileToolName = "skill_execute_file"
	skillNameArg        = "skill_name"
	pathArg             = "path"
	argsArg             = "args"
	maxOutputBytes      = 1024 * 1024
)

const defaultExecuteTimeout = 2 * time.Minute

// RegisterTools adds three tools to tb: "skill_load", "skill_load_file" and
// "skill_execute_file", which load a skill's instructions, read the files it
// ships, and run them. The names are reserved: a tool already registered under
// one of them is replaced. It adds nothing when the collection is empty.
// [Collection.UnregisterTools] removes them.
func (c *Collection) RegisterTools(tb *tools.ToolBox) {
	if len(c.Skills()) == 0 {
		return
	}

	loadTool := llm.Tool{
		Name: loadToolName,
		Description: "Load a specialized skill when the task at hand matches one of the available skills. " +
			"The output carries the skill's instructions and the list of files that skill ships.",
		Schema: tools.NewObjectBuilder().
			String(skillNameArg, "The name of the skill from the available skills list", true).
			Build(),
	}
	_ = tb.Add(loadTool, c.loadSkill)

	loadFileTool := llm.Tool{
		Name: loadFileToolName,
		Description: "Read one of the files a skill ships, using a path from the file list returned by " +
			loadToolName + ".",
		Schema: tools.NewObjectBuilder().
			String(skillNameArg, "The name of the skill the file belongs to", true).
			String(pathArg, "A path from the skill's file list", true).
			Build(),
	}
	_ = tb.Add(loadFileTool, c.loadSkillFile)

	executeFileTool := llm.Tool{
		Name: executeFileToolName,
		Description: "Execute one of the files a skill ships, using a path from the file list returned by " +
			loadToolName + ". The file runs from the skill's own folder; its combined output and exit status " +
			"are returned. A non-zero exit status is a result, not a failure.",
		Schema: tools.NewObjectBuilder().
			String(skillNameArg, "The name of the skill the file belongs to", true).
			String(pathArg, "A path from the skill's file list", true).
			ArrayOfStrings(argsArg, "Arguments passed to the file", false).
			Build(),
	}
	_ = tb.Add(executeFileTool, c.executeSkillFile)
}

// UnregisterTools removes the three tools from tb and nothing else. It does
// nothing if they are not registered.
func (c *Collection) UnregisterTools(tb *tools.ToolBox) {
	tb.Remove(loadToolName)
	tb.Remove(loadFileToolName)
	tb.Remove(executeFileToolName)
}

func (c *Collection) loadSkill(_ context.Context, args map[string]any) (string, error) {
	name, err := tools.NewArguments(args).GetString(skillNameArg)
	if err != nil {
		return "", err
	}

	s, err := c.lookup(name)
	if err != nil {
		return "", err
	}

	lines := []string{
		`<skill name="` + s.name + `">`,
		strings.TrimSpace(s.body),
	}

	if len(s.files) > 0 {
		lines = append(lines, "", "Files available via "+loadFileToolName+":")

		for _, file := range s.files {
			lines = append(lines, "  "+file)
		}
	}

	lines = append(lines, "</skill>")

	return strings.Join(lines, "\n"), nil
}

func (c *Collection) loadSkillFile(_ context.Context, args map[string]any) (string, error) {
	s, path, err := c.requestedFile(tools.NewArguments(args))
	if err != nil {
		return "", err
	}

	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return "", fmt.Errorf("opening folder of skill %q: %w", s.name, hidePath(err))
	}

	defer func() { _ = root.Close() }()

	content, err := fs.ReadFile(root.FS(), path)
	if err != nil {
		return "", fmt.Errorf("reading %q from skill %q: %w", path, s.name, err)
	}

	return string(content), nil
}

func (c *Collection) executeSkillFile(ctx context.Context, args map[string]any) (string, error) {
	arguments := tools.NewArguments(args)

	s, scriptPath, err := c.requestedFile(arguments)
	if err != nil {
		return "", err
	}

	fileArgs, err := arguments.GetOptionalArrayOfStrings(argsArg, nil)
	if err != nil {
		return "", err
	}

	runCtx, cancel := ictx.WithDefaultTimeout(ctx, c.executeTimeout)
	defer cancel()

	result, err := command.Run(runCtx, command.RunConfig{
		Path:           filepath.Join(s.dir, scriptPath),
		Args:           fileArgs,
		Dir:            s.dir,
		MaxOutputBytes: maxOutputBytes,
		Env:            command.InheritedEnv(nil),
	})
	if err != nil {
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			return renderExecuteTimeout(c.executeTimeout), nil
		}

		return "", fmt.Errorf("executing %q from skill %q: %w", scriptPath, s.name, hidePath(err))
	}

	return result.String(), nil
}

func (c *Collection) requestedFile(arguments *tools.Arguments) (skill, string, error) {
	name, err := arguments.GetString(skillNameArg)
	if err != nil {
		return skill{}, "", err
	}

	path, err := arguments.GetString(pathArg)
	if err != nil {
		return skill{}, "", err
	}

	s, err := c.lookup(name)
	if err != nil {
		return skill{}, "", err
	}

	if err = s.checkFile(path); err != nil {
		return skill{}, "", err
	}

	return s, path, nil
}

func hidePath(err error) error {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return pathErr.Err
	}

	return err
}

func (s skill) checkFile(path string) error {
	if slices.Contains(s.files, path) {
		return nil
	}

	return fmt.Errorf("%w: %q in skill %q; files in this skill: %s",
		ErrFileNotFound, path, s.name, strings.Join(s.files, ", "))
}

func renderExecuteTimeout(timeout time.Duration) string {
	return "timed out after " + strconv.FormatInt(timeout.Milliseconds(), 10) + " ms"
}
