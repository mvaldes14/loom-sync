package vault

import (
	"fmt"
	"gopkg.in/yaml.v3"
	"strings"
)

func Frontmatter(s string) (string, bool, error) {
	if !strings.HasPrefix(s, "---\n") && !strings.HasPrefix(s, "---\r\n") {
		return "", false, nil
	}
	lines := strings.Split(s, "\n")
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(strings.TrimSuffix(lines[i], "\r")) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return "", false, fmt.Errorf("unterminated YAML frontmatter")
	}
	var m map[string]any
	if e := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &m); e != nil {
		return "", false, fmt.Errorf("invalid YAML frontmatter: %w", e)
	}
	title, _ := m["title"].(string)
	if title == "" {
		title, _ = m["name"].(string)
	}
	b, ok := m["loom"].(bool)
	return title, ok && b, nil
}
