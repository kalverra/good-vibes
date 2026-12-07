// Package cli wires the good-vibes commands. Commands stay thin: argument
// parsing, a call into an internal package, and output.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/quality"
	"github.com/kalverra/good-vibes/internal/ship"
	"github.com/kalverra/good-vibes/internal/tui"
)

// ErrFindings reports that check found errors. main turns it into exit code 1
// without printing another message.
var ErrFindings = errors.New("check found errors")

// ErrNothingClosed reports that a batch `done` closed nothing. The command has
// already printed each problem and the summary line, so main exits 1 quietly.
var ErrNothingClosed = errors.New("nothing closed")

// Command groups keep the root help short and scannable.
const (
	groupFlow  = "flow"
	groupRuns  = "runs"
	groupDocs  = "docs"
	groupSetup = "setup"
)

// App holds the process dependencies commands use, so tests can run against
// temp dirs and a fixed clock.
type App struct {
	Version    string
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Environ    []string
	UserConfig string
	// UserConfigDir and UserCacheDir override the per-user folders uninstall
	// --all removes. Empty uses the folder that holds DefaultUserPath and
	// os.UserCacheDir()/good-vibes.
	UserConfigDir string
	UserCacheDir  string
	Getwd         func() (string, error)
	// Home returns the user's home directory for the user-level skill install.
	// Nil uses os.UserHomeDir. Tests inject a temp home.
	Home func() (string, error)
	Now  func() time.Time
	// Harnesses looks up a harness by configured name with per-harness
	// options. Nil uses the built-in registry.
	Harnesses func(string, harness.Options) (harness.Adapter, error)
	// Preview shows the start screen. Nil opens the Bubble Tea picker when the
	// streams are terminals.
	Preview func(context.Context, tui.PickOptions) (*tui.Selection, error)
	// Interview asks one guided question. Nil opens the Bubble Tea form when
	// the streams are terminals. Tests inject answers.
	Interview func(context.Context, tui.QuestionOptions) (*tui.Answer, error)
	// Land shows the landing screen. Nil opens Bubble Tea when the streams are
	// terminals. Tests inject a fake screen.
	Land func(context.Context, ship.ScreenOptions) (*ship.ScreenResult, error)
	// Ask asks a yes/no question and reports the answer. Nil prompts on the
	// terminal when the streams are terminals. Tests inject an answer.
	Ask func(question string) (bool, error)
	// Discover finds installed harnesses and their models. Nil uses the
	// built-in discovery. Tests inject deterministic results.
	Discover func(context.Context, discover.Options) ([]discover.HarnessInfo, error)
	// Prices fetches model prices. Nil uses models.dev and its cache. Tests
	// inject deterministic results.
	Prices func(context.Context, pricing.Options) (*pricing.Catalog, error)
	// Quality fetches model quality data. Nil uses Artificial Analysis and its
	// cache. Tests inject deterministic results.
	Quality func(context.Context, quality.Options) (*quality.Catalog, error)
	// PublishProvider builds the forge provider for `good-vibes pr` and landing
	// screen PR actions. Nil uses the configured provider (GitHub by default).
	PublishProvider func(config.PublishConfig) (publish.Provider, error)
	// CachePath overrides the discovery cache file. Empty uses the user cache
	// directory. The pricing and quality caches live beside it.
	CachePath string
	// Latest fetches the newest good-vibes release tag for the upgrade notice.
	// Nil uses the real GitHub read. Tests inject deterministic results and a
	// call counter; a nil Environ still turns the notice off.
	Latest func(context.Context) (string, error)
}

// command is the root command plus flag values shared by every subcommand.
type command struct {
	app  App
	dir  string
	sets []string
	// upgradeURL overrides the latest-release endpoint. It is a test seam; an
	// empty value uses the GitHub API.
	upgradeURL string
	// notice carries the upgrade check from the pre-run hook to the post-run
	// hook. Nil means the notice is off for this command.
	notice *upgradeCheck
}

// New builds the root command.
func New(app App) *cobra.Command {
	if app.Stdout == nil {
		app.Stdout = io.Discard
	}
	if app.Stderr == nil {
		app.Stderr = io.Discard
	}
	if app.Getwd == nil {
		app.Getwd = os.Getwd
	}
	if app.Home == nil {
		app.Home = os.UserHomeDir
	}
	if app.Now == nil {
		app.Now = time.Now
	}
	if app.Stdin == nil {
		app.Stdin = os.Stdin
	}
	if app.Harnesses == nil {
		app.Harnesses = harness.Lookup
	}

	cmd := &command{app: app}
	root := &cobra.Command{
		Use:   "good-vibes",
		Short: "A light change flow: propose, design, implement, document",
		Long: "good-vibes keeps changes light: a proposal says why, a design says how,\n" +
			"and docs describe the system as it is now.\n\n" +
			"Agents: run `good-vibes guide` first.",
		Example: `# Start and close a change
good-vibes init
good-vibes propose rate-limit-api
good-vibes accept rate-limit-api --by adam,sam
good-vibes design rate-limit-api
good-vibes implement rate-limit-api
good-vibes done rate-limit-api

# Run it without a person at every step
good-vibes implement rate-limit-api --style orchestrated
good-vibes watch rate-limit-api
good-vibes commit rate-limit-api --per task`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddGroup(
		&cobra.Group{ID: groupFlow, Title: "Change flow"},
		&cobra.Group{ID: groupRuns, Title: "Orchestrated runs"},
		&cobra.Group{ID: groupDocs, Title: "Docs"},
		&cobra.Group{ID: groupSetup, Title: "Setup"},
	)
	root.SetOut(app.Stdout)
	root.SetErr(app.Stderr)
	root.Version = app.Version
	root.PersistentPreRun = func(*cobra.Command, []string) { cmd.beginUpgradeNotice() }
	root.PersistentPostRun = func(*cobra.Command, []string) { cmd.finishUpgradeNotice() }
	root.PersistentFlags().StringVar(&cmd.dir, "dir", "",
		"project directory (default: nearest good-vibes.toml up to the git root, else the current directory)")
	root.PersistentFlags().StringArrayVar(&cmd.sets, "set", nil, "override a config setting as key=value (repeatable)")
	root.AddCommand(
		cmd.initCmd(),
		cmd.updateCmd(),
		cmd.uninstallCmd(),
		cmd.guideCmd(),
		cmd.proposeCmd(),
		cmd.ticketCmd(),
		cmd.designCmd(),
		cmd.consultCmd(),
		cmd.acceptCmd(),
		cmd.statusCmd(),
		cmd.watchCmd(),
		cmd.analyzeCmd(),
		cmd.checkCmd(),
		cmd.fixCmd(),
		cmd.verifyCmd(),
		cmd.docsCmd(),
		cmd.releaseCmd(),
		cmd.doneCmd(),
		cmd.prBodyCmd(),
		cmd.prCmd(),
		cmd.implementCmd(),
		cmd.commitCmd(),
		cmd.signCmd(),
		cmd.hooksCmd(),
		cmd.configCmd(),
		cmd.standardsCmd(),
		cmd.modelsCmd(),
		cmd.herdrCmd(),
		cmd.skillsCmd(),
	)
	for _, sub := range root.Commands() {
		if group, ok := commandGroups[sub.Name()]; ok {
			sub.GroupID = group
		}
	}
	applyReferenceLong(root)
	return root
}

// commandGroups places each top-level command in the root help.
var commandGroups = map[string]string{
	"init":      groupSetup,
	"update":    groupSetup,
	"uninstall": groupSetup,
	"config":    groupSetup,
	"standards": groupSetup,
	"hooks":     groupSetup,
	"models":    groupSetup,
	"herdr":     groupSetup,
	"skills":    groupSetup,
	"guide":     groupFlow,
	"propose":   groupFlow,
	"ticket":    groupFlow,
	"accept":    groupFlow,
	"design":    groupFlow,
	"consult":   groupFlow,
	"implement": groupFlow,
	"status":    groupFlow,
	"check":     groupFlow,
	"fix":       groupFlow,
	"verify":    groupFlow,
	"done":      groupFlow,
	"pr-body":   groupFlow,
	"watch":     groupRuns,
	"analyze":   groupRuns,
	"commit":    groupRuns,
	"sign":      groupRuns,
	"pr":        groupRuns,
	"docs":      groupDocs,
	"release":   groupDocs,
}

// projectDir resolves the project root. --dir always wins. Otherwise it walks
// up from the working directory to the nearest good-vibes.toml, stopping at the
// git top-level, then falls back to the top-level, then the working directory.
// Walking up lets check and the flow commands run from changes/ or a run's
// subfolder and still find the project.
func (c *command) projectDir() (string, error) {
	if c.dir != "" {
		return absoluteDir(c.dir)
	}
	cwd, err := c.app.Getwd()
	if err != nil {
		return "", fmt.Errorf("find working directory: %w", err)
	}
	return projectRoot(cwd), nil
}

// initDir resolves the folder init creates a project in. Unlike projectDir it
// never walks up, because init writes the project where the person ran it.
func (c *command) initDir() (string, error) {
	if c.dir != "" {
		return absoluteDir(c.dir)
	}
	cwd, err := c.app.Getwd()
	if err != nil {
		return "", fmt.Errorf("find working directory: %w", err)
	}
	return cwd, nil
}

// absoluteDir resolves a --dir value to an absolute path.
func absoluteDir(dir string) (string, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve --dir: %w", err)
	}
	return absolute, nil
}

// projectRoot finds the project that owns cwd. Inside a git work tree it walks
// up to the nearest good-vibes.toml and stops at the top-level; a tree with no
// config resolves to the top-level. Outside git the working directory is the
// project.
func projectRoot(cwd string) string {
	repo := gitx.New(cwd)
	if !repo.IsRepo() {
		return cwd
	}
	top, err := repo.Root()
	if err != nil {
		return cwd
	}
	// Git reports a symlink-resolved top-level while the working directory may
	// not be, so resolve both before comparing. Walking the original path keeps
	// command output in the caller's path form, but the containment check stops
	// the walk at the repo. Without it a /var path against /private/var never
	// matches the top-level and climbs into the folder above the repo, where a
	// stray config could be adopted.
	resolvedTop := resolveSymlinks(top)
	for dir := cwd; ; dir = filepath.Dir(dir) {
		resolvedDir := resolveSymlinks(dir)
		if !withinDir(resolvedTop, resolvedDir) {
			return top
		}
		if _, err := os.Stat(filepath.Join(dir, config.ProjectFile)); err == nil {
			return dir
		}
		if resolvedDir == resolvedTop {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return top
		}
	}
}

// withinDir reports whether dir is parent or a folder below it.
func withinDir(parent, dir string) bool {
	rel, err := filepath.Rel(parent, dir)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// resolveSymlinks returns p with symlinks resolved, or p unchanged when it
// cannot be resolved. The fallback keeps a missing path from becoming an
// empty project root.
func resolveSymlinks(p string) string {
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return p
	}
	return resolved
}

// load merges config and enforces min_version. It also returns the project dir.
func (c *command) load() (config.Loaded, string, error) {
	return c.loadProfile("")
}

// loadProfile merges config with an optional profile overlay and enforces
// min_version. It also returns the project dir.
func (c *command) loadProfile(profile string) (config.Loaded, string, error) {
	return c.loadWith(profile, nil)
}

// loadWith merges config plus per-command flag values and an optional profile
// overlay, then enforces min_version. It also returns the project dir.
func (c *command) loadWith(profile string, extra map[string]string) (config.Loaded, string, error) {
	dir, err := c.projectDir()
	if err != nil {
		return config.Loaded{}, "", err
	}
	loaded, err := c.loadFrom(dir, profile, extra)
	if err != nil {
		return config.Loaded{}, "", err
	}
	return loaded, dir, nil
}

// loadFrom merges config rooted at dir, with the current flag values and an
// optional profile overlay, then enforces min_version. Commands that find their
// project root from the working directory, such as verify, load from that root
// so a subdirectory reads the same config as its worktree.
func (c *command) loadFrom(dir, profile string, extra map[string]string) (config.Loaded, error) {
	return c.loadFromLocal(dir, "", profile, extra)
}

// loadFromLocal is loadFrom with an optional folder for the local layer. A run
// worktree uses the main checkout's project folder, which holds the local file
// the gate reads, so a worker's verify sees the same checks.
func (c *command) loadFromLocal(dir, localDir, profile string, extra map[string]string) (config.Loaded, error) {
	flags := make(map[string]string, len(c.sets)+len(extra))
	for _, entry := range c.sets {
		key, value, ok := strings.Cut(entry, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return config.Loaded{}, fmt.Errorf("invalid --set %q: want key=value", entry)
		}
		flags[key] = strings.TrimSpace(value)
	}
	maps.Copy(flags, extra)
	loaded, err := config.Load(config.Options{
		Dir:            dir,
		LocalDir:       localDir,
		UserConfigPath: c.app.UserConfig,
		Environ:        c.app.Environ,
		Flags:          flags,
		Profile:        profile,
	})
	if err != nil {
		return config.Loaded{}, err
	}
	if err := loaded.Config.RequireVersion(c.app.Version); err != nil {
		return config.Loaded{}, err
	}
	return loaded, nil
}

// store returns the change store for a loaded config.
func (c *command) store(loaded config.Loaded, dir string) *change.Store {
	return change.NewStore(loaded.Config.ChangesDir(dir))
}

// change returns an existing change by slug.
func (c *command) change(loaded config.Loaded, dir, slug string) (*change.Change, error) {
	return c.store(loaded, dir).Get(slug)
}

// relative renders a path relative to the project dir for output.
func relative(dir, path string) string {
	rel, err := filepath.Rel(dir, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return path
	}
	return rel
}

// relSlash returns target relative to base in slash form, or "" on error.
func relSlash(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return ""
	}
	return path.Clean(filepath.ToSlash(rel))
}

// writef writes to w and drops the error. A failed write to a terminal or pipe
// is not actionable for a CLI.
func writef(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

// harnessOptions maps the merged config onto one harness's options.
func harnessOptions(cfg config.Config, name string) harness.Options {
	settings := cfg.Harness[name]
	return harness.Options{
		Tiers:         settings.Tiers,
		Command:       settings.Command,
		ReadOnlyAgent: settings.ReadOnlyAgent,
	}
}

// changedFacts returns changed project-relative paths. Outside a repository it
// returns nil, so docs checks fall back to the existing severity.
func (c *command) changedFacts(dir string) (map[string]bool, error) {
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil, nil
	}
	return repo.ChangedFiles()
}
