package cli

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"loom-sync/internal/loom"
	"loom-sync/internal/state"
	"loom-sync/internal/vault"
)

func scopedStatePath(baseDir, vaultPath, destination string) string {
	scope := fmt.Sprintf("%x", sha256.Sum256([]byte(vaultPath+destination)))
	return filepath.Join(baseDir, scope, "state.json")
}

func Execute() {
	if e := root().Execute(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func root() *cobra.Command {
	var dry bool
	r := &cobra.Command{Use: "loom-sync", SilenceUsage: true}
	r.PersistentFlags().BoolVar(&dry, "dry-run", false, "preview without writing")
	scan := func() (vault.Result, error) {
		p := os.Getenv("OBSIDIAN_VAULT_PATH")
		if p == "" {
			return vault.Result{}, fmt.Errorf("OBSIDIAN_VAULT_PATH is required")
		}
		return vault.ScanWithID(p, os.Getenv("LOOM_VAULT_ID")), nil
	}
	statePath := func() (string, error) {
		baseDir := os.Getenv("LOOM_SYNC_STATE_DIR")
		if baseDir == "" {
			configDir, e := os.UserConfigDir()
			if e != nil {
				return "", e
			}
			baseDir = filepath.Join(configDir, "loom-sync")
		}
		vaultPath, e := filepath.Abs(os.Getenv("OBSIDIAN_VAULT_PATH"))
		if e != nil {
			return "", e
		}
		dest := os.Getenv("LOOM_URL") + "/" + os.Getenv("LOOM_ORG") + "/" + os.Getenv("LOOM_NAMESPACE") + "/" + os.Getenv("LOOM_VAULT_ID")
		return scopedStatePath(baseDir, vaultPath, dest), nil
	}
	load := func() (state.Store, string, error) {
		p, e := statePath()
		if e != nil {
			return state.Store{}, "", e
		}
		s, e := state.Load(p)
		if e != nil {
			return state.Store{}, p, e
		}
		if _, statErr := os.Stat(p); os.IsNotExist(statErr) {
			legacyPath := ""
			vaultPath, absErr := filepath.Abs(os.Getenv("OBSIDIAN_VAULT_PATH"))
			if absErr != nil {
				return s, p, absErr
			}
			if override := os.Getenv("LOOM_SYNC_STATE_DIR"); override != "" {
				legacyPath = filepath.Join(override, "state.json")
			} else if configDir, configErr := os.UserConfigDir(); configErr == nil {
				legacyDest := os.Getenv("LOOM_URL") + "/" + os.Getenv("LOOM_ORG") + "/" + os.Getenv("LOOM_NAMESPACE")
				legacyPath = filepath.Join(configDir, "loom-sync", fmt.Sprintf("%x", []byte(vaultPath+legacyDest)), "state.json")
			}
			if legacyPath != "" {
				if _, legacyErr := os.Stat(legacyPath); legacyErr == nil {
					s, e = state.Load(legacyPath)
				}
			}
		} else if statErr != nil {
			return s, p, statErr
		}
		return s, p, e
	}
	r.AddCommand(&cobra.Command{Use: "scan", RunE: func(*cobra.Command, []string) error {
		x, e := scan()
		if e != nil {
			return e
		}
		fmt.Printf("Markdown: %d\nApproved: %d\nExcluded: %d\nInvalid frontmatter: %d\n", x.Markdown, len(x.Documents), x.Excluded, x.Invalid)
		for _, d := range x.Documents {
			fmt.Println(d.Path)
		}
		for _, e := range x.Errors {
			fmt.Fprintln(os.Stderr, e)
		}
		if !x.Complete {
			return fmt.Errorf("vault scan incomplete")
		}
		return nil
	}})
	r.AddCommand(&cobra.Command{Use: "diff", RunE: func(*cobra.Command, []string) error {
		x, e := scan()
		if e != nil {
			return e
		}
		if !x.Complete {
			return fmt.Errorf("vault scan incomplete; refusing to classify documents")
		}
		s, _, e := load()
		if e != nil {
			return e
		}
		seen := map[string]bool{}
		for _, d := range x.Documents {
			seen[d.Path] = true
			old, ok := s.Entries[d.Path]
			switch {
			case !ok:
				fmt.Println("New", d.Path)
			case old.Hash != d.Hash:
				fmt.Println("Modified", d.Path)
			default:
				fmt.Println("Unchanged", d.Path)
			}
		}
		for p := range s.Entries {
			if !seen[p] {
				fmt.Println("Unpublished/deleted", p)
			}
		}
		return nil
	}})
	r.AddCommand(&cobra.Command{Use: "status", RunE: func(cmd *cobra.Command, _ []string) error {
		x, e := scan()
		if e != nil {
			return e
		}
		if !x.Complete {
			return fmt.Errorf("vault scan incomplete; refusing to report status")
		}
		s, _, e := load()
		if e != nil {
			return e
		}
		syn, pending, newDocs, modified, missing := 0, 0, 0, 0, 0
		var remote *loom.Client
		if len(s.Entries) > 0 {
			for _, name := range []string{"LOOM_URL", "LOOM_ORG", "LOOM_NAMESPACE"} {
				if os.Getenv(name) == "" {
					return fmt.Errorf("%s is required for remote status", name)
				}
			}
			remote = loom.New(os.Getenv("LOOM_URL"), os.Getenv("LOOM_API_KEY"), os.Getenv("LOOM_ORG"), os.Getenv("LOOM_NAMESPACE"))
		}
		for _, d := range x.Documents {
			v, ok := s.Entries[d.Path]
			if !ok {
				newDocs++
				pending++
			} else if v.Hash != d.Hash || v.SourceURI != d.SourceURI {
				modified++
				pending++
			} else {
				found, err := remote.Exists(cmd.Context(), v.SourceURI)
				if err != nil {
					return fmt.Errorf("check remote document %s: %w", d.Path, err)
				}
				if !found {
					missing++
					pending++
				} else {
					syn++
				}
			}
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Vault: %d approved\nLoom: %d present, %d missing\nPending upload: %d (%d new, %d modified, %d restore)\n", len(x.Documents), syn, missing, pending, newDocs, modified, missing)
		return nil
	}})
	r.AddCommand(&cobra.Command{Use: "push", RunE: func(cmd *cobra.Command, _ []string) error {
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Scanning vault for approved Markdown documents...")
		x, e := scan()
		if e != nil {
			return e
		}
		if !x.Complete {
			return fmt.Errorf("vault scan incomplete; refusing push")
		}
		for _, name := range []string{"LOOM_URL", "LOOM_ORG", "LOOM_NAMESPACE"} {
			if os.Getenv(name) == "" {
				return fmt.Errorf("%s is required", name)
			}
		}
		s, p, e := load()
		if e != nil {
			return e
		}
		if !dry {
			release, lockErr := state.Lock(cmd.Context(), p)
			if lockErr != nil {
				return lockErr
			}
			defer func() { _ = release() }()
			s, p, e = load() // Reload after acquiring lock; another run may have finished first.
			if e != nil {
				return e
			}
		}
		c := loom.New(os.Getenv("LOOM_URL"), os.Getenv("LOOM_API_KEY"), os.Getenv("LOOM_ORG"), os.Getenv("LOOM_NAMESPACE"))
		needsUpload := make(map[string]bool)
		remoteMissing := make(map[string]bool)
		remoteCheckFailed := make(map[string]bool)
		newDocs, modified, restore, unchanged := 0, 0, 0, 0
		failed := false
		for _, d := range x.Documents {
			old, ok := s.Entries[d.Path]
			if !ok {
				newDocs++
				needsUpload[d.Path] = true
				continue
			}
			if old.Hash != d.Hash || old.SourceURI != d.SourceURI {
				modified++
				needsUpload[d.Path] = true
				continue
			}
			found, checkErr := c.Exists(cmd.Context(), old.SourceURI)
			if checkErr != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Remote check failed: %s: %v\n", d.Path, checkErr)
				remoteCheckFailed[d.Path] = true
				failed = true
				continue
			}
			if !found {
				restore++
				remoteMissing[d.Path] = true
				needsUpload[d.Path] = true
			} else {
				unchanged++
			}
		}
		pending := newDocs + modified + restore
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Scan complete: %d approved, %d pending (%d new, %d modified, %d restore), %d unchanged.\n", len(x.Documents), pending, newDocs, modified, restore, unchanged)
		uploaded := 0
		for i, d := range x.Documents {
			if remoteCheckFailed[d.Path] {
				continue
			}
			if !needsUpload[d.Path] {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Unchanged (present in Loom): %s\n", i+1, len(x.Documents), d.Path)
				continue
			}
			if remoteMissing[d.Path] {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Missing in Loom; restoring: %s\n", i+1, len(x.Documents), d.Path)
			}
			if dry {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Would publish: %s\n", i+1, len(x.Documents), d.Path)
				continue
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Uploading: %s\n", i+1, len(x.Documents), d.Path)
			out, e := c.Upsert(cmd.Context(), d.SourceURI, d.Path, d.Title, d.Content)
			if e != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Upload failed: %s: %v\n", d.Path, e)
				failed = true
				continue
			}
			s.Entries[d.Path] = state.Entry{Path: d.Path, SourceURI: d.SourceURI, DocumentID: out.DocID, Hash: d.Hash, SyncedAt: time.Now().UTC()}
			if e = state.Save(p, s); e != nil {
				failed = true
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "State update failed for %s: %v\n", d.Path, e)
				continue
			}
			uploaded++
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Uploaded successfully: %s\n", i+1, len(x.Documents), d.Path)
		}
		if dry {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Dry run complete: %d would upload (%d new, %d modified, %d restore), %d unchanged. Remote checks performed; no writes made.\n", pending, newDocs, modified, restore, unchanged)
		} else {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Push complete: %d uploaded, %d unchanged.\n", uploaded, unchanged)
		}
		if failed {
			return fmt.Errorf("one or more uploads failed")
		}
		return nil
	}})
	prune := &cobra.Command{Use: "prune", RunE: func(cmd *cobra.Command, _ []string) error {
		apply, _ := cmd.Flags().GetBool("apply")
		x, e := scan()
		if e != nil {
			return e
		}
		if !x.Complete {
			return fmt.Errorf("vault scan incomplete; refusing prune")
		}
		if apply && !dry {
			for _, name := range []string{"LOOM_URL", "LOOM_ORG", "LOOM_NAMESPACE"} {
				if os.Getenv(name) == "" {
					return fmt.Errorf("%s is required for prune --apply", name)
				}
			}
		}
		s, p, e := load()
		if e != nil {
			return e
		}
		if apply && !dry {
			release, lockErr := state.Lock(cmd.Context(), p)
			if lockErr != nil {
				return lockErr
			}
			defer func() { _ = release() }()
			s, p, e = load()
			if e != nil {
				return e
			}
		}
		approved := map[string]bool{}
		for _, d := range x.Documents {
			approved[d.Path] = true
		}
		for n, v := range s.Entries {
			if approved[n] {
				continue
			}
			fmt.Println("Prune", n)
			if apply && !dry {
				c := loom.New(os.Getenv("LOOM_URL"), os.Getenv("LOOM_API_KEY"), os.Getenv("LOOM_ORG"), os.Getenv("LOOM_NAMESPACE"))
				if e = c.Delete(cmd.Context(), v.SourceURI); e != nil {
					return e
				}
				delete(s.Entries, n)
			}
		}
		if apply && !dry {
			return state.Save(p, s)
		}
		return nil
	}}
	prune.Flags().Bool("apply", false, "delete listed documents remotely")
	r.AddCommand(prune)
	return r
}
