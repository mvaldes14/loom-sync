package vault

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type Document struct{ Path, SourceURI, Title, Content, Hash string }
type Result struct {
	Documents                   []Document
	Markdown, Excluded, Invalid int
	Errors                      []error
	Complete                    bool
}

func Scan(root string) Result { return ScanWithID(root, "") }

func ScanWithID(root, vaultID string) Result {
	r := Result{Complete: true}
	if strings.ContainsAny(vaultID, `/\\`) {
		r.Complete = false
		r.Errors = append(r.Errors, fmt.Errorf("vault ID contains invalid path separator: %q", vaultID))
		return r
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			r.Errors = append(r.Errors, fmt.Errorf("%s: %w", p, err))
			r.Complete = false
			return nil
		}
		if d.IsDir() {
			n := d.Name()
			if p != root && (strings.HasPrefix(n, ".") || n == ".obsidian" || n == ".git" || n == ".trash") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(p), ".md") {
			return nil
		}
		r.Markdown++
		b, e := os.ReadFile(p)
		if e != nil {
			r.Errors = append(r.Errors, e)
			r.Complete = false
			return nil
		}
		title, approved, e := Frontmatter(string(b))
		if e != nil {
			r.Invalid++
			r.Complete = false
			r.Errors = append(r.Errors, fmt.Errorf("%s: %w", p, e))
			return nil
		}
		if !approved {
			r.Excluded++
			return nil
		}
		rel, e := filepath.Rel(root, p)
		if e != nil {
			r.Errors = append(r.Errors, e)
			r.Complete = false
			return nil
		}
		rel = filepath.ToSlash(rel)
		if title == "" {
			title = strings.TrimSuffix(path.Base(rel), path.Ext(rel))
		}
		h := fmt.Sprintf("%x", sha256.Sum256(b))
		sourceURI := "obsidian://vault/" + rel
		if vaultID != "" {
			sourceURI = "obsidian://vault/" + url.PathEscape(vaultID) + "/" + rel
		}
		r.Documents = append(r.Documents, Document{Path: rel, SourceURI: sourceURI, Title: title, Content: string(b), Hash: h})
		return nil
	})
	if err != nil {
		r.Errors = append(r.Errors, err)
		r.Complete = false
	}
	return r
}
