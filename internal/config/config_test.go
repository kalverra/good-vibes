package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
)

func load(t *testing.T, opts config.Options) config.Loaded {
	t.Helper()
	got, err := config.Load(opts)
	require.NoError(t, err)
	return got
}

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestDefaultUserPathUsesHomeDotConfigOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the ~/.config default is macOS-only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	path, err := config.DefaultUserPath()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".config", "good-vibes", "config.toml"), path)
}

func TestDefaultUserPathUsesXDGOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the XDG override is macOS-only")
	}
	dir := filepath.Join(t.TempDir(), "xdg")
	t.Setenv("XDG_CONFIG_HOME", dir)

	path, err := config.DefaultUserPath()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "good-vibes", "config.toml"), path)
}

func TestLoadDefaults(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, "changes", got.Config.Change.Dir)
	assert.Empty(t, got.Config.Change.BranchPrefix)
	assert.Equal(t, "docs", got.Config.Docs.Root)
	assert.Equal(t, "claude", got.Config.DefaultHarness)
	assert.Equal(t, config.CommitCheckpoint, got.Config.Implement.Commit)
	assert.Equal(t, "task", got.Config.Implement.ReviewerSession)
	assert.Equal(t, config.RunnerHeadless, got.Config.Implement.Runner)
	assert.Equal(t, config.HerdrSplitRight, got.Config.Implement.HerdrSplit)
	assert.False(t, got.Config.Flow.RequireAccept)
	assert.Equal(t, []string{"concept", "decision", "guide", "reference", "runbook"}, got.Config.DocTypeNames())
	assert.Equal(t, "warn", got.Config.Docs.Lint.Existing)
	assert.Equal(t, "error", got.Config.Docs.Lint.Changed)
	assert.Equal(t, "runbook.md", got.Config.Docs.Types["runbook"].Template)
	assert.Equal(t, []string{"Purpose", "Preconditions", "Steps", "Rollback", "Verify"},
		got.Config.Docs.Types["runbook"].RequiredSections)
	assert.Equal(t, config.LayerDefault, got.Origins["change.dir"].Layer)
}

func TestLoadLayersOverride(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	user := filepath.Join(dir, "home", "config.toml")
	write(t, user, "default_harness = \"agy\"\n[change]\ndir = \"specs\"\n")
	write(t, filepath.Join(dir, config.ProjectFile), "[change]\ndir = \"changes\"\n[flow]\nrequire_accept = true\n")
	write(t, filepath.Join(dir, config.LocalFile), "[flow]\nrequire_accept = false\n")

	got := load(t, config.Options{
		Dir:            dir,
		UserConfigPath: user,
		Environ:        []string{"GOOD_VIBES_CHANGE__DIR=env-changes"},
	})

	assert.Equal(t, "env-changes", got.Config.Change.Dir)
	assert.Equal(t, "agy", got.Config.DefaultHarness)
	assert.False(t, got.Config.Flow.RequireAccept)

	assert.Equal(t, config.LayerEnv, got.Origins["change.dir"].Layer)
	assert.Equal(t, "GOOD_VIBES_CHANGE__DIR", got.Origins["change.dir"].File)
	assert.Equal(t, config.LayerUser, got.Origins["default_harness"].Layer)
	assert.Equal(t, config.LayerLocal, got.Origins["flow.require_accept"].Layer)
	assert.Equal(t, config.LayerDefault, got.Origins["change.branch_prefix"].Layer)
	assert.Equal(t, filepath.Join("home", "config.toml"), got.Origins["default_harness"].File)
}

func TestBranchPrefixCanBeOverridden(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[change]\nbranch_prefix = \"gv/\"\n")

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, "gv/", got.Config.Change.BranchPrefix)
	assert.Equal(t, config.LayerProject, got.Origins["change.branch_prefix"].Layer)
}

func TestLoadProjectOriginIsRelative(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "min_version = \"0.1.0\"\n")

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, config.Origin{Layer: config.LayerProject, File: config.ProjectFile}, got.Origins["min_version"])
}

func TestLoadFlagsWin(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got := load(t, config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
		Environ:        []string{"GOOD_VIBES_DOCS__ROOT=env-docs"},
		Flags:          map[string]string{"docs.root": "flag-docs"},
	})

	assert.Equal(t, "flag-docs", got.Config.Docs.Root)
	assert.Equal(t, config.LayerFlag, got.Origins["docs.root"].Layer)
}

func TestLoadHarnessSettings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[harness.claude.tiers]
top = "claude-opus-4-1"
mid = "claude-sonnet-4-5"

[harness.opencode]
readonly_agent = "review"

[harness.generic]
command = ["my-agent", "--prompt", "{prompt}"]
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, "claude-opus-4-1", got.Config.Harness["claude"].Tiers["top"])
	assert.Equal(t, "review", got.Config.Harness["opencode"].ReadOnlyAgent)
	assert.Equal(t, []string{"my-agent", "--prompt", "{prompt}"}, got.Config.Harness["generic"].Command)
	assert.Equal(t, config.LayerProject, got.Origins["harness.claude.tiers.top"].Layer)
	assert.Equal(t, config.LayerProject, got.Origins["harness.generic.command"].Layer)
}

func TestLoadIgnores(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement]
ignore_harnesses = ["agy"]

[harness.claude]
ignore = ["claude-opus-4-1", "claude-sonnet-4-5"]
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, []string{"agy"}, got.Config.Implement.IgnoreHarnesses)
	assert.Equal(t,
		[]string{"claude-opus-4-1", "claude-sonnet-4-5"},
		got.Config.Harness["claude"].Ignore,
	)
	assert.Equal(t, config.LayerProject, got.Origins["implement.ignore_harnesses"].Layer)
	assert.Equal(t, config.LayerProject, got.Origins["harness.claude.ignore"].Layer)
}

func TestLoadReviewPromptSettings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement]
review_context = ["docs/standards.md", "~/universal.md"]

[implement.prompts]
reviewer = "prompts/reviewer.md"
handoff_reviewer = "prompts/handoff-reviewer.md"
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, []string{"docs/standards.md", "~/universal.md"}, got.Config.Implement.ReviewContext)
	assert.Equal(t, "prompts/reviewer.md", got.Config.Implement.Prompts.Reviewer)
	assert.Equal(t, "prompts/handoff-reviewer.md", got.Config.Implement.Prompts.HandoffReviewer)
	assert.Equal(t, config.LayerProject, got.Origins["implement.review_context"].Layer)
	assert.Equal(t, config.LayerProject, got.Origins["implement.prompts.reviewer"].Layer)
}

func TestLoadRejectsBlankReviewContext(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nreview_context = [\"\"]\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.review_context must not contain an empty entry")
}

func TestLoadRejectsUnknownIgnoredHarness(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nignore_harnesses = [\"codex\"]\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown harness \"codex\"")
}

func TestLoadRejectsBlankIgnore(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[harness.claude]\nignore = [\"\"]\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "harness.claude.ignore must not contain an empty entry")
}

func TestLoadAllowsNewDocTypes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(
		t,
		filepath.Join(dir, config.ProjectFile),
		"[docs.types.adr]\ndir = \"adr\"\nrequired_sections = [\"Context\", \"Decision\"]\ntemplate = \"decision.md\"\n",
	)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, "adr", got.Config.Docs.Types["adr"].Dir)
	assert.Equal(t, []string{"Context", "Decision"}, got.Config.Docs.Types["adr"].RequiredSections)
	assert.Equal(t, "decision.md", got.Config.Docs.Types["adr"].Template)
	assert.Equal(t, config.LayerProject, got.Origins["docs.types.adr.dir"].Layer)
}

func TestLoadRejectsBadCommitMode(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\ncommit = \"sometimes\"\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.commit must be")
}

func TestLoadRejectsBadRunner(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nrunner = \"tmux\"\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.runner must be")
}

func TestLoadRejectsBadHerdrSplit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nherdr_split = \"left\"\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.herdr_split must be")
}

func TestLoadRejectsBadUI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nui = \"sparkles\"\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.ui must be")
}

func TestLoadRejectsBadLintLevel(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[docs.lint]\nexisting = \"loud\"\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "docs.lint.existing")
}

func TestLoadRejectsPathsOutsideProject(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		config string
		key    string
	}{
		{name: "empty docs root", config: "[docs]\nroot = \"\"\n", key: "docs.root"},
		{name: "absolute change dir", config: "[change]\ndir = \"/tmp/changes\"\n", key: "change.dir"},
		{name: "escaping type dir", config: "[docs.types.adr]\ndir = \"../adr\"\n", key: "docs.types.adr.dir"},
		{name: "escaping nav", config: "[docs]\nnav = \"../nav.json\"\n", key: "docs.nav"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.config)

			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.key)
		})
	}
}

func TestLoadRejectsUnknownSetting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[flow]\nrequre_accept = true\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), config.ProjectFile)
	assert.Contains(t, err.Error(), "flow.requre_accept")
}

func TestLoadRejectsUnknownEnvSetting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	_, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
		Environ:        []string{"GOOD_VIBES_NOPE=1"},
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "GOOD_VIBES_NOPE")
}

func TestLoadRejectsWrongType(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "min_version = 3\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	require.Error(t, err)
}

func TestLoadRejectsBadTOML(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "this is not toml\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), config.ProjectFile)
}

func TestRequireVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		min     string
		have    string
		wantErr bool
	}{
		{name: "no minimum", min: "", have: "0.1.0"},
		{name: "older binary", min: "0.2.0", have: "0.1.9", wantErr: true},
		{name: "same version", min: "0.2.0", have: "0.2.0"},
		{name: "newer binary", min: "0.2.0", have: "1.0.0"},
		{name: "dev build", min: "9.0.0", have: "dev"},
		{name: "invalid minimum", min: "soon", have: "1.0.0", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := config.Config{MinVersion: tt.min}
			err := cfg.RequireVersion(tt.have)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}
