package skills

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	skillFile        = "SKILL.md"
	claudeSkillsPath = ".claude/skills"
)

type skill struct {
	name        string
	description string
	body        string
	dir         string
	files       []string
}

// Collection holds the skills a session may load. A skill is a folder with a
// SKILL.md file. Add skills with [Collection.Add] before you give the
// Collection to an agent. It is safe for concurrent use.
type Collection struct {
	mu             sync.RWMutex
	skills         map[string]skill
	executeTimeout time.Duration
}

// NewCollection returns an empty [Collection].
func NewCollection() *Collection {
	return &Collection{
		skills:         make(map[string]skill),
		executeTimeout: defaultExecuteTimeout,
	}
}

// Add adds the skill in the folder path, under the name in its SKILL.md. It
// reads SKILL.md and lists the other files once, so it does not see later
// changes to SKILL.md or new files. The skill keeps working if the program
// changes its working directory.
//
// It returns [ErrSkillFolderNotFound] when path is not a folder it can open,
// [ErrNoSkillFile] when the folder has no SKILL.md, [ErrInvalidFrontmatter]
// when the frontmatter is not valid, [ErrNameRequired] or
// [ErrDescriptionRequired] when the frontmatter lacks that field, and
// [ErrDuplicateSkill] when a skill with the same name was already added.
func (c *Collection) Add(path string) error {
	s, err := readSkill(path)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if _, taken := c.skills[s.name]; taken {
		return fmt.Errorf("%w: %q", ErrDuplicateSkill, s.name)
	}

	c.skills[s.name] = s

	return nil
}

func readSkill(path string) (skill, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return skill{}, fmt.Errorf("%w: %q", ErrSkillFolderNotFound, path)
	}

	root, err := os.OpenRoot(path)
	if err != nil {
		return skill{}, fmt.Errorf("%w: %q", ErrSkillFolderNotFound, path)
	}

	defer func() { _ = root.Close() }()

	content, err := fs.ReadFile(root.FS(), skillFile)
	if errors.Is(err, fs.ErrNotExist) {
		return skill{}, fmt.Errorf("%w: %q", ErrNoSkillFile, path)
	}

	if err != nil {
		return skill{}, fmt.Errorf("reading %s in %q: %w", skillFile, path, err)
	}

	fm, body, err := parseFrontmatter(string(content))
	if err != nil {
		return skill{}, fmt.Errorf("%w: %q", err, path)
	}

	files, err := listFiles(root.FS())
	if err != nil {
		return skill{}, fmt.Errorf("listing files in %q: %w", path, err)
	}

	s := skill{
		name:        fm.Name,
		description: fm.Description,
		body:        body,
		dir:         path,
		files:       files,
	}

	return s, nil
}

// AddClaudeSkill adds the skill in the folder ~/.claude/skills/skillName, as
// [Collection.Add] does. It returns [ErrInvalidSkillName] when skillName is not
// a single folder name, an error when it cannot find the home directory, or an
// error of [Collection.Add].
func (c *Collection) AddClaudeSkill(skillName string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("locating the home directory: %w", err)
	}

	skillsPath := filepath.Join(home, claudeSkillsPath)

	path := filepath.Join(skillsPath, skillName)
	if filepath.Dir(path) != skillsPath {
		return fmt.Errorf("%w: %q", ErrInvalidSkillName, skillName)
	}

	return c.Add(path)
}

// Catalog returns the names and descriptions of the skills, as the text an
// agent adds to its system message. It is sorted by name, and empty when there
// are no skills.
func (c *Collection) Catalog() string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(c.skills) == 0 {
		return ""
	}

	lines := []string{
		"<available-skills>",
	}

	for _, name := range slices.Sorted(maps.Keys(c.skills)) {
		s := c.skills[name]
		lines = append(lines,
			"  <skill>",
			"    <name>"+s.name+"</name>",
			"    <description>"+s.description+"</description>",
			"  </skill>",
		)
	}

	lines = append(lines, "</available-skills>")

	return strings.Join(lines, "\n")
}

// Skills returns the names of the skills in the collection, sorted.
func (c *Collection) Skills() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return slices.Sorted(maps.Keys(c.skills))
}

// Description returns the description of the skill called name. It returns
// false when there is no such skill.
func (c *Collection) Description(name string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	s, ok := c.skills[name]

	return s.description, ok
}

func (c *Collection) lookup(name string) (skill, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if s, found := c.skills[name]; found {
		return s, nil
	}

	available := slices.Sorted(maps.Keys(c.skills))

	return skill{}, fmt.Errorf("%w: %q; available skills: %s", ErrSkillNotFound, name, strings.Join(available, ", "))
}

func listFiles(fsys fs.FS) ([]string, error) {
	var files []string

	err := fs.WalkDir(fsys, ".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		info, err := fs.Stat(fsys, path)
		if err != nil || !info.Mode().IsRegular() || path == skillFile {
			return nil
		}

		files = append(files, path)

		return nil
	})
	if err != nil {
		return nil, err
	}

	slices.Sort(files)

	return files, nil
}
