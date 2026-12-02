package implement

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
)

// UnmetDependencies returns slug's unfinished dependencies, read from the main
// tree at projectDir. A run worktree branches from main and can keep a
// dependency open after it closes there, so callers never pass the worktree.
func UnmetDependencies(
	projectDir string,
	cfg config.Config,
	slug string,
) ([]change.Dependency, error) {
	store := change.NewStore(cfg.ChangesDir(projectDir))
	ch, err := store.Get(slug)
	if err != nil {
		return nil, err
	}
	proposal, err := ch.LoadProposal()
	if err != nil {
		return nil, err
	}
	decisions, _ := docs.DecisionsFor(cfg, projectDir)
	return change.NewDependencies(store, decisions).Unmet(proposal.Meta)
}

// CheckDependencies returns an error naming every unmet dependency of slug,
// read from the main tree at projectDir.
func CheckDependencies(projectDir string, cfg config.Config, slug string) error {
	unmet, err := UnmetDependencies(projectDir, cfg, slug)
	if err != nil {
		return err
	}
	if len(unmet) == 0 {
		return nil
	}
	var message strings.Builder
	fmt.Fprintf(&message, "change %q depends on unfinished changes:", slug)
	for _, dep := range unmet {
		fmt.Fprintf(&message, "\n  %s (%s)", dep.Slug, dep.State())
	}
	fmt.Fprintf(
		&message,
		"\nfinish them and close them with `good-vibes done <slug>`, or edit depends_on in %s",
		filepath.ToSlash(filepath.Join(cfg.Change.Dir, slug, "proposal.md")),
	)
	return errors.New(message.String())
}
