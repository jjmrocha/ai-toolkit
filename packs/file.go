package packs

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/jjmrocha/ai-toolkit/internal/search"
	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/mcp"
	"github.com/jjmrocha/ai-toolkit/tools"
)

const (
	defaultToolPrefix   = "file"
	readToolName        = "read"
	writeToolName       = "write"
	editToolName        = "edit"
	listToolName        = "list"
	searchToolName      = "search"
	deleteToolName      = "delete"
	workdirToolName     = "workdir"
	pathArg             = "path"
	contentArg          = "content"
	oldStringArg        = "old_string"
	newStringArg        = "new_string"
	offsetArg           = "offset"
	limitArg            = "limit"
	patternArg          = "pattern"
	globArg             = "glob"
	recursiveArg        = "recursive"
	defaultReadLines    = 2000
	maxSearchMatches    = 100
	maxMatchTextBytes   = 500
	maxFileReadBytes    = 1024 * 1024
	lineCountChunkBytes = 64 * 1024
)

const fileInstruction = `These tools reach only the folder %s and nothing
outside it; name every file relative to that folder and never absolute. Find
which file says something with %s rather than reading the folder
through, and when a search ends exactly on its limit it reported the whole
answer.`

const fileWriteInstruction = `%s changes one chosen place: include enough
of the surroundings to make the target text unambiguous. Never delete work you
did not make, and never discard a whole folder's content behind a single call.`

// FileConfig holds the choices [FileTools] opens its folder with.
type FileConfig struct {
	// Path is the folder the tools work in. A relative path is resolved against
	// the current working directory, and empty means that directory itself.
	Path string
	// ReadOnly registers only "file_read", "file_list", "file_search" and
	// "file_workdir". With [FileConfig.ToolPrefix] set, the names follow it.
	ReadOnly bool
	// ToolPrefix is the part before the underscore in every tool name: "kb"
	// registers "kb_read", "kb_write" and so on. Empty means "file".
	// [ToolPack.Instructions] uses the same names and is labeled with the prefix.
	ToolPrefix string
}

type filePack struct {
	registeredTools
	mu       sync.RWMutex
	root     *os.Root
	path     string
	readOnly bool
	prefix   string
}

func (p *filePack) Instructions() *mcp.Instruction {
	text := fmt.Sprintf(fileInstruction, p.path, p.toolName(searchToolName))
	if !p.readOnly {
		text += " " + fmt.Sprintf(fileWriteInstruction, p.toolName(editToolName))
	}

	return &mcp.Instruction{
		Name: p.prefix,
		Text: text,
	}
}

func (p *filePack) Close() error {
	_ = p.registeredTools.Close()

	return p.root.Close()
}

// FileTools registers seven tools in m that work on the files under
// [FileConfig.Path] and nowhere else:
//
//   - "file_read" reads a text file one page of lines at a time
//   - "file_write" writes a whole file
//   - "file_edit" replaces one piece of text in a file
//   - "file_list" lists one folder
//   - "file_search" finds the lines that match a regular expression
//   - "file_delete" removes a file or an empty folder
//   - "file_workdir" returns the folder's absolute path, for naming a file to a
//     tool outside the pack
//
// [FileConfig.ToolPrefix] replaces "file" in these names.
//
// With [FileConfig.ReadOnly], only "file_read", "file_list", "file_search" and
// "file_workdir" are registered, and [ToolPack.Instructions] leaves out editing
// and deleting.
//
// [ToolPack.Close] removes the tools and closes the folder. FileTools returns an
// error, and registers nothing, if the folder cannot be opened, and
// [tools.ErrToolNameTaken] if one of the tool names is already in m.
//
// The confinement is [os.Root]: a path that climbs out, is absolute, or leaves
// through a symbolic link is refused. That is what separates this pack from
// [CodingTools] and [ShellTools]. Inside the folder, the tools have the
// program's authority. The folder's absolute path is not a secret:
// "file_workdir", "file_write", "file_list" and error messages all show it, so
// use a folder whose path is safe to disclose.
//
// "file_edit" writes nothing unless the text appears exactly once. "file_delete"
// refuses a folder that is not empty, so no single call deletes recursively.
// "file_search" returns paths relative to the folder, ready for "file_read",
// skips binary files, and returns at most 100 matches unless the call asks for
// more, marking a result it cut short. It also reports how many files it could not
// read, such as one with a line over 1 MiB.
//
// The tools can run at the same time. Edits of one file are all kept, and
// "file_read" and "file_search" never see a half-written file. This does not
// cover changes made outside the pack, or by another pack on the same folder.
func FileTools(m *tools.ToolBox, cfg FileConfig) (ToolPack, error) {
	absPath, err := filepath.Abs(cfg.Path)
	if err != nil {
		return nil, fmt.Errorf("opening root: %w", err)
	}

	opened, err := os.OpenRoot(absPath)
	if err != nil {
		return nil, fmt.Errorf("opening root: %w", err)
	}

	prefix := cfg.ToolPrefix
	if prefix == "" {
		prefix = defaultToolPrefix
	}

	pack := &filePack{
		root:     opened,
		path:     absPath,
		readOnly: cfg.ReadOnly,
		prefix:   prefix,
	}

	registrations := pack.readRegistrations()
	if !cfg.ReadOnly {
		registrations = append(registrations, pack.writeRegistrations()...)
	}

	if err = pack.register(m, registrations); err != nil {
		_ = opened.Close()
		return nil, err
	}

	return pack, nil
}

func (p *filePack) readRegistrations() []registration {
	return []registration{
		{tool: readFileTool(p.toolName(readToolName)), handler: p.readFile},
		{tool: listDirTool(p.toolName(listToolName)), handler: p.listDir},
		{tool: searchFilesTool(p.toolName(searchToolName)), handler: p.searchFiles},
		{tool: workdirTool(p.toolName(workdirToolName)), handler: p.workdir},
	}
}

func (p *filePack) writeRegistrations() []registration {
	return []registration{
		{tool: writeFileTool(p.toolName(writeToolName)), handler: p.writeFile},
		{tool: editFileTool(p.toolName(editToolName)), handler: p.editFile},
		{tool: deleteFileTool(p.toolName(deleteToolName)), handler: p.deleteFile},
	}
}

func (p *filePack) toolName(name string) string {
	return p.prefix + "_" + name
}

func readFileTool(name string) llm.Tool {
	return llm.Tool{
		Name: name,
		Description: "Read a text file, one page at a time. The result carries the lines returned and how " +
			"many the file holds, so a file longer than one page is read by calling again with a larger " +
			"offset.",
		Schema: tools.NewObjectBuilder().
			String(pathArg, "Path to the file, relative to the folder the tools are confined to", true).
			Integer(offsetArg, "First line to return, counting from 1", false).
			Integer(limitArg, "How many lines to return, defaulting to "+
				strconv.Itoa(defaultReadLines), false).
			Build(),
	}
}

func writeFileTool(name string) llm.Tool {
	return llm.Tool{
		Name: name,
		Description: "Write a text file, replacing whatever it held. Folders the path needs are created. " +
			"Use it for a new file or a rewrite. The result names the file twice, as the path given here " +
			"and as its full path, which is the one to hand to a tool that works outside this folder.",
		Schema: tools.NewObjectBuilder().
			String(pathArg, "Path to the file, relative to the folder the tools are confined to", true).
			String(contentArg, "The full content of the file", true).
			Build(),
	}
}

func editFileTool(name string) llm.Tool {
	return llm.Tool{
		Name: name,
		Description: "Change part of a text file by replacing one piece of text with another. The text to " +
			"replace must appear exactly once in the file, so include enough of its surroundings to be " +
			"sure; nothing is written when it appears zero times or more than once. An empty replacement " +
			"removes the text.",
		Schema: tools.NewObjectBuilder().
			String(pathArg, "Path to the file, relative to the folder the tools are confined to", true).
			String(oldStringArg, "The exact text to replace, appearing once in the file", true).
			String(newStringArg, "The text to put in its place", true).
			Build(),
	}
}

func listDirTool(name string) llm.Tool {
	return llm.Tool{
		Name: name,
		Description: "List what a folder holds, sorted by name: one element per entry, carrying its name, " +
			"its size in bytes for a file, and its full path, which is the one to hand to a tool that " +
			"works outside this folder. It lists one folder, not the tree below it.",
		Schema: tools.NewObjectBuilder().
			String(pathArg, "Path to the folder, relative to the folder the tools are confined to, "+
				"defaulting to that folder itself", false).
			Build(),
	}
}

func searchFilesTool(name string) llm.Tool {
	return llm.Tool{
		Name: name,
		Description: "Search the files of a folder for the lines matching a regular expression, and " +
			"return each one with the file it came from and its line number. Use it to find which file " +
			"says something when the folder is too large to read through. Binary files are passed over. " +
			"The result says whether it was cut short, which is answered by narrowing the search or " +
			"asking for a larger " + limitArg + ". skipped counts the files that could not be read, such as " +
			"one with a line over 1 MiB, so a match in them is not reported.",
		Schema: tools.NewObjectBuilder().
			String(patternArg, "Regular expression in Go syntax, matched against one line at a time. "+
				"Prefix it with (?i) to ignore case", true).
			String(pathArg, "Path to the folder to search, relative to the folder the tools are "+
				"confined to, defaulting to that folder itself", false).
			String(globArg, "Pattern the file name must match for the file to be searched, such as "+
				"*.md. It is matched against the name alone, so it finds a file at any depth", false).
			Boolean(recursiveArg, "Whether to search the folders below as well, true by default", false).
			Integer(limitArg, "How many matches to return, defaulting to "+
				strconv.Itoa(maxSearchMatches), false).
			Build(),
	}
}

func deleteFileTool(name string) llm.Tool {
	return llm.Tool{
		Name: name,
		Description: "Delete a file, or a folder that is already empty. A folder that still holds anything " +
			"is kept, so its contents are deleted one by one or not at all. What is deleted does not come " +
			"back.",
		Schema: tools.NewObjectBuilder().
			String(pathArg, "Path to the file or empty folder, relative to the folder the tools are "+
				"confined to", true).
			Build(),
	}
}

func workdirTool(name string) llm.Tool {
	return llm.Tool{
		Name: name,
		Description: "Return the absolute path of the folder these tools work in. The file tools take " +
			"paths relative to it, so use this to build the full path of a file for a tool that works " +
			"outside this folder.",
		Schema: tools.NewObjectBuilder().Build(),
	}
}

func (p *filePack) workdir(_ context.Context, _ map[string]any) (string, error) {
	return p.path, nil
}

func (p *filePack) fullPath(entry string) string {
	return filepath.Join(p.path, entry)
}

func (p *filePack) readFile(_ context.Context, args map[string]any) (string, error) {
	arguments := tools.NewArguments(args)

	path, err := arguments.GetString(pathArg)
	if err != nil {
		return "", err
	}

	offset, err := positiveIntArg(arguments, offsetArg, 1)
	if err != nil {
		return "", err
	}

	limit, err := positiveIntArg(arguments, limitArg, defaultReadLines)
	if err != nil {
		return "", err
	}

	p.mu.RLock()
	defer p.mu.RUnlock()

	file, err := p.root.Open(path)
	if err != nil {
		return "", fmt.Errorf("reading %q: %w", path, err)
	}

	defer func() { _ = file.Close() }()

	lines, total, err := readPage(file, offset, limit)
	if err != nil {
		return "", fmt.Errorf("reading %q: %w", path, err)
	}

	return renderPage(lines, offset, total), nil
}

func (p *filePack) writeFile(_ context.Context, args map[string]any) (string, error) {
	arguments := tools.NewArguments(args)

	path, err := arguments.GetString(pathArg)
	if err != nil {
		return "", err
	}

	content, err := arguments.GetString(contentArg)
	if err != nil {
		return "", err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if err = p.root.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("writing %q: %w", path, err)
	}

	if err = p.root.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", fmt.Errorf("writing %q: %w", path, err)
	}

	return "wrote " + strconv.Itoa(len(content)) + " bytes to " + path + " - " + p.fullPath(path), nil
}

func (p *filePack) editFile(_ context.Context, args map[string]any) (string, error) {
	arguments := tools.NewArguments(args)

	path, err := arguments.GetString(pathArg)
	if err != nil {
		return "", err
	}

	oldString, err := arguments.GetString(oldStringArg)
	if err != nil {
		return "", err
	}

	newString, err := arguments.GetString(newStringArg)
	if err != nil {
		return "", err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	content, err := p.root.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("editing %q: %w", path, err)
	}

	switch strings.Count(string(content), oldString) {
	case 1:
	case 0:
		return "", fmt.Errorf("%w: %q is not in %q", ErrNoMatch, oldString, path)
	default:
		return "", fmt.Errorf("%w: %q is in %q more than once", ErrManyMatches, oldString, path)
	}

	edited := strings.Replace(string(content), oldString, newString, 1)

	if err = p.root.WriteFile(path, []byte(edited), 0o600); err != nil {
		return "", fmt.Errorf("editing %q: %w", path, err)
	}

	return "edited " + path, nil
}

func (p *filePack) listDir(_ context.Context, args map[string]any) (string, error) {
	arguments := tools.NewArguments(args)

	path, err := arguments.GetOptionalString(pathArg, ".")
	if err != nil {
		return "", err
	}

	entries, err := p.readDir(path)
	if err != nil {
		return "", fmt.Errorf("listing %q: %w", path, err)
	}

	lines := make([]string, 0, len(entries))

	for _, entry := range entries {
		full := p.fullPath(filepath.Join(path, entry.Name()))

		if entry.IsDir() {
			lines = append(lines, renderDirEntry(entry.Name(), full))

			continue
		}

		info, err := entry.Info()
		if err != nil {
			return "", fmt.Errorf("listing %q: %w", path, err)
		}

		lines = append(lines, renderFileEntry(entry.Name(), info.Size(), full))
	}

	return renderDir(path, lines), nil
}

func (p *filePack) readDir(path string) ([]fs.DirEntry, error) {
	dir, err := p.root.Open(path)
	if err != nil {
		return nil, err
	}

	defer func() { _ = dir.Close() }()

	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}

	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })

	return entries, nil
}

func renderFileEntry(name string, size int64, path string) string {
	return fmt.Sprintf(`<file name=%q size="%d" path=%q/>`, name, size, path)
}

func renderDirEntry(name string, path string) string {
	return fmt.Sprintf(`<dir name=%q path=%q/>`, name, path)
}

func renderDir(path string, lines []string) string {
	listing := strings.Join(lines, "\n")
	if listing != "" {
		listing += "\n"
	}

	return fmt.Sprintf(`<dir path=%q>`, path) + "\n" + listing + "</dir>"
}

func (p *filePack) searchFiles(ctx context.Context, args map[string]any) (string, error) {
	arguments := tools.NewArguments(args)

	expression, err := arguments.GetString(patternArg)
	if err != nil {
		return "", err
	}

	pattern, err := regexp.Compile(expression)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", ErrInvalidPattern, patternArg, err)
	}

	path, err := arguments.GetOptionalString(pathArg, ".")
	if err != nil {
		return "", err
	}

	glob, err := arguments.GetOptionalString(globArg, "")
	if err != nil {
		return "", err
	}

	if _, err = filepath.Match(glob, ""); err != nil {
		return "", fmt.Errorf("%w: %s: %w", ErrInvalidPattern, globArg, err)
	}

	recursive, err := arguments.GetOptionalBool(recursiveArg, true)
	if err != nil {
		return "", err
	}

	limit, err := positiveIntArg(arguments, limitArg, maxSearchMatches)
	if err != nil {
		return "", err
	}

	p.mu.RLock()
	defer p.mu.RUnlock()

	folder, err := p.root.OpenRoot(path)
	if err != nil {
		return "", fmt.Errorf("searching %q: %w", path, err)
	}

	defer func() { _ = folder.Close() }()

	result, err := search.Files(ctx, search.Config{
		Root:         folder,
		Pattern:      pattern,
		Glob:         glob,
		Recursive:    recursive,
		MaxMatches:   limit,
		MaxTextBytes: maxMatchTextBytes,
	})
	if errors.Is(err, filepath.ErrBadPattern) {
		return "", fmt.Errorf("%w: %s: %w", ErrInvalidPattern, globArg, err)
	}

	if err != nil {
		return "", fmt.Errorf("searching %q: %w", path, err)
	}

	return renderSearch(path, result), nil
}

func renderSearch(folder string, result *search.Result) string {
	var listing strings.Builder

	files := 0
	previous := ""
	entry := ""

	for _, match := range result.Matches {
		if match.Path != previous {
			previous = match.Path
			entry = filepath.Join(folder, match.Path)
			files++
		}

		listing.WriteString(renderMatch(entry, match))
		listing.WriteString("\n")
	}

	attrs := truncatedAttr(result.Truncated) + skippedAttr(result.Skipped)
	open := fmt.Sprintf(`<search matches="%d" files="%d"%s>`, len(result.Matches), files, attrs)

	return open + "\n" + listing.String() + "</search>"
}

func renderMatch(path string, match search.Match) string {
	return fmt.Sprintf(`<match path=%q line="%d"%s>%s</match>`, path, match.Line, truncatedAttr(match.Truncated), match.Text)
}

func truncatedAttr(truncated bool) string {
	if !truncated {
		return ""
	}

	return ` truncated="true"`
}

func skippedAttr(skipped int) string {
	if skipped == 0 {
		return ""
	}

	return fmt.Sprintf(` skipped="%d"`, skipped)
}

func (p *filePack) deleteFile(_ context.Context, args map[string]any) (string, error) {
	path, err := tools.NewArguments(args).GetString(pathArg)
	if err != nil {
		return "", err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if err = p.root.Remove(path); err != nil {
		return "", fmt.Errorf("deleting %q: %w", path, err)
	}

	return "deleted " + path, nil
}

func positiveIntArg(arguments *tools.Arguments, name string, fallback int) (int, error) {
	value, err := arguments.GetOptionalInt(name, fallback)
	if err != nil {
		return 0, err
	}

	if value < 1 {
		return 0, fmt.Errorf("%w: %s is %d, expected 1 or more", ErrInvalidRange, name, value)
	}

	return value, nil
}

func readPage(file *os.File, offset int, limit int) ([]string, int, error) {
	total, err := countLines(file)
	if err != nil {
		return nil, 0, err
	}

	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, 0, err
	}

	var (
		lines     []string
		number    int
		collected int
	)

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxFileReadBytes)

	for len(lines) < limit && collected < maxFileReadBytes && scanner.Scan() {
		number++

		if number < offset {
			continue
		}

		line := scanner.Text()
		collected += len(line) + 1

		lines = append(lines, line)
	}

	if err := scanner.Err(); err != nil {
		return nil, 0, err
	}

	return lines, total, nil
}

func countLines(file *os.File) (int, error) {
	buffer := make([]byte, lineCountChunkBytes)
	count := 0
	last := byte('\n')

	for {
		n, err := file.Read(buffer)
		if chunk := buffer[:n]; len(chunk) > 0 {
			count += bytes.Count(chunk, []byte{'\n'})
			last = chunk[len(chunk)-1]
		}

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return 0, err
		}
	}

	if last != '\n' {
		count++
	}

	return count, nil
}

func renderPage(lines []string, offset int, total int) string {
	from, to := 0, 0
	if len(lines) > 0 {
		from, to = offset, offset+len(lines)-1
	}

	open := fmt.Sprintf(`<file lines="%d-%d of %d">`, from, to, total)

	return open + "\n" + strings.Join(lines, "\n") + "\n</file>"
}
