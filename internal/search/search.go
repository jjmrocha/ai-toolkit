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
	// Root is the folder to search. Files walks it from inside, in lexical order,
	// so a symbolic link that leaves it is refused and the same search returns the
	// same matches. Files does not close it.
	Root *os.Root
	// Pattern is matched against every line. The caller compiles it, so a bad
	// pattern is refused before anything is read.
	Pattern *regexp.Regexp
	// Glob is matched against a file's name, not its path, so "*.md" finds such a
	// file at any depth. Empty searches every file.
	Glob string
	// Recursive reports whether folders under [Config.Root] are searched too. When
	// false, only the files directly in it are.
	Recursive bool
	// MaxMatches is how many matches Files collects before it stops walking, which
	// bounds the cost of a broad pattern. Zero collects everything.
	MaxMatches int
	// MaxTextBytes caps the bytes of a line kept in [Match.Text]. A longer line is
	// cut at the last whole character that fits, and [Match.Truncated] is set.
	// Zero keeps whole lines.
	MaxTextBytes int
}

// Match is one line that matched [Config.Pattern].
type Match struct {
	// Path is the file's path relative to [Config.Root].
	Path string
	// Line is the line's number in that file, counting from 1.
	Line int
	// Text is the line without its newline, cut to [Config.MaxTextBytes] if
	// longer.
	Text string
	// Truncated reports whether Text was cut to [Config.MaxTextBytes].
	Truncated bool
}

// Result is what [Files] collected before it stopped.
type Result struct {
	// Matches are the matching lines in the order found: grouped by file, and by
	// line number within a file.
	Matches []Match
	// Truncated reports whether the walk stopped at [Config.MaxMatches] with more
	// matches left. Files looks one match past the limit, so a false Truncated
	// means Matches holds every match in the files it could read.
	Truncated bool
	// Skipped is how many files Files could not read, so their matches are missing.
	// It does not count binary files.
	Skipped int
}

// Files reads every file under [Config.Root] that [Config.Glob] matches and
// returns the lines matching [Config.Pattern], stopping at [Config.MaxMatches].
//
// Two kinds of file are skipped silently: anything not a regular file, and a file
// with a NUL byte in its first 8 KiB, grep's test for binary. A file that fails to
// open or read does not stop the search, and is counted in [Result.Skipped]. A
// line over 1 MiB makes a file unreadable, so its matches are dropped.
//
// Files returns an error only when [Config.Root] cannot be walked,
// when [Config.Glob] is malformed, or when ctx ends first. A malformed Glob is
// reported with [filepath.ErrBadPattern] once a file name reaches the part that
// does not parse.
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
