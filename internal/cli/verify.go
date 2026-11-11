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
	"github.com/kalverra/good-vibes/internal/fsx"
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
			loaded, err := c.loadFrom(root, "", nil)
			if err != nil {
				return err
			}
			target, err := c.verifyTarget(root, project, loaded.Config)
			if err != nil {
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
	root   string
	env    []string
	keyEnv []string
	source string
	store  gate.Store
}

// verifyTarget finds the run that owns root's worktree. A worktree outside a
// run keeps the working environment and no store.
func (c *command) verifyTarget(root, project string, cfg config.Config) (*verifyTarget, error) {
	target := &verifyTarget{root: root}
	runs := orchestrate.NewStore(project)
	run, lane, ok, err := runs.FindWorktree(root)
	if err != nil {
		return nil, fmt.Errorf("find the run for %s: %w", root, err)
	}
	if !ok {
		return target, nil
	}
	profile := run.EnvProfile
	cursor := run.Cursor
	if lane != nil {
		profile = lane.EnvProfile
		cursor = lane.Cursor
	}
	// A state file from before the profile existed has none. Build one from
	// the worktree so an agent and the next gate still share an environment.
	if len(profile) == 0 {
		profile = orchestrate.BuildEnvProfile(root, cfg.Implement.Verify.Env)
	}
	target.env = orchestrate.CommandEnv(profile, cfg.Implement.Verify.Env)
	target.keyEnv = orchestrate.KeyEnv(profile, cfg.Implement.Verify.Env)
	target.source = agentSource(cursor)
	target.store = gate.NewFileStore(runs.ChecksDir(run.ID))
	if err := fsx.MkdirAll(filepath.Join(root, orchestrate.RunTempDir)); err != nil {
		return nil, fmt.Errorf("prepare the run temp folder: %w", err)
	}
	return target, nil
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
	checks, err := selectChecks(cfg.Implement.Verify.Checks, names)
	if err != nil {
		return err
	}
	result := gate.Run(ctx, gate.Options{
		Dir:    target.root,
		Config: config.VerifyConfig{Checks: checks, Parallel: cfg.Implement.Verify.Parallel},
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

// selectChecks keeps the configured checks in the order they were named, so a
// worker can run one narrow check or all of them. Unknown names fail with the
// names the project does configure.
func selectChecks(configured []config.CheckConfig, names []string) ([]config.CheckConfig, error) {
	if len(names) == 0 {
		return configured, nil
	}
	byName := make(map[string]config.CheckConfig, len(configured))
	available := make([]string, 0, len(configured))
	for _, check := range configured {
		byName[check.Name] = check
		available = append(available, check.Name)
	}
	selected := make([]config.CheckConfig, 0, len(names))
	for _, name := range names {
		check, ok := byName[name]
		if !ok {
			if len(available) == 0 {
				return nil, fmt.Errorf("no check named %q; no checks are configured", name)
			}
			return nil, fmt.Errorf("no check named %q; configured checks: %s",
				name, strings.Join(available, ", "))
		}
		selected = append(selected, check)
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
