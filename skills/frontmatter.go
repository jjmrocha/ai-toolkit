package skills

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

const fence = "---"

type frontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

func parseFrontmatter(content string) (frontmatter, string, error) {
	block, body, err := splitFrontmatter(content)
	if err != nil {
		return frontmatter{}, "", err
	}

	var fm frontmatter
	if err := yaml.Unmarshal([]byte(block), &fm); err != nil {
		return frontmatter{}, "", fmt.Errorf("%w: %w", ErrInvalidFrontmatter, err)
	}

	if fm.Name == "" {
		return frontmatter{}, "", ErrNameRequired
	}

	if fm.Description == "" {
		return frontmatter{}, "", ErrDescriptionRequired
	}

	return fm, body, nil
}

func splitFrontmatter(content string) (string, string, error) {
	lines := strings.Split(content, "\n")

	if strings.TrimSpace(lines[0]) != fence {
		return "", "", ErrInvalidFrontmatter
	}

	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == fence {
			return strings.Join(lines[1:i], "\n"), strings.Join(lines[i+1:], "\n"), nil
		}
	}

	return "", "", ErrInvalidFrontmatter
}
