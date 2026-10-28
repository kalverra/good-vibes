package cli

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func (c *command) doneCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "done <slug>",
		Short: "Close a change: write an ADR and move it to the archive",
		Long: "Renders a decision doc from the proposal's Why, Problem, and Decision\n" +
			"sections, marks the proposal done, and moves the change folder to\n" +
			"changes/archive/. Every task must be checked unless --force is set.",
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			if run, ok, err := orchestrate.NewStore(dir).Unfinished(args[0]); err != nil {
				return err
			} else if ok {
				return fmt.Errorf(
					"run %s is unfinished for %q; finish it before closing the change",
					run.ID,
					args[0],
				)
			}
			decision, ok := loaded.Config.Docs.Types["decision"]
			if !ok {
				return errors.New(`no "decision" doc type is configured; add [docs.types.decision] to good-vibes.toml`)
			}
			adrPath := filepath.Join(loaded.Config.DocsDir(dir), decision.Dir, args[0]+".md")
			tree := docs.NewTree(dir, loaded.Config.Docs)
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			adrID := change.ADRID(args[0])
			for _, doc := range scan.Docs {
				if doc.Meta.ID == adrID && doc.Path != adrPath {
					return fmt.Errorf("doc id %q is already used by %s; rename that doc's id", adrID, doc.Rel)
				}
			}
			result, err := c.store(loaded, dir).Done(args[0], change.DoneOptions{
				ADRPath: adrPath,
				Today:   c.app.Now(),
				Force:   force,
			})
			if err != nil {
				return err
			}
			writef(c.app.Stdout, "wrote    %s\n", relative(dir, result.ADRPath))
			writef(c.app.Stdout, "archived %s\n", relative(dir, result.ArchivePath))
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "close with unfinished tasks and replace an existing ADR")
	return cmd
}
