package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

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
	assert.Equal(t, config.StyleSession, got.Config.Implement.Style)
	assert.Empty(t, got.Config.Implement.Profile)
	assert.Equal(t, "mid", got.Config.Implement.Worker)
	assert.Equal(t, []string{"top"}, got.Config.Implement.Reviewers)
	assert.Equal(t, 3, got.Config.Implement.MaxRounds)
	assert.Equal(t, config.CommitCheckpoint, got.Config.Implement.Commit)
	assert.Equal(t, "task", got.Config.Implement.ReviewerSession)
	assert.Equal(t, config.CadenceChange, got.Config.Implement.ReviewCadence)
	assert.Equal(t, []string{"@default"}, got.Config.Implement.ReviewContext,
		"a fresh install reviews against the built-in standards")
	assert.Equal(t, 1, got.Config.Implement.Teams)
	assert.True(t, got.Config.Implement.Verify.AutoFix, "the built-in fix step is on")
	assert.True(t, got.Config.Implement.Final.Verify.AutoFix)
	assert.True(t, got.Config.Implement.RequireChecks, "a new run needs a project check")
	assert.Equal(t, config.RunnerAuto, got.Config.Implement.Runner)
	assert.Equal(t, config.HerdrSplitRight, got.Config.Implement.HerdrSplit)
	assert.True(t, got.Config.Implement.Closeout.Enabled)
	assert.Empty(t, got.Config.Implement.Closeout.Worker)
	assert.True(t, got.Config.Implement.Closeout.AutoClose)
	assert.Empty(t, got.Config.Implement.Prompts.Closeout)
	assert.Empty(t, got.Config.Implement.PreChecks)
	assert.Equal(t, config.HerdrAppAsk, got.Config.Herdr.App)
	assert.Equal(t, config.PublishProviderGitHub, got.Config.Publish.Provider)
	assert.Equal(t, "origin", got.Config.Publish.Remote)
	assert.True(t, got.Config.Publish.Draft)
	assert.Empty(t, got.Config.Publish.Base)
	assert.False(t, got.Config.Flow.RequireAccept)
	assert.Equal(t, []string{"concept", "decision", "guide", "reference", "runbook"}, got.Config.DocTypeNames())
	assert.Equal(t, "warn", got.Config.Docs.Lint.Existing)
	assert.Equal(t, "error", got.Config.Docs.Lint.Changed)
	assert.Equal(t, 240, got.Config.Docs.Lint.SummaryMax)
	assert.Equal(t, 40, got.Config.Docs.Lint.SummaryMin)
	assert.Equal(t, 25, got.Config.Docs.Lint.AreaMaxLive)
	assert.Equal(t, "warn", got.Config.Docs.Lint.CoversOverlap)
	assert.Equal(t, "warn", got.Config.Docs.Lint.RootDocs)
	assert.Empty(t, got.Config.Docs.Lint.RootDocIgnore)
	assert.Equal(t, "runbook.md", got.Config.Docs.Types["runbook"].Template)
	assert.Equal(t, []string{"Purpose", "Preconditions", "Steps", "Rollback", "Verify"},
		got.Config.Docs.Types["runbook"].RequiredSections)
	assert.True(t, got.Config.Docs.Types["reference"].GenerateFirst,
		"reference docs are generated first by default")
	assert.False(t, got.Config.Docs.Types["runbook"].GenerateFirst)
	assert.Empty(t, got.Config.Docs.AreaNames())
	assert.Equal(t, []string{"architecture", "glossary", "readme"}, got.Config.Docs.HighLevelNames())
	architecture := got.Config.Docs.HighLevel["architecture"]
	assert.Equal(t, "ARCHITECTURE.md", architecture.Path)
	assert.Equal(t, config.GuardFile, architecture.Guard)
	assert.Equal(t, 12, architecture.MaxProseLines)
	assert.Equal(t, 700, architecture.MaxProseWords)
	assert.Zero(t, architecture.MaxEntryWords)
	assert.Equal(t,
		[]string{"Overview", "Code map", "Invariants", "Cross-cutting concerns"},
		architecture.DiagramSections)
	glossary := got.Config.Docs.HighLevel["glossary"]
	assert.Equal(t, "GLOSSARY.md", glossary.Path)
	assert.Equal(t, config.GuardEntries, glossary.Guard)
	assert.Zero(t, glossary.MaxProseLines)
	assert.Zero(t, glossary.MaxProseWords)
	assert.Equal(t, 60, glossary.MaxEntryWords)
	readme := got.Config.Docs.HighLevel["readme"]
	assert.Equal(t, "README.md", readme.Path)
	assert.Empty(t, readme.Template)
	assert.Empty(t, readme.RequiredSections)
	assert.Empty(t, readme.DiagramSections)
	assert.Zero(t, readme.MaxProseLines)
	assert.Zero(t, readme.MaxProseWords)
	assert.Zero(t, readme.MaxEntryWords)
	assert.Equal(t, config.GuardFile, readme.Guard)
	assert.Equal(t, config.LayerDefault, got.Origins["change.dir"].Layer)
}

func TestVerifyAutoFixCanBeTurnedOff(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement.verify]\nauto_fix = false\n")

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.False(t, got.Config.Implement.Verify.AutoFix)
	assert.True(t, got.Config.Implement.Final.Verify.AutoFix,
		"the final gate keeps its own value; the wrapper also reads the per-turn key")
}

func TestRequireChecksLayers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		project   string
		environ   []string
		flags     map[string]string
		profile   string
		want      bool
		wantLayer config.Layer
	}{
		{
			name:      "default",
			want:      true,
			wantLayer: config.LayerDefault,
		},
		{
			name:      "project turns it off",
			project:   "[implement]\nrequire_checks = false\n",
			want:      false,
			wantLayer: config.LayerProject,
		},
		{
			name:      "env turns it back on",
			project:   "[implement]\nrequire_checks = false\n",
			environ:   []string{"GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=true"},
			want:      true,
			wantLayer: config.LayerEnv,
		},
		{
			name:      "flag turns it off",
			flags:     map[string]string{"implement.require_checks": "false"},
			want:      false,
			wantLayer: config.LayerFlag,
		},
		{
			name:      "profile turns it off",
			project:   "[implement.profiles.fast]\nrequire_checks = false\n",
			profile:   "fast",
			want:      false,
			wantLayer: config.LayerProfile,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.project)

			got := load(t, config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
				Environ:        tt.environ,
				Flags:          tt.flags,
				Profile:        tt.profile,
			})

			assert.Equal(t, tt.want, got.Config.Implement.RequireChecks)
			assert.Equal(t, tt.wantLayer, got.Origins["implement.require_checks"].Layer)
		})
	}
}

func TestLoadLayerOverDefaults(t *testing.T) {
	t.Parallel()
	got, err := config.LoadLayer([]byte("[implement]\nmax_rounds = 3\n"), "sample")
	require.NoError(t, err)
	assert.Equal(t, 3, got.Implement.MaxRounds)
	assert.Equal(t, "docs", got.Docs.Root)
}

func TestLoadLayerReportsSyntaxLine(t *testing.T) {
	t.Parallel()
	_, err := config.LoadLayer([]byte("[implement]\nstyle = \n"), "sample")
	require.Error(t, err)
	assert.Regexp(t, `^line 2: `, err.Error())
}

func TestLoadLayerRejectsUnknownSetting(t *testing.T) {
	t.Parallel()
	_, err := config.LoadLayer([]byte("[implement]\nnope = true\n"), "sample")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown setting "implement.nope"`)
	assert.Contains(t, err.Error(), "sample")
}

func TestLoadLayerIgnoresEnvironment(t *testing.T) {
	t.Setenv("GOOD_VIBES_IMPLEMENT__MAX_ROUNDS", "9")
	got, err := config.LoadLayer([]byte("[implement]\nmax_rounds = 3\n"), "sample")
	require.NoError(t, err)
	assert.Equal(t, 3, got.Implement.MaxRounds)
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

func TestLoadReadsLocalLayerFromLocalDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	main := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[change]\ndir = \"project-changes\"\n")
	write(t, filepath.Join(dir, config.LocalFile), "[change]\ndir = \"worktree-changes\"\n")
	write(t, filepath.Join(main, config.LocalFile), "[change]\ndir = \"local-changes\"\n")

	got := load(t, config.Options{
		Dir:            dir,
		LocalDir:       main,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
	})

	assert.Equal(t, "local-changes", got.Config.Change.Dir)
	assert.Equal(t, config.Origin{Layer: config.LayerLocal, File: config.LocalFile},
		got.Origins["change.dir"], "the local file keeps its name even outside the project dir")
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

func TestLoadListFlag(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got := load(t, config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
		Flags: map[string]string{
			"implement.reviewers": `["claude:top", "opencode:mid"]`,
		},
	})

	assert.Equal(t, []string{"claude:top", "opencode:mid"}, got.Config.Implement.Reviewers)
	assert.Equal(t, config.LayerFlag, got.Origins["implement.reviewers"].Layer)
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

func TestLoadTicketSystems(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[tickets.jira]
fetch = ["twg", "context", "jira", "workitem", "{key}"]
url = "https://example.atlassian.net/browse/{key}"
timeout = "5s"
max_bytes = 4096

[tickets.linear]
url = "https://linear.app/example/issue/{key}"
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	jira := got.Config.Tickets["jira"]
	assert.Equal(t, []string{"twg", "context", "jira", "workitem", "{key}"}, jira.Fetch)
	assert.Equal(t, "https://example.atlassian.net/browse/{key}", jira.URL)
	assert.Equal(t, "5s", jira.Timeout)
	assert.Equal(t, 4096, jira.MaxBytes)
	assert.Equal(t, config.LayerProject, got.Origins["tickets.jira.fetch"].Layer)

	linear := got.Config.Tickets["linear"]
	assert.Empty(t, linear.Fetch, "a link-only system may omit fetch")
	assert.Equal(t, config.DefaultTicketTimeout.String(), linear.Timeout,
		"an omitted timeout gets the default")
	assert.Equal(t, config.DefaultTicketMaxBytes, linear.MaxBytes,
		"an omitted max_bytes gets the default")
}

func TestLoadTicketSystemLayers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	user := filepath.Join(dir, "home", "config.toml")
	write(t, user, `
[tickets.jira]
fetch = ["twg", "context", "jira", "workitem", "{key}"]
timeout = "45s"
`)
	write(t, filepath.Join(dir, config.ProjectFile), `
[tickets.jira]
max_bytes = 1000
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: user})

	jira := got.Config.Tickets["jira"]
	assert.Equal(t, []string{"twg", "context", "jira", "workitem", "{key}"}, jira.Fetch,
		"a project table tunes one key without repeating the rest")
	assert.Equal(t, "45s", jira.Timeout)
	assert.Equal(t, 1000, jira.MaxBytes)
	assert.Equal(t, config.LayerUser, got.Origins["tickets.jira.fetch"].Layer)
	assert.Equal(t, config.LayerProject, got.Origins["tickets.jira.max_bytes"].Layer)
}

func TestLoadRejectsBadTicketSystems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "empty fetch element",
			content: "[tickets.jira]\nfetch = [\"twg\", \"\"]\n",
			want:    "tickets.jira.fetch[1] must not be empty",
		},
		{
			name:    "fetch without key",
			content: "[tickets.jira]\nfetch = [\"twg\", \"context\"]\n",
			want:    "tickets.jira.fetch must use {key}",
		},
		{
			name:    "url without key",
			content: "[tickets.jira]\nurl = \"https://example.atlassian.net/browse\"\n",
			want:    "tickets.jira.url must use {key}",
		},
		{
			name:    "url scheme",
			content: "[tickets.jira]\nurl = \"ftp://example.com/{key}\"\n",
			want:    "must be an http or https URL",
		},
		{
			name:    "bad timeout",
			content: "[tickets.jira]\ntimeout = \"soon\"\n",
			want:    "tickets.jira.timeout",
		},
		{
			name:    "zero timeout",
			content: "[tickets.jira]\ntimeout = \"0s\"\n",
			want:    "tickets.jira.timeout must be greater than zero",
		},
		{
			name:    "negative max bytes",
			content: "[tickets.jira]\nmax_bytes = -1\n",
			want:    "tickets.jira.max_bytes must not be negative",
		},
		{
			name:    "bad system name",
			content: "[tickets.Jira]\nfetch = [\"twg\", \"{key}\"]\n",
			want:    "tickets.Jira: system name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.content)
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadLenses(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[lenses.threat-model]
title = "Threat model"
guidance = "docs/lenses/threat-model.md"
stages = ["proposal", "review"]

[lenses.accessibility]
title = "Accessibility"
guidance = "~/lenses/accessibility.md"
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	threat := got.Config.Lenses["threat-model"]
	assert.Equal(t, "Threat model", threat.Title)
	assert.Equal(t, "docs/lenses/threat-model.md", threat.Guidance)
	assert.Equal(t, []string{"proposal", "review"}, threat.Stages)
	assert.Equal(t, config.LayerProject, got.Origins["lenses.threat-model.title"].Layer)

	accessibility := got.Config.Lenses["accessibility"]
	assert.Equal(t, []string{"proposal", "design", "review"}, accessibility.Stages,
		"an omitted stages key means all three")
	assert.Equal(t, config.LayerProject, got.Origins["lenses.accessibility.title"].Layer)
}

func TestLoadRejectsBadLenses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "bad name",
			content: "[lenses.Threat-Model]\ntitle = \"Threat model\"\nguidance = \"docs/lens.md\"\n",
			want:    "lenses.Threat-Model: name must be a lowercase slug",
		},
		{
			name:    "empty title",
			content: "[lenses.threat-model]\ntitle = \"  \"\nguidance = \"docs/lens.md\"\n",
			want:    "lenses.threat-model.title must not be empty",
		},
		{
			name:    "empty guidance",
			content: "[lenses.threat-model]\ntitle = \"Threat model\"\nguidance = \"\"\n",
			want:    "lenses.threat-model.guidance must name a Markdown file",
		},
		{
			name:    "unknown stage",
			content: "[lenses.threat-model]\ntitle = \"Threat model\"\nguidance = \"docs/lens.md\"\nstages = [\"plan\"]\n",
			want:    "lenses.threat-model.stages[0] must be proposal, design, or review",
		},
		{
			name:    "built-in title",
			content: "[lenses.threat-model]\ntitle = \"todo\"\nguidance = \"docs/lens.md\"\n",
			want:    "lenses.threat-model.title \"todo\" is a built-in section name",
		},
		{
			name: "duplicate title",
			content: "[lenses.first]\ntitle = \"Threat model\"\nguidance = \"a.md\"\n\n" +
				"[lenses.second]\ntitle = \"threat model\"\nguidance = \"b.md\"\n",
			want: "lenses.second.title \"threat model\" duplicates lenses.first",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.content)
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

// TestLensesRejectBuiltinSectionTitles pins the exact set of headings a lens
// may not use. Config can import docshape now, so the check itself shares the
// flow's names; this table keeps the boundary honest by listing every name it
// must reject.
func TestLensesRejectBuiltinSectionTitles(t *testing.T) {
	t.Parallel()
	tests := []string{
		"Context",
		"Goals",
		"Goals and non-goals",
		"Decision",
		"Approach",
		"Verification",
		"Risks",
		"TODO",
		"Reviews",
		"Overview",
		"Consequences",
		"Alternatives considered",
		"Implementation notes",
		"Follow-ups",
		"Docs checked",
	}
	require.Len(t, tests, 15)
	for _, title := range tests {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), fmt.Sprintf(
				"[lenses.custom]\ntitle = %q\nguidance = \"docs/lens.md\"\n", title))
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err, "%q must be a built-in section title", title)
			assert.Contains(t, err.Error(), "is a built-in section name")
		})
	}
	for _, title := range []string{"Phases", "Done"} {
		t.Run(title+" allowed", func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), fmt.Sprintf(
				"[lenses.custom]\ntitle = %q\nguidance = \"docs/lens.md\"\n", title))
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.NoError(t, err, "%q is not a flow heading", title)
		})
	}
}

func TestLensStagesOrDefaultCopies(t *testing.T) {
	t.Parallel()
	stages := config.LensConfig{}.StagesOrDefault()
	stages[0] = config.LensStageDesign
	assert.Equal(t, []string{"proposal", "design", "review"}, config.LensConfig{}.StagesOrDefault(),
		"a caller cannot change the default")
}

func TestTicketSystemTimeoutFallsBack(t *testing.T) {
	t.Parallel()
	assert.Equal(t, config.DefaultTicketTimeout, config.TicketSystem{}.TimeoutDuration())
	assert.Equal(t, config.DefaultTicketTimeout, config.TicketSystem{Timeout: "not a duration"}.TimeoutDuration())
	assert.Equal(t, 3*time.Second, config.TicketSystem{Timeout: "3s"}.TimeoutDuration())
	assert.Equal(t, config.DefaultTicketMaxBytes, config.TicketSystem{}.OutputLimit())
	assert.Equal(t, 10, config.TicketSystem{MaxBytes: 10}.OutputLimit())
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
final_worker = "prompts/final-worker.md"
final_reviewer = "prompts/final-reviewer.md"
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, []string{"docs/standards.md", "~/universal.md"}, got.Config.Implement.ReviewContext)
	assert.Equal(t, "prompts/reviewer.md", got.Config.Implement.Prompts.Reviewer)
	assert.Equal(t, "prompts/handoff-reviewer.md", got.Config.Implement.Prompts.HandoffReviewer)
	assert.Equal(t, "prompts/final-worker.md", got.Config.Implement.Prompts.FinalWorker)
	assert.Equal(t, "prompts/final-reviewer.md", got.Config.Implement.Prompts.FinalReviewer)
	assert.Equal(t, config.LayerProject, got.Origins["implement.review_context"].Layer)
	assert.Equal(t, config.LayerProject, got.Origins["implement.prompts.reviewer"].Layer)
	assert.Equal(t, config.LayerProject, got.Origins["implement.prompts.final_reviewer"].Layer)
}

func TestLoadReviewContextReplacesByDefault(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	userPath := filepath.Join(dir, "home", "config.toml")
	write(t, userPath, "[implement]\nreview_context = [\"~/mine.md\"]\n")

	got := load(t, config.Options{Dir: dir, UserConfigPath: userPath})

	assert.Equal(t, []string{"~/mine.md"}, got.Config.Implement.ReviewContext,
		"a list without @inherit replaces the built-in standards")
	assert.Equal(t, []config.Origin{
		{Layer: config.LayerUser, File: filepath.Join("home", "config.toml")},
	}, got.ListOrigins["implement.review_context"])
}

func TestLoadReviewContextInheritsAcrossLayers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	userPath := filepath.Join(dir, "home", "config.toml")
	write(t, userPath, "[implement]\nreview_context = [\"@inherit\", \"~/mine.md\"]\n")
	write(
		t,
		filepath.Join(dir, config.ProjectFile),
		"[implement]\nreview_context = [\"@inherit\", \"docs/extra.md\"]\n",
	)

	got := load(t, config.Options{Dir: dir, UserConfigPath: userPath})

	assert.Equal(t,
		[]string{"@default", "~/mine.md", "docs/extra.md"},
		got.Config.Implement.ReviewContext,
	)
	assert.Equal(t, []config.Origin{
		{Layer: config.LayerDefault},
		{Layer: config.LayerUser, File: filepath.Join("home", "config.toml")},
		{Layer: config.LayerProject, File: config.ProjectFile},
	}, got.ListOrigins["implement.review_context"])
}

func TestLoadReviewContextCanTurnStandardsOff(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nreview_context = []\n")

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Empty(t, got.Config.Implement.ReviewContext)
	assert.Empty(t, got.ListOrigins["implement.review_context"])
}

func TestLoadReviewContextInheritsAnEmptyList(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	userPath := filepath.Join(dir, "home", "config.toml")
	write(t, userPath, "[implement]\nreview_context = []\n")
	write(
		t,
		filepath.Join(dir, config.ProjectFile),
		"[implement]\nreview_context = [\"@inherit\", \"docs/extra.md\"]\n",
	)

	got := load(t, config.Options{Dir: dir, UserConfigPath: userPath})

	assert.Equal(t, []string{"docs/extra.md"}, got.Config.Implement.ReviewContext,
		"@inherit splices in an empty list as well as a populated one")
	assert.Equal(t, []config.Origin{
		{Layer: config.LayerProject, File: config.ProjectFile},
	}, got.ListOrigins["implement.review_context"])
}

func TestLoadProfileReviewContextInherits(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	userPath := filepath.Join(dir, "home", "config.toml")
	write(t, userPath, `
[implement]
review_context = ["@inherit", "~/mine.md"]

[implement.profiles.careful]
review_context = ["@inherit", "docs/extra.md"]
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: userPath, Profile: "careful"})

	assert.Equal(t,
		[]string{"@default", "~/mine.md", "docs/extra.md"},
		got.Config.Implement.ReviewContext,
		"a profile's @inherit keeps the plain list and appends its own files",
	)
	assert.Equal(t,
		[]string{"@inherit", "docs/extra.md"},
		got.Config.Implement.Profiles["careful"].ReviewContext,
		"the saved profile keeps the token that resolves at overlay time",
	)
	assert.Equal(t, []config.Origin{
		{Layer: config.LayerDefault},
		{Layer: config.LayerUser, File: filepath.Join("home", "config.toml")},
		{Layer: config.LayerUser, File: filepath.Join("home", "config.toml")},
	}, got.ListOrigins["implement.review_context"])
}

func TestLoadRejectsBadReviewContextEntries(t *testing.T) {
	t.Parallel()
	const (
		projectLayer = "project: good-vibes.toml"
		profileLayer = "profile: careful"
	)
	cases := []struct {
		name    string
		profile string
		user    string
		project string
		layer   string
		entry   string
	}{
		{
			name:    "plain unknown reserved entry",
			project: "[implement]\nreview_context = [\"@unknown\"]\n",
			layer:   projectLayer,
			entry:   `unknown reserved entry "@unknown"`,
		},
		{
			name:    "plain repeated entry",
			project: "[implement]\nreview_context = [\"@default\", \"@default\"]\n",
			layer:   projectLayer,
			entry:   `lists "@default" twice`,
		},
		{
			name:    "plain repeated inherit",
			project: "[implement]\nreview_context = [\"@inherit\", \"@inherit\"]\n",
			layer:   projectLayer,
			entry:   `lists "@inherit" twice`,
		},
		{
			name:    "plain blank entry",
			project: "[implement]\nreview_context = [\"\"]\n",
			layer:   projectLayer,
			entry:   "must not contain an empty entry",
		},
		{
			name:    "profile unknown reserved entry",
			profile: "careful",
			user:    "[implement.profiles.careful]\nreview_context = [\"@unknown\"]\n",
			layer:   profileLayer,
			entry:   `unknown reserved entry "@unknown"`,
		},
		{
			name:    "profile repeated entry",
			profile: "careful",
			user:    "[implement.profiles.careful]\nreview_context = [\"@default\", \"@default\"]\n",
			layer:   profileLayer,
			entry:   `lists "@default" twice`,
		},
		{
			name:    "profile inherit repeats the plain list entry",
			profile: "careful",
			user: `
[implement]
review_context = ["@default", "x.md"]

[implement.profiles.careful]
review_context = ["@inherit", "x.md"]
`,
			layer: profileLayer,
			entry: `lists "x.md" twice`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			userPath := filepath.Join(dir, "absent.toml")
			if tc.user != "" {
				userPath = filepath.Join(dir, "home", "config.toml")
				write(t, userPath, tc.user)
			}
			if tc.project != "" {
				write(t, filepath.Join(dir, config.ProjectFile), tc.project)
			}

			_, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: userPath,
				Profile:        tc.profile,
			})

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.layer)
			assert.Contains(t, err.Error(), tc.entry)
		})
	}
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
		"[docs.types.adr]\ndir = \"adr\"\nrequired_sections = [\"Context\", \"Decision\"]\ntemplate = \"decision.md\"\n"+
			"max_lines = 250\nmax_spans_per_100_lines = 60\nallowed_fences = [\"mermaid\"]\n"+
			"diagram_sections = [\"Context\"]\nown_map = true\n"+
			"[docs.types.playbook]\ndir = \"playbook\"\ntemplate = \"concept.md\"\n",
	)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, "adr", got.Config.Docs.Types["adr"].Dir)
	assert.Equal(t, []string{"Context", "Decision"}, got.Config.Docs.Types["adr"].RequiredSections)
	assert.Equal(t, "decision.md", got.Config.Docs.Types["adr"].Template)
	assert.Equal(t, 250, got.Config.Docs.Types["adr"].MaxLines)
	assert.Equal(t, 60, got.Config.Docs.Types["adr"].MaxSpansPer100Lines)
	assert.Equal(t, []string{"mermaid"}, got.Config.Docs.Types["adr"].AllowedFences)
	assert.Equal(t, []string{"Context"}, got.Config.Docs.Types["adr"].DiagramSections)
	assert.True(t, got.Config.Docs.Types["adr"].OwnMap)
	assert.True(t, got.Config.Docs.Types["decision"].OwnMap, "decision docs get their own map by default")
	assert.False(t, got.Config.Docs.Types["runbook"].OwnMap)
	assert.Equal(t, 200, got.Config.Docs.Types["runbook"].MaxLines, "built-in types ship with budgets")
	assert.Equal(t, 60, got.Config.Docs.Types["runbook"].MaxSpansPer100Lines)
	assert.Equal(t, []string{"sh", "text", "mermaid"}, got.Config.Docs.Types["runbook"].AllowedFences)
	assert.Empty(t, got.Config.Docs.Types["runbook"].DiagramSections)
	assert.Zero(t, got.Config.Docs.Types["playbook"].MaxLines, "a type with no budget line has no cap")
	assert.Zero(t, got.Config.Docs.Types["playbook"].MaxSpansPer100Lines)
	assert.Empty(t, got.Config.Docs.Types["playbook"].AllowedFences)
	assert.Empty(t, got.Config.Docs.Types["playbook"].DiagramSections)
	assert.Equal(t, config.LayerProject, got.Origins["docs.types.adr.dir"].Layer)
}

func TestLoadRejectsBadDocTypeBudgets(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "negative line cap",
			content: "[docs.types.concept]\nmax_lines = -1\n",
			want:    "docs.types.concept.max_lines must not be negative",
		},
		{
			name:    "negative span cap",
			content: "[docs.types.concept]\nmax_spans_per_100_lines = -1\n",
			want:    "docs.types.concept.max_spans_per_100_lines must not be negative",
		},
		{
			name:    "blank fence language",
			content: "[docs.types.concept]\nallowed_fences = [\"mermaid\", \"\"]\n",
			want:    "docs.types.concept.allowed_fences must not hold a blank entry",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.content)
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadHighLevelDocs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[docs.high_level.architecture]
path = "DESIGN.md"

[docs.high_level.glossary]
path = ""
guard = "off"
max_prose_lines = 4
max_prose_words = 650
max_entry_words = 55
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, "DESIGN.md", got.Config.Docs.HighLevel["architecture"].Path)
	assert.Equal(t, config.GuardFile, got.Config.Docs.HighLevel["architecture"].Guard,
		"an omitted guard defaults to file")
	assert.Empty(t, got.Config.Docs.HighLevel["glossary"].Path, "an empty path turns the doc off")
	assert.Equal(t, config.GuardOff, got.Config.Docs.HighLevel["glossary"].Guard)
	assert.Equal(t, 4, got.Config.Docs.HighLevel["glossary"].MaxProseLines)
	assert.Equal(t, 650, got.Config.Docs.HighLevel["glossary"].MaxProseWords)
	assert.Equal(t, 55, got.Config.Docs.HighLevel["glossary"].MaxEntryWords)
	assert.Equal(t, config.LayerProject, got.Origins["docs.high_level.architecture.path"].Layer)
}

func TestLoadRejectsBadHighLevelDocs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "absolute path",
			content: "[docs.high_level.architecture]\npath = \"/tmp/ARCHITECTURE.md\"\n",
			want:    "must be relative to the project root",
		},
		{
			name:    "escaping path",
			content: "[docs.high_level.architecture]\npath = \"../ARCHITECTURE.md\"\n",
			want:    "must stay inside the project root",
		},
		{
			name:    "unknown guard",
			content: "[docs.high_level.architecture]\npath = \"ARCHITECTURE.md\"\nguard = \"strict\"\n",
			want:    "docs.high_level.architecture.guard must be file, entries, or off",
		},
		{
			name: "duplicate path",
			content: "[docs.high_level.architecture]\npath = \"NOTES.md\"\n" +
				"[docs.high_level.glossary]\npath = \"./NOTES.md\"\n",
			want: "is also used by docs.high_level.architecture",
		},
		{
			name:    "negative prose cap",
			content: "[docs.high_level.architecture]\npath = \"ARCHITECTURE.md\"\nmax_prose_lines = -1\n",
			want:    "docs.high_level.architecture.max_prose_lines must not be negative",
		},
		{
			name:    "negative prose word cap",
			content: "[docs.high_level.architecture]\npath = \"ARCHITECTURE.md\"\nmax_prose_words = -1\n",
			want:    "docs.high_level.architecture.max_prose_words must not be negative",
		},
		{
			name:    "negative entry word cap",
			content: "[docs.high_level.architecture]\npath = \"ARCHITECTURE.md\"\nmax_entry_words = -1\n",
			want:    "docs.high_level.architecture.max_entry_words must not be negative",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.content)
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadGeneratedDocs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[docs.generated.commands-setup]
run = ["go", "run", "./tools/docgen", "commands", "--group", "setup"]
timeout = "30s"

[docs.generated.commands-flow]
run = ["go", "run", "./tools/docgen", "commands", "--group", "flow"]
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t,
		[]string{"go", "run", "./tools/docgen", "commands", "--group", "setup"},
		got.Config.Docs.Generated["commands-setup"].Run)
	assert.Equal(t, "30s", got.Config.Docs.Generated["commands-setup"].Timeout)
	assert.Empty(t, got.Config.Docs.Generated["commands-flow"].Timeout)
	assert.Equal(t, config.DefaultGeneratedTimeout,
		got.Config.Docs.Generated["commands-flow"].TimeoutDuration(),
		"an omitted timeout falls back to the default")
	assert.Equal(t, []string{"commands-flow", "commands-setup"}, got.Config.Docs.GeneratedNames())
	assert.Equal(t, config.LayerProject, got.Origins["docs.generated.commands-setup.run"].Layer)
}

func TestLoadRejectsBadGeneratedDocs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "bad name",
			content: "[docs.generated.Bad]\nrun = [\"true\"]\n",
			want:    "docs.generated.Bad: region name must use lowercase letters, digits, and hyphens",
		},
		{
			name:    "empty run",
			content: "[docs.generated.commands]\nrun = []\n",
			want:    "docs.generated.commands.run must not be empty",
		},
		{
			name:    "empty argument",
			content: "[docs.generated.commands]\nrun = [\"go\", \"\"]\n",
			want:    "docs.generated.commands.run[1] must not be empty",
		},
		{
			name:    "bad timeout",
			content: "[docs.generated.commands]\nrun = [\"true\"]\ntimeout = \"soon\"\n",
			want:    "docs.generated.commands.timeout \"soon\" is not a duration",
		},
		{
			name:    "zero timeout",
			content: "[docs.generated.commands]\nrun = [\"true\"]\ntimeout = \"0s\"\n",
			want:    "docs.generated.commands.timeout must be greater than zero",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.content)
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadVocabs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[docs.names.vocab.flags]
pattern = '^(--[a-z][a-z0-9-]*)'
list = ["printf", "%s\n", "--all"]
match = "prefix"
timeout = "30s"

[docs.names.vocab.config-keys]
pattern = '^((?:change|docs)\.[a-z0-9_.<>-]+)'
list = ["printf", "%s\n", "docs.root"]
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	flags := got.Config.Docs.Names.Vocab["flags"]
	assert.Equal(t, `^(--[a-z][a-z0-9-]*)`, flags.Pattern)
	assert.Equal(t, []string{"printf", "%s\n", "--all"}, flags.List)
	assert.Equal(t, config.VocabMatchPrefix, flags.MatchMode())
	assert.Equal(t, 30*time.Second, flags.TimeoutDuration())

	keys := got.Config.Docs.Names.Vocab["config-keys"]
	assert.Equal(t, config.VocabMatchExact, keys.MatchMode(), "an omitted match is exact")
	assert.Equal(t, config.DefaultVocabTimeout, keys.TimeoutDuration(),
		"an omitted timeout falls back to the default")
	assert.Equal(t, []string{"config-keys", "flags"}, config.SortedVocabNames(got.Config.Docs.Names.Vocab))
	assert.Equal(t, config.LayerProject, got.Origins["docs.names.vocab.flags.pattern"].Layer)
}

func TestLoadRejectsBadVocabs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "bad name",
			content: "[docs.names.vocab.Bad]\npattern = '^(--.*)'\nlist = [\"true\"]\n",
			want:    "docs.names.vocab.Bad: vocabulary name must use lowercase letters, digits, and hyphens",
		},
		{
			name:    "empty pattern",
			content: "[docs.names.vocab.flags]\npattern = \"\"\nlist = [\"true\"]\n",
			want:    "docs.names.vocab.flags.pattern must not be empty",
		},
		{
			name:    "bad regex",
			content: "[docs.names.vocab.flags]\npattern = '^(' \nlist = [\"true\"]\n",
			want:    "docs.names.vocab.flags.pattern \"^(\" is not a regex",
		},
		{
			name:    "empty list",
			content: "[docs.names.vocab.flags]\npattern = '^(--.*)'\nlist = []\n",
			want:    "docs.names.vocab.flags.list must not be empty",
		},
		{
			name:    "empty argument",
			content: "[docs.names.vocab.flags]\npattern = '^(--.*)'\nlist = [\"go\", \"\"]\n",
			want:    "docs.names.vocab.flags.list[1] must not be empty",
		},
		{
			name:    "unknown match",
			content: "[docs.names.vocab.flags]\npattern = '^(--.*)'\nlist = [\"true\"]\nmatch = \"fuzzy\"\n",
			want:    "docs.names.vocab.flags.match must be exact or prefix",
		},
		{
			name:    "bad timeout",
			content: "[docs.names.vocab.flags]\npattern = '^(--.*)'\nlist = [\"true\"]\ntimeout = \"soon\"\n",
			want:    "docs.names.vocab.flags.timeout \"soon\" is not a duration",
		},
		{
			name:    "zero timeout",
			content: "[docs.names.vocab.flags]\npattern = '^(--.*)'\nlist = [\"true\"]\ntimeout = \"0s\"\n",
			want:    "docs.names.vocab.flags.timeout must be greater than zero",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.content)
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadFences(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[docs.fences.toml]
check = ["printf", "%s\n", "ok"]
timeout = "30s"

[docs.fences."c++"]
check = ["true"]
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	toml := got.Config.Docs.Fences["toml"]
	assert.Equal(t, []string{"printf", "%s\n", "ok"}, toml.Check)
	assert.Equal(t, 30*time.Second, toml.TimeoutDuration())

	cpp := got.Config.Docs.Fences["c++"]
	assert.Equal(t, config.DefaultFenceTimeout, cpp.TimeoutDuration(),
		"an omitted timeout falls back to the default")
	assert.Equal(t, []string{"c++", "toml"}, got.Config.Docs.FenceLangs())
	assert.Equal(t, config.LayerProject, got.Origins["docs.fences.toml.check"].Layer)
}

func TestLoadRejectsBadFences(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "upper case language",
			content: "[docs.fences.TOML]\ncheck = [\"true\"]\n",
			want:    "docs.fences.TOML: language must use lowercase letters, digits, underscores, pluses, and hyphens",
		},
		{
			name:    "dotted language",
			content: "[docs.fences.\"go.sh\"]\ncheck = [\"true\"]\n",
			want:    `unknown setting "docs.fences.go.sh.check"`,
		},
		{
			name:    "empty check",
			content: "[docs.fences.toml]\ncheck = []\n",
			want:    "docs.fences.toml.check must not be empty",
		},
		{
			name:    "empty argument",
			content: "[docs.fences.toml]\ncheck = [\"go\", \"\"]\n",
			want:    "docs.fences.toml.check[1] must not be empty",
		},
		{
			name:    "bad timeout",
			content: "[docs.fences.toml]\ncheck = [\"true\"]\ntimeout = \"soon\"\n",
			want:    "docs.fences.toml.timeout \"soon\" is not a duration",
		},
		{
			name:    "zero timeout",
			content: "[docs.fences.toml]\ncheck = [\"true\"]\ntimeout = \"0s\"\n",
			want:    "docs.fences.toml.timeout must be greater than zero",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.content)
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadRejectsBadStyle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nstyle = \"wild\"\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.style must be session or orchestrated")
}

func TestLoadRejectsNegativeMaxRounds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nmax_rounds = -1\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.max_rounds must not be negative")
}

func TestLoadRejectsUnknownFinalEffort(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement.final]\neffort = \"extreme\"\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.final.effort must be low, medium, high, xhigh, or max")
}

func TestValidateEffort(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"low", "medium", "high", "xhigh", "max"}, config.EffortLevels)
	for _, level := range config.EffortLevels {
		require.NoError(t, config.ValidateEffort("role effort", level))
	}
	require.NoError(t, config.ValidateEffort("role effort", ""), "empty means the harness default")
	err := config.ValidateEffort("role effort", "extreme")
	require.Error(t, err)
	assert.Equal(t, "role effort must be low, medium, high, xhigh, or max", err.Error())
}

func TestLoadRejectsNegativeFinalMaxRounds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement.final]\nmax_rounds = -1\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.final.max_rounds must not be negative")
}

func TestLoadFinalConfig(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.final]
worker = "claude:top"
reviewers = ["claude:top"]
max_rounds = 3
effort = "max"
ship = ["merge"]

[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."

[implement.profiles.careful.final]
worker = "claude:fast"
reviewers = ["opencode:mid"]
ship = ["checkout"]
`)
	userPath := filepath.Join(dir, "absent.toml")

	plain, err := config.Load(config.Options{Dir: dir, UserConfigPath: userPath})
	require.NoError(t, err)
	assert.Equal(t, []string{"go test -race ./..."}, plain.Config.Implement.Final.Verify.Commands())
	assert.Equal(t, "claude:top", plain.Config.Implement.Final.Worker)
	assert.Equal(t, []string{"claude:top"}, plain.Config.Implement.Final.Reviewers)
	assert.Equal(t, 3, plain.Config.Implement.Final.MaxRounds)
	assert.Equal(t, "max", plain.Config.Implement.Final.Effort)
	assert.Equal(t, []string{config.ShipMerge}, plain.Config.Implement.Final.Ship)

	profile, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: userPath,
		Profile:        "careful",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"go test -race ./..."}, profile.Config.Implement.Final.Verify.Commands(),
		"an omitted profile key keeps the plain value")
	assert.Equal(t, "claude:fast", profile.Config.Implement.Final.Worker)
	assert.Equal(t, []string{"opencode:mid"}, profile.Config.Implement.Final.Reviewers,
		"a profile's final reviewers override the plain value")
	assert.Equal(t, 3, profile.Config.Implement.Final.MaxRounds)
	assert.Equal(t, []string{config.ShipCheckout}, profile.Config.Implement.Final.Ship,
		"a profile's final ship overrides the plain value")

	assert.Equal(t,
		config.Origin{Layer: config.LayerProfile, File: "careful"},
		profile.Origins["implement.final.worker"],
	)
	assert.Equal(t,
		config.Origin{Layer: config.LayerProfile, File: "careful"},
		profile.Origins["implement.final.reviewers"],
	)
	assert.Equal(t,
		config.Origin{Layer: config.LayerProfile, File: "careful"},
		profile.Origins["implement.final.ship"],
	)
	assert.Equal(t,
		config.Origin{Layer: config.LayerProject, File: config.ProjectFile},
		profile.Origins["implement.final.verify.checks"],
	)
}

func TestLoadFinalDocsPassDefaultsTrue(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	assert.True(t, got.Config.Implement.Final.DocsPass, "the docs pass runs unless a repo turns it off")

	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.final]
docs_pass = false
`)
	off := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	assert.False(t, off.Config.Implement.Final.DocsPass)
}

func TestLoadFinalBlockingDefaults(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	assert.Equal(t, 2, got.Config.Implement.Final.BlockingAfter)
	assert.Equal(t, []string{"Correctness", "Docs"}, got.Config.Implement.Final.LateBlocking)

	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.final]
blocking_after = 4
late_blocking = ["Tests"]
`)
	custom := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	assert.Equal(t, 4, custom.Config.Implement.Final.BlockingAfter)
	assert.Equal(t, []string{"Tests"}, custom.Config.Implement.Final.LateBlocking)
}

func TestLoadRejectsBadFinalBlocking(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile),
		"[implement.final]\nblocking_after = -1\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.final.blocking_after must not be negative")

	write(t, filepath.Join(dir, config.ProjectFile),
		"[implement.final]\nlate_blocking = [\"\"]\n")
	_, err = config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.final.late_blocking must not list an empty category")
}

func TestLoadReviewBlockingDefaults(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	assert.Equal(t, 2, got.Config.Implement.BlockingAfter)
	assert.Equal(t, []string{"Correctness", "Docs"}, got.Config.Implement.LateBlocking)

	write(t, filepath.Join(dir, config.ProjectFile), `
[implement]
blocking_after = 4
late_blocking = ["Tests"]
`)
	custom := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	assert.Equal(t, 4, custom.Config.Implement.BlockingAfter)
	assert.Equal(t, []string{"Tests"}, custom.Config.Implement.LateBlocking)
}

func TestLoadRejectsBadReviewBlocking(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile),
		"[implement]\nblocking_after = -1\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.blocking_after must not be negative")

	write(t, filepath.Join(dir, config.ProjectFile),
		"[implement]\nlate_blocking = [\"\"]\n")
	_, err = config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.late_blocking must not list an empty category")
}

func TestLoadVerifyGateDefaults(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, 5, got.Config.Implement.Verify.MaxFails)
	assert.True(t, got.Config.Implement.Verify.Parallel)
	assert.Empty(t, got.Config.Implement.Verify.Checks)
	assert.Equal(t, 5, got.Config.Implement.Final.Verify.MaxFails,
		"an unset final budget inherits implement.verify")
	assert.Equal(t, config.LayerDefault, got.Origins["implement.verify.max_fails"].Layer)
	assert.Equal(t, config.LayerDefault, got.Origins["implement.verify.parallel"].Layer)
}

func TestLoadVerifyGateLayers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.verify]
max_fails = 4
parallel = false

[implement.verify.env]
GOFLAGS = "-mod=mod"

[[implement.verify.checks]]
name = "lint"
run = "golangci-lint run ./... --fix"
quick = "golangci-lint run ./internal/tui/..."
paths = ["**/*.go", "go.mod"]
fix = true

[implement.profiles.careful.final.verify]
max_fails = 2

[implement.profiles.careful.final.verify.env]
CGO_ENABLED = "0"

[[implement.profiles.careful.final.verify.checks]]
name = "test"
run = "go test ./..."
`)
	userPath := filepath.Join(dir, "absent.toml")

	plain, err := config.Load(config.Options{Dir: dir, UserConfigPath: userPath})
	require.NoError(t, err)
	assert.Equal(t, 4, plain.Config.Implement.Verify.MaxFails)
	assert.False(t, plain.Config.Implement.Verify.Parallel)
	assert.Equal(t, map[string]string{"GOFLAGS": "-mod=mod"}, plain.Config.Implement.Verify.Env)
	require.Len(t, plain.Config.Implement.Verify.Checks, 1)
	assert.Equal(t, config.CheckConfig{
		Name:  "lint",
		Run:   "golangci-lint run ./... --fix",
		Quick: "golangci-lint run ./internal/tui/...",
		Paths: []string{"**/*.go", "go.mod"},
		Fix:   true,
	}, plain.Config.Implement.Verify.Checks[0])
	clone := plain.Config.Implement.Verify.Clone()
	assert.True(t, clone.Checks[0].Fix, "a clone keeps the fixing flag")
	assert.Equal(t, plain.Config.Implement.Verify.Checks, clone.Checks)

	profile, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: userPath,
		Profile:        "careful",
	})
	require.NoError(t, err)
	assert.Equal(t, 4, profile.Config.Implement.Verify.MaxFails, "a profile keeps the plain task gate")
	assert.Equal(t, 2, profile.Config.Implement.Final.Verify.MaxFails)
	assert.Equal(t, map[string]string{"CGO_ENABLED": "0"}, profile.Config.Implement.Final.Verify.Env)
	require.Len(t, profile.Config.Implement.Final.Verify.Checks, 1)
	assert.Equal(t, "test", profile.Config.Implement.Final.Verify.Checks[0].Name)
	assert.Equal(t,
		config.Origin{Layer: config.LayerProfile, File: "careful"},
		profile.Origins["implement.final.verify.checks"],
	)
}

func TestLoadRejectsOldVerifyShape(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "task gate",
			body: "[implement]\nverify = [\"go test ./...\"]\n",
			want: "[[implement.verify.checks]]",
		},
		{
			name: "final gate",
			body: "[implement.final]\nverify = [\"go test -race ./...\"]\n",
			want: "[[implement.final.verify.checks]]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.body)
			_, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadRejectsGateLevelFix(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		body  string
		key   string
		table string
	}{
		{
			name:  "task gate",
			body:  "[implement.verify]\nfix = [\"golangci-lint run ./... --fix\"]\n",
			key:   "implement.verify.fix",
			table: "[[implement.verify.checks]]",
		},
		{
			name:  "final gate",
			body:  "[implement.final.verify]\nfix = [\"gofmt -w .\"]\n",
			key:   "implement.final.verify.fix",
			table: "[[implement.final.verify.checks]]",
		},
		{
			name:  "profile final gate",
			body:  "[implement.profiles.careful.final.verify]\nfix = [\"gofmt -w .\"]\n",
			key:   "implement.profiles.careful.final.verify.fix",
			table: "[[implement.profiles.careful.final.verify.checks]]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.body)
			_, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "project: good-vibes.toml",
				"the error names the config layer")
			assert.Contains(t, err.Error(), tt.key+" is no longer a gate setting")
			assert.Contains(t, err.Error(), tt.table, "the error names the checks table to use")
			assert.Contains(t, err.Error(), "fix = true")
		})
	}
}

func TestLoadRejectsBadVerifyGates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "missing name",
			body: "[implement.verify]\n[[implement.verify.checks]]\nrun = \"true\"\n",
			want: "implement.verify.checks must have a name",
		},
		{
			name: "missing run",
			body: "[implement.verify]\n[[implement.verify.checks]]\nname = \"lint\"\n",
			want: "implement.verify.checks \"lint\" must have a run command",
		},
		{
			name: "duplicate name",
			body: `[implement.verify]
[[implement.verify.checks]]
name = "lint"
run = "true"
[[implement.verify.checks]]
name = "lint"
run = "true"
`,
			want: "implement.verify.checks lists \"lint\" twice",
		},
		{
			name: "bad glob",
			body: `[implement.verify]
[[implement.verify.checks]]
name = "lint"
run = "true"
paths = ["[bad"]
`,
			want: "invalid path pattern",
		},
		{
			name: "zero max fails",
			body: "[implement.verify]\nmax_fails = 0\n",
			want: "implement.verify.max_fails must be at least 1",
		},
		{
			name: "profile bad glob",
			body: `[implement.profiles.careful.final.verify]
[[implement.profiles.careful.final.verify.checks]]
name = "race"
run = "true"
paths = ["[bad"]
`,
			want: "implement.profiles.careful.final.verify.checks \"race\" has invalid path pattern",
		},
		{
			name: "fresh on a task gate",
			body: `[implement.verify]
[[implement.verify.checks]]
name = "race"
run = "go test -race ./..."
fresh = "go clean -testcache && go test -race ./..."
`,
			want: "implement.verify.checks \"race\" sets fresh, which is valid only in a final verify gate",
		},
		{
			name: "fresh_paths on a task gate",
			body: `[implement.verify]
[[implement.verify.checks]]
name = "race"
run = "go test -race ./..."
fresh = "go clean -testcache && go test -race ./..."
fresh_paths = ["**/*.go"]
`,
			want: "implement.verify.checks \"race\" sets fresh, which is valid only in a final verify gate",
		},
		{
			name: "fresh_paths without fresh",
			body: `[implement.final.verify]
[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
fresh_paths = ["**/*.go"]
`,
			want: "implement.final.verify.checks \"race\" sets fresh_paths without fresh",
		},
		{
			name: "bad fresh_paths glob",
			body: `[implement.final.verify]
[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
fresh = "go clean -testcache && go test -race ./..."
fresh_paths = ["[bad"]
`,
			want: "implement.final.verify.checks \"race\" has invalid fresh_paths pattern",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.body)
			_, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestFinalVerifyAcceptsFresh(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `[implement.final.verify]
[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
fresh = "go clean -testcache && go test -race ./..."
fresh_paths = ["**/*_test.go", "testdata/**"]
quick = "go test -race ./internal/gate/"
`)
	loaded, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
	})
	require.NoError(t, err)
	check := loaded.Config.Implement.Final.Verify.Checks[0]
	assert.Equal(t, "go clean -testcache && go test -race ./...", check.Fresh)
	assert.Equal(t, []string{"**/*_test.go", "testdata/**"}, check.FreshPaths)
}

func TestFinalVerifyMaxFailsInherits(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.verify]
max_fails = 3

[implement.final.verify]
max_fails = 0
`)
	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, 3, got.Config.Implement.Verify.MaxFails)
	assert.Equal(t, 3, got.Config.Implement.Final.Verify.MaxFails)
}

func TestFinalVerifyMaxFailsOverrides(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.verify]
max_fails = 3

[implement.final.verify]
max_fails = 7
`)
	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, 3, got.Config.Implement.Verify.MaxFails)
	assert.Equal(t, 7, got.Config.Implement.Final.Verify.MaxFails)
}

func TestLoadFinalShipDefaultsToAsk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	loaded, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
	})
	require.NoError(t, err)
	assert.Equal(t, []string{config.ShipAsk}, loaded.Config.Implement.Final.Ship)
}

func TestLoadFinalShipRecipes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		recipe string
		want   []string
	}{
		{name: "ask", recipe: `["ask"]`, want: []string{config.ShipAsk}},
		{
			name:   "sign then merge",
			recipe: `["sign", "merge"]`,
			want:   []string{config.ShipSign, config.ShipMerge},
		},
		{
			name:   "sign merge push",
			recipe: `["sign", "merge", "push"]`,
			want:   []string{config.ShipSign, config.ShipMerge, config.ShipPush},
		},
		{
			name:   "sign then pr",
			recipe: `["sign", "pr"]`,
			want:   []string{config.ShipSign, config.ShipPR},
		},
		{name: "checkout", recipe: `["checkout"]`, want: []string{config.ShipCheckout}},
		{name: "keep the branch", recipe: `[]`, want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(
				t,
				filepath.Join(dir, config.ProjectFile),
				"[implement.final]\nship = "+tt.recipe+"\n",
			)
			loaded, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
			})
			require.NoError(t, err)
			require.NotNil(t, loaded.Config.Implement.Final.Ship)
			assert.Equal(t, tt.want, loaded.Config.Implement.Final.Ship)
		})
	}
}

func TestLoadRejectsBadFinalShip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		recipe string
		want   string
	}{
		{
			name:   "ask with another step",
			recipe: `["ask", "merge"]`,
			want:   "implement.final.ship ask must be the only step",
		},
		{
			name:   "duplicate step",
			recipe: `["merge", "merge"]`,
			want:   "implement.final.ship lists merge twice",
		},
		{
			name:   "push without merge",
			recipe: `["push"]`,
			want:   "implement.final.ship push must come after merge",
		},
		{
			name:   "sign not first",
			recipe: `["merge", "sign"]`,
			want:   "implement.final.ship sign must come first",
		},
		{
			name:   "merge and pr",
			recipe: `["merge", "pr"]`,
			want:   "implement.final.ship use at most one of merge, checkout, or pr",
		},
		{
			name:   "merge and checkout",
			recipe: `["merge", "checkout"]`,
			want:   "implement.final.ship use at most one of merge, checkout, or pr",
		},
		{
			name:   "unknown step",
			recipe: `["land"]`,
			want:   `implement.final.ship must use ask, sign, merge, checkout, push, or pr, got "land"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(
				t,
				filepath.Join(dir, config.ProjectFile),
				"[implement.final]\nship = "+tt.recipe+"\n",
			)
			_, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadRejectsLegacyFinalLand(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "plain",
			body: "[implement.final]\nland = \"merge\"\n",
			want: "implement.final.land was replaced by implement.final.ship",
		},
		{
			name: "profile",
			body: "[implement.profiles.careful.final]\nland = \"merge\"\n",
			want: "implement.profiles.careful.final.land was replaced by implement.profiles.careful.final.ship",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.body)
			_, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadRejectsBadReviewCadence(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nreview_cadence = \"sometimes\"\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.review_cadence must be change, phase, or task")
}

func TestLoadRejectsTooFewTeams(t *testing.T) {
	t.Parallel()
	for _, teams := range []string{"0", "-1"} {
		t.Run("teams = "+teams, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), "[implement]\nteams = "+teams+"\n")

			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "implement.teams must be at least 1")
		})
	}
}

func TestTeamsLayerOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		project   string
		environ   []string
		flags     map[string]string
		want      int
		wantLayer config.Layer
	}{
		{
			name:      "project file",
			project:   "[implement]\nteams = 3\n",
			want:      3,
			wantLayer: config.LayerProject,
		},
		{
			name:      "env",
			environ:   []string{"GOOD_VIBES_IMPLEMENT__TEAMS=2"},
			want:      2,
			wantLayer: config.LayerEnv,
		},
		{
			name:      "flag beats env",
			environ:   []string{"GOOD_VIBES_IMPLEMENT__TEAMS=2"},
			flags:     map[string]string{"implement.teams": "4"},
			want:      4,
			wantLayer: config.LayerFlag,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.project)

			got := load(t, config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
				Environ:        tt.environ,
				Flags:          tt.flags,
			})

			assert.Equal(t, tt.want, got.Config.Implement.Teams)
			assert.Equal(t, tt.wantLayer, got.Origins["implement.teams"].Layer)
		})
	}
}

func TestLoadRejectsBadProfileValues(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		config string
		want   string
	}{
		{
			name:   "negative max rounds",
			config: "[implement.profiles.careful]\nmax_rounds = -1\n",
			want:   "implement.profiles.careful.max_rounds must not be negative",
		},
		{
			name:   "negative teams",
			config: "[implement.profiles.careful]\nteams = -1\n",
			want:   "implement.profiles.careful.teams must not be negative",
		},
		{
			name:   "negative final max rounds",
			config: "[implement.profiles.careful.final]\nmax_rounds = -1\n",
			want:   "implement.profiles.careful.final.max_rounds must not be negative",
		},
		{
			name:   "bad reviewer session",
			config: "[implement.profiles.careful]\nreviewer_session = \"sometimes\"\n",
			want:   "implement.profiles.careful.reviewer_session must be phase or task",
		},
		{
			name:   "bad review cadence",
			config: "[implement.profiles.careful]\nreview_cadence = \"sometimes\"\n",
			want:   "implement.profiles.careful.review_cadence must be change, phase, or task",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.config)

			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadProfileMergesAcrossLayers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	user := filepath.Join(dir, "home", "config.toml")
	write(t, user, `
[implement.profiles.careful]
worker = "claude:top"
reviewers = ["claude:top", "opencode:mid"]
max_rounds = 5
reviewer_session = "phase"
review_cadence = "task"
teams = 4
review_context = ["docs/standards.md"]

[implement.profiles.careful.prompts]
reviewer = "prompts/reviewer.md"
`)
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.profiles.careful]
max_rounds = 2
teams = 2
reviewers = ["claude:fast"]
`)

	got := load(t, config.Options{
		Dir:            dir,
		UserConfigPath: user,
		Profile:        "careful",
	})

	assert.Equal(t, "careful", got.Config.Implement.Profile)
	assert.Equal(t, "claude:top", got.Config.Implement.Worker)
	assert.Equal(t, []string{"claude:fast"}, got.Config.Implement.Reviewers)
	assert.Equal(t, 2, got.Config.Implement.MaxRounds)
	assert.Equal(t, "phase", got.Config.Implement.ReviewerSession)
	assert.Equal(t, "task", got.Config.Implement.ReviewCadence)
	assert.Equal(t, 2, got.Config.Implement.Teams)
	assert.Equal(t, []string{"docs/standards.md"}, got.Config.Implement.ReviewContext)
	assert.Equal(t, "prompts/reviewer.md", got.Config.Implement.Prompts.Reviewer)

	assert.Equal(t,
		config.Origin{Layer: config.LayerUser, File: filepath.Join("home", "config.toml")},
		got.Origins["implement.profiles.careful.worker"],
	)
	assert.Equal(t,
		config.Origin{Layer: config.LayerProject, File: config.ProjectFile},
		got.Origins["implement.profiles.careful.max_rounds"],
	)
	for _, key := range []string{
		"implement.profile",
		"implement.worker",
		"implement.reviewers",
		"implement.max_rounds",
		"implement.reviewer_session",
		"implement.review_cadence",
		"implement.teams",
		"implement.review_context",
		"implement.prompts.reviewer",
	} {
		assert.Equal(t,
			config.Origin{Layer: config.LayerProfile, File: "careful"},
			got.Origins[key],
			"origin of %s",
			key,
		)
	}
}

func TestLoadProfileLayerOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		project    string
		profile    string
		environ    []string
		flags      map[string]string
		wantRounds int
		wantWorker string
		wantLayer  config.Layer
	}{
		{
			name: "profile beats env",
			project: `
[implement.profiles.careful]
worker = "claude:top"
max_rounds = 2
`,
			profile: "careful",
			environ: []string{
				"GOOD_VIBES_IMPLEMENT__WORKER=claude:fast",
				"GOOD_VIBES_IMPLEMENT__MAX_ROUNDS=9",
			},
			wantRounds: 2,
			wantWorker: "claude:top",
			wantLayer:  config.LayerProfile,
		},
		{
			name: "flag beats profile and env",
			project: `
[implement.profiles.careful]
worker = "claude:top"
max_rounds = 2
`,
			profile: "careful",
			environ: []string{
				"GOOD_VIBES_IMPLEMENT__WORKER=claude:fast",
				"GOOD_VIBES_IMPLEMENT__MAX_ROUNDS=9",
			},
			flags:      map[string]string{"implement.max_rounds": "7"},
			wantRounds: 7,
			wantWorker: "claude:top",
			wantLayer:  config.LayerFlag,
		},
		{
			name: "config selects the profile",
			project: `
[implement]
profile = "careful"

[implement.profiles.careful]
worker = "claude:top"
max_rounds = 2
`,
			environ:    []string{"GOOD_VIBES_IMPLEMENT__MAX_ROUNDS=9"},
			wantRounds: 2,
			wantWorker: "claude:top",
			wantLayer:  config.LayerProfile,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.project)

			got := load(t, config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
				Environ:        tt.environ,
				Flags:          tt.flags,
				Profile:        tt.profile,
			})

			assert.Equal(t, tt.wantRounds, got.Config.Implement.MaxRounds)
			assert.Equal(t, tt.wantWorker, got.Config.Implement.Worker)
			assert.Equal(t, tt.wantLayer, got.Origins["implement.max_rounds"].Layer)
		})
	}
}

func TestLoadUnknownProfile(t *testing.T) {
	t.Parallel()
	t.Run("known profiles are listed", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		write(t, filepath.Join(dir, config.ProjectFile), `
[implement.profiles.careful]
max_rounds = 2

[implement.profiles.fast]
max_rounds = 1
`)

		_, err := config.Load(config.Options{
			Dir:            dir,
			UserConfigPath: filepath.Join(dir, "absent.toml"),
			Profile:        "nope",
		})

		require.Error(t, err)
		assert.Contains(t, err.Error(), `unknown profile "nope"`)
		assert.Contains(t, err.Error(), "careful, fast")
	})

	t.Run("no profiles are defined", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()

		_, err := config.Load(config.Options{
			Dir:            dir,
			UserConfigPath: filepath.Join(dir, "absent.toml"),
			Profile:        "nope",
		})

		require.Error(t, err)
		assert.Contains(t, err.Error(), `unknown profile "nope"`)
		assert.Contains(t, err.Error(), "no profiles are defined")
	})
}

func TestProfileConfigKeysMirrorImplement(t *testing.T) {
	t.Parallel()
	implement := make(map[string]bool)
	for _, key := range tomlLeaves(reflect.TypeFor[config.ImplementConfig](), "") {
		implement[key] = true
	}
	for _, key := range tomlLeaves(reflect.TypeFor[config.ProfileConfig](), "") {
		assert.True(t, implement[key], "implement.%s must exist for ProfileConfig key %s", key, key)
	}
}

// tomlLeaves lists the leaf paths a struct's toml tags describe.
func tomlLeaves(t reflect.Type, prefix string) []string {
	var paths []string
	for field := range t.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("toml"), ",")
		if name == "" || name == "-" {
			continue
		}
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		if field.Type.Kind() == reflect.Struct {
			paths = append(paths, tomlLeaves(field.Type, path)...)
			continue
		}
		paths = append(paths, path)
	}
	return paths
}

func TestLoadRejectsRemovedImplementKeys(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		config string
		key    string
	}{
		{name: "mode", config: "[implement]\nmode = \"balanced\"\n", key: "implement.mode"},
		{name: "worker harness", config: "[implement]\nworker_harness = \"agy\"\n", key: "implement.worker_harness"},
		{
			name:   "modes",
			config: "[implement.modes.review-heavy]\nextends = \"balanced\"\n",
			key:    "implement.modes.review-heavy.extends",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.config)

			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "unknown setting")
			assert.Contains(t, err.Error(), tt.key)
		})
	}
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

func TestLoadRejectsBadHerdrApp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[herdr]\napp = \"maybe\"\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "herdr.app must be ask, on, or off")
}

func TestHerdrAppLayerOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		project   string
		environ   []string
		flags     map[string]string
		want      string
		wantLayer config.Layer
	}{
		{
			name:      "project file",
			project:   "[herdr]\napp = \"on\"\n",
			want:      config.HerdrAppOn,
			wantLayer: config.LayerProject,
		},
		{
			name:      "env",
			environ:   []string{"GOOD_VIBES_HERDR__APP=off"},
			want:      config.HerdrAppOff,
			wantLayer: config.LayerEnv,
		},
		{
			name:      "flag beats env",
			environ:   []string{"GOOD_VIBES_HERDR__APP=off"},
			flags:     map[string]string{"herdr.app": config.HerdrAppOn},
			want:      config.HerdrAppOn,
			wantLayer: config.LayerFlag,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.project)

			got := load(t, config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
				Environ:        tt.environ,
				Flags:          tt.flags,
			})

			assert.Equal(t, tt.want, got.Config.Herdr.App)
			assert.Equal(t, tt.wantLayer, got.Origins["herdr.app"].Layer)
		})
	}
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
	for _, tc := range []struct {
		field string
		key   string
	}{
		{field: "existing", key: "docs.lint.existing"},
		{field: "changed", key: "docs.lint.changed"},
		{field: "covers_overlap", key: "docs.lint.covers_overlap"},
		{field: "root_docs", key: "docs.lint.root_docs"},
	} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, config.ProjectFile), "[docs.lint]\n"+tc.field+" = \"loud\"\n")

		_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

		require.Error(t, err)
		assert.Contains(t, err.Error(), tc.key)
	}
}

func TestLoadRejectsBadRootDocIgnoreGlob(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[docs.lint]\nroot_doc_ignore = [\"[bad\"]\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "docs.lint.root_doc_ignore")
}

func TestLoadRejectsNegativeSummaryMax(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[docs.lint]\nsummary_max = -1\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "docs.lint.summary_max must not be negative")
}

func TestLoadRejectsNegativeSummaryMin(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[docs.lint]\nsummary_min = -1\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "docs.lint.summary_min must not be negative")
}

func TestLoadRejectsNegativeAreaMaxLive(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[docs.lint]\narea_max_live = -1\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "docs.lint.area_max_live must not be negative")
}

func TestLoadDocsNamesDefaults(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, []string{"docs/decisions/**"}, got.Config.Docs.Names.Exclude)
	assert.Empty(t, got.Config.Docs.Names.PathIgnore)
	assert.Equal(t, []string{"changes/**", ".good-vibes/**"}, got.Config.Docs.Names.PathIgnores(""))
	assert.Equal(t, []string{"work/items/**", ".good-vibes/**"}, got.Config.Docs.Names.PathIgnores("work/items"))
}

func TestPathIgnoresUsesExplicitList(t *testing.T) {
	t.Parallel()
	names := config.NamesConfig{PathIgnore: []string{"tmp/**"}}
	assert.Equal(t, []string{"tmp/**"}, names.PathIgnores("changes"))
}

func TestLoadDocsCoverageDefaults(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t,
		[]string{"**/testdata", "**/testdata/**", "vendor/**", "node_modules/**"},
		got.Config.Docs.Coverage.Ignores())
}

func TestLoadAreas(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[docs.areas.herdr]
summary = "The Herdr desktop app and its core."

[docs.areas.runs]
summary = "Orchestrated runs and their worktrees."
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, []string{"herdr", "runs"}, got.Config.Docs.AreaNames())
	assert.Equal(t, "The Herdr desktop app and its core.", got.Config.Docs.Areas["herdr"].Summary)
}

func TestLoadRejectsBadAreas(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		config string
		want   string
	}{
		{
			name:   "name is not a slug",
			config: "[docs.areas.Herdr]\nsummary = \"The app.\"\n",
			want:   "docs.areas.Herdr: area name must use lowercase letters, digits, and hyphens",
		},
		{
			name:   "area map folder is reserved",
			config: "[docs.areas.areas]\nsummary = \"The app.\"\n",
			want:   `docs.areas.areas: area name "areas" is reserved for the decisions folder layout`,
		},
		{
			name:   "replaced folder is reserved",
			config: "[docs.areas.replaced]\nsummary = \"The app.\"\n",
			want:   `docs.areas.replaced: area name "replaced" is reserved for the decisions folder layout`,
		},
		{
			name:   "unsorted folder is reserved",
			config: "[docs.areas.unsorted]\nsummary = \"The app.\"\n",
			want:   `docs.areas.unsorted: area name "unsorted" is reserved for the decisions folder layout`,
		},
		{
			name:   "empty summary",
			config: "[docs.areas.herdr]\nsummary = \"\"\n",
			want:   "docs.areas.herdr.summary must not be empty",
		},
		{
			name:   "multi-line summary",
			config: "[docs.areas.herdr]\nsummary = \"\"\"one\ntwo\"\"\"\n",
			want:   "docs.areas.herdr.summary must be one line",
		},
		{
			name:   "fenced summary",
			config: "[docs.areas.herdr]\nsummary = \"use ```sh```\"\n",
			want:   "docs.areas.herdr.summary holds a code fence",
		},
		{
			name:   "summary over the cap",
			config: "[docs.areas.herdr]\nsummary = \"" + strings.Repeat("a", 241) + "\"\n",
			want:   "docs.areas.herdr.summary is 241 characters, max 240",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tc.config)

			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestCoverageIgnoresUsesDefaults(t *testing.T) {
	t.Parallel()
	assert.Equal(t,
		[]string{"**/testdata", "**/testdata/**", "vendor/**", "node_modules/**"},
		config.CoverageConfig{}.Ignores())
}

func TestCoverageIgnoresUsesExplicitList(t *testing.T) {
	t.Parallel()
	coverage := config.CoverageConfig{Ignore: []string{"tmp/**"}}
	assert.Equal(t, []string{"tmp/**"}, coverage.Ignores())
}

func TestLoadRejectsBadCoverageGlobs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[docs.coverage]\nignore = [\"a/[\"]\n")

	_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "docs.coverage.ignore")
}

func TestLoadRejectsBadNameGlobs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		config string
		key    string
	}{
		{
			name:   "bad exclude glob",
			config: "[docs.names]\nexclude = [\"[\"]\n",
			key:    "docs.names.exclude",
		},
		{
			name:   "bad path ignore glob",
			config: "[docs.names]\npath_ignore = [\"a/[\"]\n",
			key:    "docs.names.path_ignore",
		},
		{
			name:   "empty path ignore",
			config: "[docs.names]\npath_ignore = [\"\"]\n",
			key:    "docs.names.path_ignore",
		},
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
		{name: "vcs dev build", min: "9.0.0", have: "dev-bb781e028b5b"},
		{
			name: "pseudo-version above minimum",
			min:  "0.2.0",
			have: "v0.2.1-0.20261201195411-bb781e028b5b",
		},
		{
			name:    "pseudo-version of an older base",
			min:     "0.3.0",
			have:    "v0.2.1-0.20261201195411-bb781e028b5b",
			wantErr: true,
		},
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

func TestRequireVersionMessage(t *testing.T) {
	t.Parallel()
	cfg := config.Config{MinVersion: "0.4.0"}

	err := cfg.RequireVersion("0.3.2")

	require.Error(t, err)
	assert.Equal(t,
		"this repo needs good-vibes 0.4.0 or newer (min_version in good-vibes.toml); "+
			"you have 0.3.2. Upgrade good-vibes, then run good-vibes update",
		err.Error())
}

func TestReleaseVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		have string
		want string
		ok   bool
	}{
		{name: "tag", have: "v0.4.2", want: "v0.4.2", ok: true},
		{name: "bare version", have: "0.4.2", want: "v0.4.2", ok: true},
		{name: "dev", have: "dev"},
		{name: "vcs dev", have: "dev-bb781e028b5b"},
		{name: "pseudo-version", have: "v0.0.0-20261201-abc123"},
		{name: "build metadata", have: "v0.4.2+dirty"},
		{name: "shorthand", have: "v1.2"},
		{name: "empty", have: ""},
		{name: "garbage", have: "soon"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := config.ReleaseVersion(tt.have)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReleaseFloor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		have string
		want string
		ok   bool
	}{
		{name: "patch floor", have: "v0.4.2", want: "0.4.0", ok: true},
		{name: "bare version", have: "0.4.2", want: "0.4.0", ok: true},
		{name: "zero minor", have: "v1.0.0", want: "1.0.0", ok: true},
		{name: "dev", have: "dev"},
		{name: "pseudo-version", have: "v0.0.0-20261201-abc123"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := config.ReleaseFloor(tt.have)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSetUserKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		missing bool
		content string
		want    string
		wantErr string
	}{
		{
			name:    "no file",
			missing: true,
			want:    "[herdr]\napp = \"on\"\n",
		},
		{
			name:    "no table",
			content: "default_harness = \"agy\"\n",
			want:    "default_harness = \"agy\"\n\n[herdr]\napp = \"on\"\n",
		},
		{
			name:    "table without key",
			content: "[herdr]\n",
			want:    "[herdr]\napp = \"on\"\n",
		},
		{
			name:    "table with comment and no key",
			content: "[herdr]\n# turn this on\n",
			want:    "[herdr]\n# turn this on\napp = \"on\"\n",
		},
		{
			name:    "table with key",
			content: "[herdr]\napp = \"off\"\n",
			want:    "[herdr]\napp = \"on\"\n",
		},
		{
			name: "comments and order kept",
			content: "# my config\n" +
				"default_harness = \"agy\"\n\n" +
				"[implement]\n" +
				"# tuned by hand\n" +
				"max_rounds = 3\n\n" +
				"[herdr]\n" +
				"# turn this on to use the panel\n" +
				"app = \"ask\"\n",
			want: "# my config\n" +
				"default_harness = \"agy\"\n\n" +
				"[implement]\n" +
				"# tuned by hand\n" +
				"max_rounds = 3\n\n" +
				"[herdr]\n" +
				"# turn this on to use the panel\n" +
				"app = \"on\"\n",
		},
		{
			name:    "key in another table is left alone",
			content: "[implement]\napp = \"off\"\n\n[herdr]\n",
			want:    "[implement]\napp = \"off\"\n\n[herdr]\napp = \"on\"\n",
		},
		{
			name:    "keeps trailing comment",
			content: "[herdr]\napp = \"off\" # set by the setup command\n",
			want:    "[herdr]\napp = \"on\" # set by the setup command\n",
		},
		{
			name:    "no trailing newline",
			content: "[herdr]\napp = \"off\"",
			want:    "[herdr]\napp = \"on\"\n",
		},
		{
			name:    "top-level dotted key refused",
			content: "herdr.app = \"on\"\n",
			wantErr: "add this by hand",
		},
		{
			name:    "top-level inline table refused",
			content: "herdr = { app = \"on\" }\n",
			wantErr: "add this by hand",
		},
		{
			name:    "subtable refused",
			content: "[herdr.app]\nvalue = 1\n",
			wantErr: "add this by hand",
		},
		{
			name:    "array of tables refused",
			content: "[[herdr]]\napp = \"on\"\n",
			wantErr: "add this by hand",
		},
		{
			name:    "dotted key inside the table refused",
			content: "[herdr]\napp.name = \"on\"\n",
			wantErr: "add this by hand",
		},
		{
			name:    "inline table value refused",
			content: "[herdr]\napp = { name = \"on\" }\n",
			wantErr: "add this by hand",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "nested", "config.toml")
			if !tt.missing {
				write(t, path, tt.content)
			}

			err := config.SetUserKey(path, "herdr.app", config.HerdrAppOn)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)

			data, readErr := os.ReadFile(path) //nolint:gosec // the test reads the temp file it just wrote
			require.NoError(t, readErr)
			assert.Equal(t, tt.want, string(data))
		})
	}
}

func TestLoadPreChecksMergesLayers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	userPath := filepath.Join(dir, "user.toml")
	write(t, userPath, `
[implement.pre_checks.build]
run = "go build ./..."
remedy = "Fix the build errors."
timeout = "5s"

[implement.pre_checks.tools]
run = "test -x ./tools/check"
remedy = "Install the repo tools."
`)
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.pre_checks.build]
timeout = "2s"
disabled = true

[implement.pre_checks.lint]
run = "test -f .lint"
remedy = "Add .lint."
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: userPath})
	checks := got.Config.Implement.PreChecks
	require.Len(t, checks, 3)

	build := checks["build"]
	assert.True(t, build.Disabled)
	assert.Equal(t, "go build ./...", build.Run,
		"a same-name project entry keeps leaves it does not set")
	assert.Equal(t, "Fix the build errors.", build.Remedy)
	assert.Equal(t, "2s", build.Timeout, "a same-name project entry overrides the leaves it sets")
	assert.Equal(t, 2*time.Second, build.TimeoutDuration())
	assert.Equal(t, "test -x ./tools/check", checks["tools"].Run)
	assert.Equal(t, "test -f .lint", checks["lint"].Run)

	assert.Equal(t,
		config.Origin{Layer: config.LayerUser, File: "user.toml"},
		got.Origins["implement.pre_checks.build.run"],
	)
	assert.Equal(t,
		config.Origin{Layer: config.LayerProject, File: config.ProjectFile},
		got.Origins["implement.pre_checks.build.disabled"],
	)
	assert.Equal(t,
		config.Origin{Layer: config.LayerProject, File: config.ProjectFile},
		got.Origins["implement.pre_checks.lint.run"],
	)
	assert.Equal(t, []string{"build", "lint", "tools"}, config.SortedPreCheckNames(checks))
}

func TestLoadPreCheckValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "bad name",
			content: "[implement.pre_checks.bad_name]\nrun = \"true\"\nremedy = \"fix it\"\n",
			want:    "implement.pre_checks.bad_name: name must be a lowercase slug",
		},
		{
			name:    "missing run",
			content: "[implement.pre_checks.focus]\nremedy = \"fix it\"\n",
			want:    "implement.pre_checks.focus.run must not be empty",
		},
		{
			name:    "blank run",
			content: "[implement.pre_checks.focus]\nrun = \"  \"\nremedy = \"fix it\"\n",
			want:    "implement.pre_checks.focus.run must not be empty",
		},
		{
			name:    "missing remedy",
			content: "[implement.pre_checks.focus]\nrun = \"true\"\n",
			want:    "implement.pre_checks.focus.remedy must not be empty",
		},
		{
			name:    "bad timeout",
			content: "[implement.pre_checks.focus]\nrun = \"true\"\nremedy = \"fix it\"\ntimeout = \"soon\"\n",
			want:    "implement.pre_checks.focus.timeout \"soon\" is not a duration",
		},
		{
			name:    "zero timeout",
			content: "[implement.pre_checks.focus]\nrun = \"true\"\nremedy = \"fix it\"\ntimeout = \"0s\"\n",
			want:    "implement.pre_checks.focus.timeout must be greater than zero",
		},
		{
			name:    "negative timeout",
			content: "[implement.pre_checks.focus]\nrun = \"true\"\nremedy = \"fix it\"\ntimeout = \"-1s\"\n",
			want:    "implement.pre_checks.focus.timeout must be greater than zero",
		},
		{
			name: "each_turn timeout over the cap",
			content: "[implement.pre_checks.focus]\nrun = \"true\"\nremedy = \"fix it\"\n" +
				"each_turn = true\ntimeout = \"30s\"\n",
			want: "implement.pre_checks.focus.timeout \"30s\" exceeds the 5s cap for an each_turn check",
		},
		{
			name: "each_turn repeats a verify command with different spacing",
			content: "[implement.pre_checks.focus]\nrun = \"go  test ./...\"\nremedy = \"fix it\"\n" +
				"each_turn = true\n\n[[implement.verify.checks]]\nname = \"test\"\nrun = \"go test ./...\"\n",
			want: "implement.pre_checks.focus.run \"go  test ./...\" repeats the implement.verify check \"test\"",
		},
		{
			name: "each_turn repeats a final gate command",
			content: "[implement.pre_checks.focus]\nrun = \"go test ./...\"\nremedy = \"fix it\"\n" +
				"each_turn = true\n\n[[implement.final.verify.checks]]\nname = \"final-test\"\nrun = \"go test  ./...\"\n",
			want: "implement.pre_checks.focus.run \"go test ./...\" repeats the implement.final.verify check \"final-test\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.content)
			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoadDisabledPreCheckNeedsNoCommand(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), "[implement.pre_checks.focus]\ndisabled = true\n")

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.True(t, got.Config.Implement.PreChecks["focus"].Disabled)
}

func TestLoadPreCheckLimitsApplyOnlyToEachTurn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.pre_checks.focus]
run = "go  test ./..."
remedy = "fix it"
timeout = "30s"

[[implement.verify.checks]]
name = "test"
run = "go test ./..."

[[implement.final.verify.checks]]
name = "final-test"
run = "go test ./..."
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	check := got.Config.Implement.PreChecks["focus"]
	assert.False(t, check.EachTurn)
	assert.Equal(t, 30*time.Second, check.TimeoutDuration(),
		"a start-only check keeps its long timeout and its duplicate command")
}

func TestLoadEachTurnPreCheckDefaultsToTheCap(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.pre_checks.focus]
run = "focus"
remedy = "Open the gate."
each_turn = true
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	check := got.Config.Implement.PreChecks["focus"]
	assert.True(t, check.EachTurn)
	assert.Equal(t, config.MaxEachTurnTimeout, check.TimeoutDuration())
}

func TestDefaultsSuggestCadence(t *testing.T) {
	t.Parallel()
	cfg, err := config.Defaults()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"low":    config.CadenceChange,
		"medium": config.CadencePhase,
		"high":   config.CadencePhase,
	}, cfg.Implement.Suggest.Cadence)
	assert.Equal(t, 2, cfg.Implement.Suggest.DeferLimit)
}

func TestKeysListsSchema(t *testing.T) {
	t.Parallel()
	keys, err := config.Keys()
	require.NoError(t, err)
	assert.Contains(t, keys, "implement.style")
	assert.Contains(t, keys, "implement.pair")
	assert.Contains(t, keys, "implement.pairs.*.worker")
	assert.Contains(t, keys, "implement.pairs.*.reviewers")
	assert.Contains(t, keys, "implement.rating_pairs.*")
	assert.Contains(t, keys, "implement.profiles.*.pair")
	assert.Contains(t, keys, "implement.complexity.*.max_rounds")
	assert.Contains(t, keys, "implement.risk.*.review_cadence")
	assert.Contains(t, keys, "implement.risk.*.final.max_rounds")
	assert.Contains(t, keys, "implement.suggest.cadence.*")
	assert.Contains(t, keys, "implement.suggest.defer_limit")
	assert.Contains(t, keys, "implement.closeout.enabled")
	assert.Contains(t, keys, "implement.closeout.worker")
	assert.Contains(t, keys, "implement.closeout.auto_close")
	assert.Contains(t, keys, "implement.pre_checks.*.run")
	assert.Contains(t, keys, "implement.pre_checks.*.remedy")
	assert.Contains(t, keys, "implement.pre_checks.*.timeout")
	assert.Contains(t, keys, "implement.pre_checks.*.disabled")
	assert.Contains(t, keys, "implement.prompts.closeout")
	assert.Contains(t, keys, "tickets.*.fetch")
	assert.Contains(t, keys, "docs.generated.*.run")
	assert.Contains(t, keys, "docs.fences.*.check")
	assert.Contains(t, keys, "docs.fences.*.timeout")
	assert.Contains(t, keys, "docs.names.vocab.*.pattern")
	assert.Contains(t, keys, "docs.types.*.max_lines")
	assert.Contains(t, keys, "docs.types.*.max_spans_per_100_lines")
	assert.Contains(t, keys, "docs.types.*.allowed_fences")
	assert.Contains(t, keys, "docs.types.*.diagram_sections")
	assert.Contains(t, keys, "docs.types.*.own_map")
	assert.Contains(t, keys, "docs.areas.*.summary")
}

func TestSetUserKeyRejectsBareKey(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")

	err := config.SetUserKey(path, "herdr", config.HerdrAppOn)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "must be table.name")
}

func TestSetUserKeyWritesLoadableConfig(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	user := filepath.Join(dir, "config.toml")
	write(t, user, "# keep me\n[implement]\nmax_rounds = 3\n")

	require.NoError(t, config.SetUserKey(user, "herdr.app", config.HerdrAppOn))

	got := load(t, config.Options{Dir: t.TempDir(), UserConfigPath: user})
	assert.Equal(t, config.HerdrAppOn, got.Config.Herdr.App)
	assert.Equal(t, 3, got.Config.Implement.MaxRounds)
	assert.Equal(t, config.LayerUser, got.Origins["herdr.app"].Layer)
}

func TestLoadPairsAndRatingConfig(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.pairs.fast]
worker = "claude:mid"
reviewers = ["claude:top"]

[implement.pairs.deep]
worker = "codex:top"
reviewers = []

[implement.rating_pairs]
low = "fast"
high = "deep"

[implement.complexity.low]
max_rounds = 1

[implement.complexity.high]
max_rounds = 4

[implement.risk.medium]
review_cadence = "phase"

[implement.risk.high]
review_cadence = "task"

[implement.risk.high.final]
worker = "top"
max_rounds = 3
ship = ["sign", "merge"]
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})

	assert.Equal(t, map[string]config.PairConfig{
		"fast": {Worker: "claude:mid", Reviewers: []string{"claude:top"}},
		"deep": {Worker: "codex:top", Reviewers: []string{}},
	}, got.Config.Implement.Pairs)
	assert.Equal(t, map[string]string{"low": "fast", "high": "deep"}, got.Config.Implement.RatingPairs)

	assert.Equal(t, map[string]config.ComplexityConfig{
		"low":  {MaxRounds: 1},
		"high": {MaxRounds: 4},
	}, got.Config.Implement.Complexity)

	medRisk := got.Config.Implement.Risk["medium"]
	assert.Equal(t, config.CadencePhase, medRisk.ReviewCadence)

	highRisk := got.Config.Implement.Risk["high"]
	assert.Equal(t, config.CadenceTask, highRisk.ReviewCadence)
	assert.Equal(t, config.RiskFinalConfig{
		Worker:    "top",
		MaxRounds: 3,
		Ship:      []string{config.ShipSign, config.ShipMerge},
	}, highRisk.Final)
}

func TestLoadPairsMergeByLayer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	user := filepath.Join(dir, "home", "config.toml")
	write(t, user, `
[implement.pairs.fast]
worker = "claude:fast"
reviewers = ["claude:top"]

[implement.pairs.deep]
worker = "codex:top"

[implement.complexity.low]
max_rounds = 1

[implement.risk.low]
review_cadence = "phase"

[implement.risk.high.final]
worker = "mid"
max_rounds = 2
`)
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.pairs.fast]
worker = "claude:mid"

[implement.risk.high]
review_cadence = "task"

[implement.risk.high.final]
worker = "opencode:top"
`)
	write(t, filepath.Join(dir, config.LocalFile), `
[implement.pairs.fast]
reviewers = []
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: user})

	assert.Equal(t, config.PairConfig{
		Worker:    "claude:mid",
		Reviewers: []string{},
	}, got.Config.Implement.Pairs["fast"], "a higher layer overrides one pair key at a time")
	assert.Equal(t, config.PairConfig{
		Worker: "codex:top",
	}, got.Config.Implement.Pairs["deep"], "an inherited pair keeps its values")

	assert.Equal(t, config.ComplexityConfig{MaxRounds: 1}, got.Config.Implement.Complexity["low"])
	assert.Equal(t, config.CadenceTask, got.Config.Implement.Risk["high"].ReviewCadence)
	assert.Equal(t, config.RiskFinalConfig{
		Worker:    "opencode:top",
		MaxRounds: 2,
	}, got.Config.Implement.Risk["high"].Final)
}

func TestLoadProfilePairOverlaysRunPair(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.pairs.deep]
worker = "claude:top"
reviewers = ["claude:top"]

[implement.profiles.steady]
pair = "deep"
`)

	got := load(t, config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
		Profile:        "steady",
	})

	assert.Equal(t, "deep", got.Config.Implement.Pair)
	assert.Equal(t, config.LayerProfile, got.Origins["implement.pair"].Layer)
}

func TestLoadRejectsRemovedRatingKeys(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		config string
	}{
		{
			name: "complexity worker",
			config: `
[implement.complexity.high]
worker = "claude:top"
`,
		},
		{
			name: "risk reviewers",
			config: `
[implement.risk.high]
reviewers = ["claude:top"]
`,
		},
		{
			name: "risk final reviewers",
			config: `
[implement.risk.high.final]
reviewers = ["claude:top"]
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tc.config)

			_, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "moved to implement.pairs and implement.rating_pairs")
		})
	}
}

func TestLoadRejectsBadComplexityAndRiskConfig(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		config string
		want   string
	}{
		{
			name: "unknown complexity level",
			config: `
[implement.complexity.epic]
max_rounds = 2
`,
			want: `implement.complexity.epic must be low, medium, or high, got "epic"`,
		},
		{
			name: "unknown rating_pairs level",
			config: `
[implement.pairs.fast]
worker = "claude:mid"

[implement.rating_pairs]
epic = "fast"
`,
			want: `implement.rating_pairs.epic must be low, medium, or high, got "epic"`,
		},
		{
			name: "rating_pairs names no pair",
			config: `
[implement.pairs.fast]
worker = "claude:mid"

[implement.rating_pairs]
high = "deep"
`,
			want: `implement.rating_pairs.high names "deep", which is not in implement.pairs`,
		},
		{
			name: "pair worker empty",
			config: `
[implement.pairs.fast]
reviewers = ["claude:top"]
`,
			want: `implement.pairs.fast.worker must not be empty`,
		},
		{
			name: "profile pair names no pair",
			config: `
[implement.profiles.steady]
pair = "deep"
`,
			want: `implement.profiles.steady.pair names "deep", which is not in implement.pairs`,
		},
		{
			name: "negative complexity max_rounds",
			config: `
[implement.complexity.low]
max_rounds = -1
`,
			want: `implement.complexity.low.max_rounds must not be negative`,
		},
		{
			name: "unknown risk level",
			config: `
[implement.risk.critical]
review_cadence = "task"
`,
			want: `implement.risk.critical must be low, medium, or high, got "critical"`,
		},
		{
			name: "invalid risk review_cadence",
			config: `
[implement.risk.high]
review_cadence = "hourly"
`,
			want: `implement.risk.high.review_cadence must be change, phase, or task, got "hourly"`,
		},
		{
			name: "negative risk final max_rounds",
			config: `
[implement.risk.high.final]
max_rounds = -2
`,
			want: `implement.risk.high.final.max_rounds must not be negative`,
		},
		{
			name: "unknown suggest cadence level",
			config: `
[implement.suggest.cadence]
critical = "task"
`,
			want: `implement.suggest.cadence.critical must be low, medium, or high, got "critical"`,
		},
		{
			name: "invalid suggest cadence",
			config: `
[implement.suggest.cadence]
high = "hourly"
`,
			want: `implement.suggest.cadence.high must be change, phase, or task, got "hourly"`,
		},
		{
			name: "negative suggest defer_limit",
			config: `
[implement.suggest]
defer_limit = -1
`,
			want: `implement.suggest.defer_limit must not be negative`,
		},
		{
			name: "invalid risk final ship",
			config: `
[implement.risk.high.final]
ship = ["push"]
`,
			want: `implement.risk.high.final.ship push must come after merge`,
		},
		{
			name: "invalid risk final verify check",
			config: `
[[implement.risk.medium.final.verify.checks]]
name = "test"
run = ""
`,
			want: `implement.risk.medium.final.verify.checks "test" must have a run command`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.config)

			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestCloseoutAutoCloseOverride(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[implement.closeout]
auto_close = false
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	assert.True(t, got.Config.Implement.Closeout.Enabled)
	assert.False(t, got.Config.Implement.Closeout.AutoClose)
	assert.Equal(t, config.LayerProject, got.Origins["implement.closeout.auto_close"].Layer)
}

func TestPublishConfigAndShipPR(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, config.ProjectFile), `
[publish]
provider = ""
remote = "upstream"
draft = false
base = "develop"

[implement.final]
ship = ["pr"]
`)

	got := load(t, config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
	assert.Empty(t, got.Config.Publish.Provider)
	assert.Equal(t, "upstream", got.Config.Publish.Remote)
	assert.False(t, got.Config.Publish.Draft)
	assert.Equal(t, "develop", got.Config.Publish.Base)
	assert.Equal(t, []string{config.ShipPR}, got.Config.Implement.Final.Ship)
	assert.Equal(t, config.LayerProject, got.Origins["publish.remote"].Layer)
	assert.Equal(t, config.LayerProject, got.Origins["implement.final.ship"].Layer)
}

func TestLoadRejectsBadPublishConfig(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		config string
		want   string
	}{
		{
			name: "unknown provider",
			config: `
[publish]
provider = "gitlab"
`,
			want: `publish.provider must be github or empty, got "gitlab"`,
		},
		{
			name: "empty remote",
			config: `
[publish]
remote = ""
`,
			want: `publish.remote must not be empty`,
		},
		{
			name: "whitespace in remote",
			config: `
[publish]
remote = "my origin"
`,
			want: `publish.remote must not contain whitespace`,
		},
		{
			name: "whitespace in base",
			config: `
[publish]
base = "main branch"
`,
			want: `publish.base must not contain whitespace`,
		},
		{
			name: "invalid final ship",
			config: `
[implement.final]
ship = ["push"]
`,
			want: `implement.final.ship push must come after merge`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, config.ProjectFile), tt.config)

			_, err := config.Load(config.Options{Dir: dir, UserConfigPath: filepath.Join(dir, "absent.toml")})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestDefaultsHasBuiltInDocTypes(t *testing.T) {
	t.Parallel()
	cfg, err := config.Defaults()
	require.NoError(t, err)
	for _, name := range []string{"concept", "guide", "runbook", "reference", "decision"} {
		assert.Contains(t, cfg.Docs.Types, name)
	}
	assert.True(t, cfg.Docs.Types["reference"].GenerateFirst)
}

func TestChecksFrom(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		project string
		local   string
		want    []config.Origin
	}{
		{
			name: "neither gate has a check",
		},
		{
			name: "the local file supplies the verify gate",
			local: `
[[implement.verify.checks]]
name = "test"
run = "go test ./..."
`,
			want: []config.Origin{{Layer: config.LayerLocal, File: config.LocalFile}},
		},
		{
			name: "each file supplies one gate",
			project: `
[[implement.verify.checks]]
name = "test"
run = "go test ./..."
`,
			local: `
[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
`,
			want: []config.Origin{
				{Layer: config.LayerProject, File: config.ProjectFile},
				{Layer: config.LayerLocal, File: config.LocalFile},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if tt.project != "" {
				write(t, filepath.Join(dir, config.ProjectFile), tt.project)
			}
			if tt.local != "" {
				write(t, filepath.Join(dir, config.LocalFile), tt.local)
			}
			loaded, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
				Environ:        []string{},
			})
			require.NoError(t, err)
			assert.Equal(t, tt.want, loaded.ChecksFrom())
		})
	}
}

func TestChecksFromText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		project string
		local   string
		want    string
	}{
		{
			name: "neither gate has a check",
			want: "checks none",
		},
		{
			name: "the local file supplies the verify gate",
			local: `
[[implement.verify.checks]]
name = "test"
run = "go test ./..."
`,
			want: "checks from local: good-vibes.local.toml",
		},
		{
			name: "each file supplies one gate",
			project: `
[[implement.verify.checks]]
name = "test"
run = "go test ./..."
`,
			local: `
[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
`,
			want: "checks from project: good-vibes.toml, local: good-vibes.local.toml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if tt.project != "" {
				write(t, filepath.Join(dir, config.ProjectFile), tt.project)
			}
			if tt.local != "" {
				write(t, filepath.Join(dir, config.LocalFile), tt.local)
			}
			loaded, err := config.Load(config.Options{
				Dir:            dir,
				UserConfigPath: filepath.Join(dir, "absent.toml"),
				Environ:        []string{},
			})
			require.NoError(t, err)
			assert.Equal(t, tt.want, loaded.ChecksFromText())
		})
	}
}

func TestHasProjectFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	assert.False(t, config.HasProjectFile(dir))
	write(t, filepath.Join(dir, "good-vibes.toml"), "[implement]\n")
	assert.True(t, config.HasProjectFile(dir))
}
