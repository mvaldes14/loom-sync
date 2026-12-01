package vault

import "testing"

func TestFrontmatterApproval(t *testing.T) {
	tests := []struct {
		name, content     string
		approved, invalid bool
	}{
		{"true", "---\ntitle: Hi\nloom: true\n---\nbody", true, false},
		{"missing", "---\ntitle: Hi\n---\nbody", false, false},
		{"false", "---\nloom: false\n---\nbody", false, false},
		{"quoted", "---\nloom: \"true\"\n---\nbody", false, false},
		{"malformed", "---\nloom: [oops\n---\n", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got, err := Frontmatter(tt.content)
			if got != tt.approved || (err != nil) != tt.invalid {
				t.Fatalf("got approved=%v err=%v", got, err)
			}
		})
	}
}
