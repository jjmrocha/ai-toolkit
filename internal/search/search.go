package search

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"unicode/utf8"
)

const (
	binarySniffBytes  = 8 * 1024
	maxSearchLineSize = 1024 * 1024
)

// Config describes a search [Files] runs.
type Config struct {
	// Root is the folder to search. Files does not close it.
	Root *os.Root
	// Pattern is matched against each line.
	Pattern *regexp.Regexp
	// Glob is matched against the name of a file, not its path, so "*.md"
	// matches at any depth. Empty matches every file.
	Glob string
	// Recursive also searches the folders below [Config.Root].
	Recursive bool
	// MaxMatches is how many matches Files returns before it stops. Zero means
	// no limit.
	MaxMatches int
	// MaxTextBytes limits the length of [Match.Text]. A longer line is cut
	// without splitting a character. Zero means no limit.
	MaxTextBytes int
}

// Match is one line that matched [Config.Pattern].
type Match struct {
	// Path is the file's path relative to [Config.Root].
	Path string
	// Line is the line's number in that file, counting from 1.
	Line int
	// Text is the line, without its newline, cut to [Config.MaxTextBytes].
	Text string
	// Truncated reports whether Text was cut.
	Truncated bool
}

// Result is the result of [Files].
type Result struct {
	// Matches are the matching lines, in order of file and line number.
	Matches []Match
	// Truncated reports whether there are more matches than
	// [Config.MaxMatches].
	Truncated bool
	// Skipped is how many files could not be read. Their matches are missing.
	// Binary files are not counted.
	Skipped int
}

// Files searches the files that match [Config.Glob] and returns the lines that
// match [Config.Pattern].
//
// It skips symbolic links, folders it cannot open, and binary files, which have
// a NUL byte in the first 8 KiB. It counts in [Result.Skipped] a file that it
// cannot read, or that has a line over 1 MiB.
//
// Files returns an error when it cannot read [Config.Root], when ctx ends
// first, or [filepath.ErrBadPattern] when [Config.Glob] is not valid. It can
// miss a bad Glob when no file name reaches the bad part.
func Files(ctx context.Context, cfg Config) (*Result, error) {
	limit := math.MaxInt
	if cfg.MaxMatches > 0 {
		limit = cfg.MaxMatches + 1
	}

	matches, skipped, err := walkMatches(ctx, cfg, limit)
	if err != nil {
		return nil, err
	}

	if len(matches) == limit {
		return &Result{Matches: matches[:cfg.MaxMatches], Truncated: true, Skipped: skipped}, nil
	}

	return &Result{Matches: matches, Skipped: skipped}, nil
}

func walkMatches(ctx context.Context, cfg Config, limit int) ([]Match, int, error) {
	var (
		matches []Match
		skipped int
	)

	err := fs.WalkDir(cfg.Root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == "." {
				return walkErr
			}

			return nil
		}

		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		if entry.IsDir() {
			if path != "." && !cfg.Recursive {
				return fs.SkipDir
			}

			return nil
		}

		matched, globErr := matchesGlob(cfg.Glob, entry.Name())
		if globErr != nil {
			return globErr
		}

		if !matched || !entry.Type().IsRegular() {
			return nil
		}

		found, ok := searchFile(cfg, path, limit-len(matches))
		if !ok {
			skipped++
		}

		matches = append(matches, found...)

		if len(matches) == limit {
			return fs.SkipAll
		}

		return nil
	})

	return matches, skipped, err
}

func matchesGlob(glob string, name string) (bool, error) {
	if glob == "" {
		return true, nil
	}

	return filepath.Match(glob, name)
}

func searchFile(cfg Config, name string, limit int) ([]Match, bool) {
	file, err := cfg.Root.Open(name)
	if err != nil {
		return nil, false
	}

	defer func() { _ = file.Close() }()

	reader := bufio.NewReaderSize(file, binarySniffBytes)

	head, err := reader.Peek(binarySniffBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false
	}

	if bytes.IndexByte(head, 0) >= 0 {
		return nil, true
	}

	var matches []Match

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(nil, maxSearchLineSize)

	for line := 1; scanner.Scan(); line++ {
		if !cfg.Pattern.Match(scanner.Bytes()) {
			continue
		}

		text, truncated := elide(scanner.Text(), cfg.MaxTextBytes)

		match := Match{
			Path:      filepath.FromSlash(name),
			Line:      line,
			Text:      text,
			Truncated: truncated,
		}
		matches = append(matches, match)

		if len(matches) == limit {
			return matches, true
		}
	}

	if scanner.Err() != nil {
		return nil, false
	}

	return matches, true
}

func elide(text string, maxText int) (string, bool) {
	if maxText == 0 || len(text) <= maxText {
		return text, false
	}

	cut := maxText
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}

	return text[:cut], true
}
