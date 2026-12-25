package packs

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"github.com/jjmrocha/ai-toolkit/internal/command"
	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
)

const (
	shellToolName       = "shell_run"
	commandArg          = "command"
	workdirArg          = "workdir"
	timeoutArg          = "timeout_ms"
	shellPath           = "/bin/sh"
	defaultShellTimeout = 2 * time.Minute
	maxShellTimeout     = 10 * time.Minute
	maxShellOutputBytes = 1024 * 1024
)

const shellInstruction = `Reach for this pack for terminal work — building,
testing, linting, git and package managers. Read and change files with the tools
you have for that rather than by printing or rewriting them with a command, and
take each command from the user's instructions or the repository's own Makefile,
README or CI configuration rather than inventing one.`

// ShellConfig holds the choices [ShellTools] runs its commands with.
type ShellConfig struct {
	// Dir is the folder a command runs in when the call names none, and the
	// folder a relative one in the call starts from. The tool's description
	// shows it to the model. Empty means the program's current working
	// directory.
	Dir string
}

type shellPack struct {
	registeredTools
	dir string
}

func (p *shellPack) Instructions() *mcp.Instruction {
	return &mcp.Instruction{
		Name: "shell",
		Text: shellInstruction,
	}
}

// ShellTools registers "shell_run" in m, which runs a command line with
// /bin/sh. No server is started, so [ToolPack.Close] only unregisters. If
// "shell_run" is already in m, ShellTools returns [tools.ErrToolNameTaken].
//
// Commands run with the program's authority: its whole filesystem, its
// environment and any credentials in it. Register it only for a model you would
// trust with a shell.
//
// The call picks the working directory, [ShellConfig.Dir] by default, and a
// timeout of up to ten minutes, two by default. A command that runs past its timeout is stopped and the model is
// told so, with the output so far; that is not an error. A command is stopped once
// its output passes 1 MiB, and the result is marked truncated. The output kept can
// reach 2 MiB.
func ShellTools(m *tools.ToolBox, cfg ShellConfig) (ToolPack, error) {
	tool := llm.Tool{
		Name: shellToolName,
		Description: "Run a command line with /bin/sh and return its combined output and exit status. " +
			"Use it for terminal work such as git, build tools and package managers; prefer the dedicated " +
			"tools for reading, writing and searching files. A non-zero exit status is a result, not a " +
			"failure. The command gets no stdin, so one that reads input sees end of input at once.",
		Schema: tools.NewObjectBuilder().
			String(commandArg, "The command line to run", true).
			String(workdirArg, workdirDescription(cfg.Dir), false).
			Integer(timeoutArg, "Milliseconds to let the command run, from 1 to "+
				strconv.FormatInt(maxShellTimeout.Milliseconds(), 10)+", defaulting to "+
				strconv.FormatInt(defaultShellTimeout.Milliseconds(), 10), false).
			Build(),
	}
	pack := &shellPack{dir: cfg.Dir}
	shellRegistration := registration{tool: tool, handler: pack.runCommand}

	err := pack.register(m, []registration{shellRegistration})
	if err != nil {
		return nil, err
	}

	return pack, nil
}

func workdirDescription(dir string) string {
	if dir == "" {
		return "Directory to run the command in, defaulting to the current one"
	}

	return "Directory to run the command in, defaulting to " + dir + "; a relative one starts from there"
}

func (p *shellPack) runCommand(ctx context.Context, args map[string]any) (string, error) {
	arguments := tools.NewArguments(args)

	commandLine, err := arguments.GetString(commandArg)
	if err != nil {
		return "", err
	}

	dir, err := arguments.GetOptionalString(workdirArg, "")
	if err != nil {
		return "", err
	}

	timeout, err := shellTimeout(arguments)
	if err != nil {
		return "", err
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	result, err := command.Run(runCtx, command.RunConfig{
		Path:           shellPath,
		Args:           []string{"-c", commandLine},
		Dir:            p.resolveDir(dir),
		MaxOutputBytes: maxShellOutputBytes,
	})
	if err != nil {
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			return renderShellTimeout(timeout) + "\n" + result.String(), nil
		}

		return "", fmt.Errorf("executing %q: %w", commandLine, err)
	}

	return result.String(), nil
}

func (p *shellPack) resolveDir(dir string) string {
	if p.dir == "" || filepath.IsAbs(dir) {
		return dir
	}

	return filepath.Join(p.dir, dir)
}

func shellTimeout(arguments *tools.Arguments) (time.Duration, error) {
	millis, err := arguments.GetOptionalInt(timeoutArg, int(defaultShellTimeout.Milliseconds()))
	if err != nil {
		return 0, err
	}

	maxMillis := maxShellTimeout.Milliseconds()
	if millis < 1 || int64(millis) > maxMillis {
		return 0, fmt.Errorf("%w: %d ms, expected 1 to %d", ErrInvalidTimeout, millis, maxMillis)
	}

	return time.Duration(millis) * time.Millisecond, nil
}

func renderShellTimeout(timeout time.Duration) string {
	return "timed out after " + strconv.FormatInt(timeout.Milliseconds(), 10) +
		" ms, retry with a larger " + timeoutArg + " if the command needs longer"
}
