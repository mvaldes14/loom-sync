package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanNestedAndExcludesHidden(t *testing.T) {
	root := t.TempDir()
	for p, s := range map[string]string{"nested/ü.md": "---\nloom: true\ntitle: T\n---\n# Heading\n", ".obsidian/secret.md": "---\nloom: true\n---\nno", ".git/secret.md": "---\nloom: true\n---\nno", "no.md": "---\nloom: \"true\"\n---\nno"} {
		f := filepath.Join(root, p)
		if e := os.MkdirAll(filepath.Dir(f), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte(s), 0644); e != nil {
			t.Fatal(e)
		}
	}
	r := Scan(root)
	if len(r.Documents) != 1 || r.Markdown != 2 || r.Excluded != 1 {
		t.Fatalf("unexpected scan: %+v", r)
	}
	d := r.Documents[0]
	if d.Path != "nested/ü.md" || d.SourceURI != "obsidian://vault/nested/ü.md" || d.Title != "T" {
		t.Fatalf("unexpected document: %+v", d)
	}
}
func TestSymlinkNotFollowed(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if e := os.WriteFile(filepath.Join(outside, "x.md"), []byte("---\nloom: true\n---\nx"), 0644); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(outside, filepath.Join(root, "linked")); e != nil {
		t.Skip(e)
	}
	r := Scan(root)
	if len(r.Documents) != 0 {
		t.Fatalf("followed symlink: %+v", r.Documents)
	}
}
