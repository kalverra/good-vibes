package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fix"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func (c *command) verifyCmd() *cobra.Command {
	var useExec bool
	cmd := &cobra.Command{
		Use:   "verify [check...]",
		Short: "Run configured checks in the run's environment",
		Long: "Runs the configured checks the way the gate does, in the environment of the run\n" +
			"that owns the current worktree. A pass is recorded for that run, so the next gate\n" +
			"reuses it when nothing changed. With no check names, every configured check runs.\n" +
			"--exec runs one ad-hoc command in the same environment without recording it.\n" +
			"Outside a run it runs the configured checks in the current environment.",
		Example: `good-vibes verify
good-vibes verify test
good-vibes verify lint test
good-vibes verify --exec -- go test ./internal/gate/`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := c.projectDir()
			if err != nil {
				return err
			}
			root, project := verifyRoots(dir)
			target, err := c.verifyTarget(root, project)
			if err != nil {
				return err
			}
			// Load with the profile the run started with, so the worker runs
			// the command and environment the gate will use. Inside a run the
			// local layer comes from the main checkout, because a worktree
			// does not have the local file the gate read.
			loaded, err := c.loadFromLocal(root, target.localDir, target.configProfile, nil)
			if err != nil {
				return err
			}
			if err := target.prepare(loaded.Config); err != nil {
				return err
			}
			if useExec {
				return c.verifyExec(cmd.Context(), target, args)
			}
			return c.verifyChecks(cmd.Context(), loaded.Config, target, args)
		},
	}
	cmd.Flags().BoolVar(&useExec, "exec", false, "run the command after -- in the run's environment")
	return cmd
}

// verifyTarget is the worktree and run state a verify command uses. env and
// keyEnv are nil outside a run, where the binary's own environment is enough.
type verifyTarget struct {
	root string
	// localDir is the main checkout's project folder. A run worktree has no
	// local config file, so verify reads the one the gate used there.
	localDir string
	// configProfile is the profile the run started with, so config loads the
	// same settings the gate sees instead of the plain defaults.
	configProfile string
	// envProfile is the environment saved for the run or lane worktree.
	envProfile []string
	env        []string
	keyEnv     []string
	source     string
	store      gate.Store
	// slug names the change whose folder the built-in fix check covers.
	slug string
}

// verifyTarget finds the run that owns root's worktree. A worktree outside a
// run keeps the working environment and no store.
func (c *command) verifyTarget(root, project string) (*verifyTarget, error) {
	target := &verifyTarget{root: root}
	runs := orchestrate.NewStore(project)
	run, lane, ok, err := runs.FindWorktree(root)
	if err != nil {
		return nil, fmt.Errorf("find the run for %s: %w", root, err)
	}
	if !ok {
		return target, nil
	}
	// The store that found the run lives in the main checkout's project
	// folder, which is where the local config file is.
	target.localDir = project
	target.configProfile = run.Profile
	target.envProfile = run.EnvProfile
	target.slug = run.Slug
	cursor := run.Cursor
	if lane != nil {
		target.envProfile = lane.EnvProfile
		cursor = lane.Cursor
	}
	target.source = agentSource(cursor)
	target.store = gate.NewFileStore(runs.ChecksDir(run.ID))
	return target, nil
}

// prepare builds the command environment from the run's saved profile and
// creates the run temp folder. Outside a run it leaves env nil, which inherits
// the binary's environment. Pins are nil because the profile already holds the
// [implement.verify] env a run started with, the same way a task gate builds
// its environment.
func (t *verifyTarget) prepare(cfg config.Config) error {
	if t.store == nil {
		return nil
	}
	profile, err := orchestrate.EnsureEnvProfile(t.root, t.envProfile, cfg.Implement.Verify.Env)
	if err != nil {
		return fmt.Errorf("prepare the run temp folder: %w", err)
	}
	t.envProfile = profile
	t.env = orchestrate.CommandEnv(profile, nil)
	t.keyEnv = orchestrate.KeyEnv(profile, nil)
	return nil
}

// verifyRoots resolves the git worktree root and the project that owns it. The
// run stores live in the project, and a linked worktree's common git dir points
// back at it.
func verifyRoots(dir string) (root, project string) {
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return dir, dir
	}
	root, err := repo.Root()
	if err != nil {
		return dir, dir
	}
	common, err := repo.CommonDir()
	if err != nil {
		return root, root
	}
	return root, filepath.Dir(common)
}

// agentSource names an agent's recorded pass, such as "agent p2 t3".
func agentSource(cursor orchestrate.Cursor) string {
	label := ""
	if cursor.Phase > 0 && cursor.Task > 0 {
		label = fmt.Sprintf("p%d t%d", cursor.Phase, cursor.Task)
	} else if cursor.Phase > 0 {
		label = fmt.Sprintf("p%d", cursor.Phase)
	}
	if label == "" {
		return "agent"
	}
	return "agent " + label
}

// verifyChecks runs the named checks, or every configured check when none is
// named, and writes the same sections the verify log uses.
func (c *command) verifyChecks(
	ctx context.Context,
	cfg config.Config,
	target *verifyTarget,
	names []string,
) error {
	change := ""
	if target.slug != "" {
		change = filepath.ToSlash(filepath.Join(cfg.Change.Dir, target.slug))
	}
	verify := fix.WithFix(cfg.Implement.Verify, cfg.Docs, change, false)
	checks, err := selectChecks(verify.Checks, names)
	if err != nil {
		return err
	}
	result := gate.Run(ctx, gate.Options{
		Dir:    target.root,
		Config: config.VerifyConfig{Checks: checks, Parallel: verify.Parallel},
		Env:    target.env,
		KeyEnv: target.keyEnv,
		Store:  target.store,
		Source: target.source,
	})
	writef(c.app.Stdout, "%s", result.Log())
	if !result.Passed() {
		return fmt.Errorf("verify failed: %s", strings.Join(result.FailedNames(), ", "))
	}
	return nil
}

// selectChecks keeps the selected checks in config order, so a fixing check
// runs before the readers even when the caller names it last. A name selects
// one check; naming it twice still runs it once. Unknown names fail with the
// names the project does configure.
func selectChecks(configured []config.CheckConfig, names []string) ([]config.CheckConfig, error) {
	if len(names) == 0 {
		return configured, nil
	}
	known := make(map[string]bool, len(configured))
	available := make([]string, 0, len(configured))
	for _, check := range configured {
		known[check.Name] = true
		available = append(available, check.Name)
	}
	requested := make(map[string]bool, len(names))
	for _, name := range names {
		if !known[name] {
			if len(available) == 0 {
				return nil, fmt.Errorf("no check named %q; no checks are configured", name)
			}
			return nil, fmt.Errorf("no check named %q; configured checks: %s",
				name, strings.Join(available, ", "))
		}
		requested[name] = true
	}
	selected := make([]config.CheckConfig, 0, len(requested))
	for _, check := range configured {
		if requested[check.Name] {
			selected = append(selected, check)
		}
	}
	return selected, nil
}

// verifyExec runs one ad-hoc command in the run's environment. It is not
// recorded, because its command is not a configured check. Its output streams
// straight through and its failure is its own exit status. One argument runs
// through the shell, so a quoted pipeline works; several arguments keep their
// boundaries and run as a plain command.
func (c *command) verifyExec(ctx context.Context, target *verifyTarget, args []string) error {
	if len(args) == 0 {
		return errors.New("verify --exec needs a command after --")
	}
	var cmd *exec.Cmd
	if len(args) == 1 {
		cmd = exec.CommandContext(ctx, "sh", "-c", args[0]) //nolint:gosec // the caller's own command
	} else {
		cmd = exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // the caller's own command
	}
	cmd.Dir = target.root
	cmd.Env = target.env
	cmd.Stdin = c.app.Stdin
	cmd.Stdout = c.app.Stdout
	cmd.Stderr = c.app.Stderr
	return cmd.Run()
}
