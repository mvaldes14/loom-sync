package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"loom-sync/internal/loom"
	"loom-sync/internal/state"
	"loom-sync/internal/vault"
)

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
		return vault.Scan(p), nil
	}
	statePath := func() (string, error) {
		if p := os.Getenv("LOOM_SYNC_STATE_DIR"); p != "" {
			return filepath.Join(p, "state.json"), nil
		}
		d, e := os.UserConfigDir()
		if e != nil {
			return "", e
		}
		vaultPath, _ := filepath.Abs(os.Getenv("OBSIDIAN_VAULT_PATH"))
		dest := os.Getenv("LOOM_URL") + "/" + os.Getenv("LOOM_ORG") + "/" + os.Getenv("LOOM_NAMESPACE")
		return filepath.Join(d, "loom-sync", fmt.Sprintf("%x", []byte(vaultPath+dest)), "state.json"), nil
	}
	load := func() (state.Store, string, error) {
		p, e := statePath()
		if e != nil {
			return state.Store{}, "", e
		}
		s, e := state.Load(p)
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
		return nil
	}})
	r.AddCommand(&cobra.Command{Use: "diff", RunE: func(*cobra.Command, []string) error {
		x, e := scan()
		if e != nil {
			return e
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
			} else if v.Hash != d.Hash {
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
		s, p, e := load()
		if e != nil {
			return e
		}
		for _, name := range []string{"LOOM_URL", "LOOM_ORG", "LOOM_NAMESPACE"} {
			if os.Getenv(name) == "" {
				return fmt.Errorf("%s is required", name)
			}
		}
		c := loom.New(os.Getenv("LOOM_URL"), os.Getenv("LOOM_API_KEY"), os.Getenv("LOOM_ORG"), os.Getenv("LOOM_NAMESPACE"))
		pending := 0
		for _, d := range x.Documents {
			old, ok := s.Entries[d.Path]
			if !ok || old.Hash != d.Hash {
				pending++
			}
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Scan complete: %d approved, %d pending upload, %d unchanged.\n", len(x.Documents), pending, len(x.Documents)-pending)
		failed := false
		uploaded, unchanged := 0, 0
		for i, d := range x.Documents {
			old, ok := s.Entries[d.Path]
			if ok && old.Hash == d.Hash {
				found, checkErr := c.Exists(cmd.Context(), old.SourceURI)
				if checkErr != nil {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Remote check failed: %s: %v\n", d.Path, checkErr)
					failed = true
					continue
				}
				if found {
					unchanged++
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Unchanged (present in Loom): %s\n", i+1, len(x.Documents), d.Path)
					continue
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Missing in Loom; restoring: %s\n", i+1, len(x.Documents), d.Path)
			}
			if dry {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Would publish: %s\n", i+1, len(x.Documents), d.Path)
				continue
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Uploading: %s\n", i+1, len(x.Documents), d.Path)
			out, e := c.Upsert(cmd.Context(), d.SourceURI, d.Title, d.Content)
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
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Dry run complete: %d would upload, %d unchanged. No remote or state changes made.\n", pending, len(x.Documents)-pending)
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
		s, p, e := load()
		if e != nil {
			return e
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
