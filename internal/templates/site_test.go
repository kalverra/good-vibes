package templates_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/templates"
)

// siteProject is the project name used in site starter goldens.
const siteProject = "good-vibes"

func TestSiteNames(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"mkdocs", "starlight"}, templates.SiteNames())
	for _, site := range templates.Sites() {
		assert.NotEmpty(t, site.Ignore, "site %s needs ignore entries", site.Name)
		_, ok := templates.LookupSite(site.Name)
		assert.True(t, ok)
	}
	_, ok := templates.LookupSite("hugo")
	assert.False(t, ok)
}

func TestSiteFiles(t *testing.T) {
	t.Parallel()
	mkdocs, err := templates.SiteFiles("mkdocs")
	require.NoError(t, err)
	assert.Contains(t, mkdocs, "mkdocs.yml")
	assert.Contains(t, mkdocs, ".github/workflows/docs.yml")

	starlight, err := templates.SiteFiles("starlight")
	require.NoError(t, err)
	assert.Contains(t, starlight, "package.json")
	assert.Contains(t, starlight, "astro.config.mjs")
	assert.Contains(t, starlight, "src/content.config.ts")
	assert.Contains(t, starlight, ".github/workflows/docs.yml")

	_, err = templates.SiteFiles("hugo")
	require.ErrorContains(t, err, "unknown site")

	_, err = templates.SiteContent("mkdocs", "../mkdocs.yml", siteProject)
	require.ErrorContains(t, err, "must be a relative path")
}

func TestSiteGolden(t *testing.T) {
	t.Parallel()
	for _, site := range templates.SiteNames() {
		files, err := templates.SiteFiles(site)
		require.NoError(t, err)
		require.NotEmpty(t, files)
		for _, file := range files {
			t.Run(site+"/"+file, func(t *testing.T) {
				t.Parallel()
				content, err := templates.SiteContent(site, file, siteProject)
				require.NoError(t, err)
				path := filepath.Join("testdata", "golden", "sites", filepath.FromSlash(site), filepath.FromSlash(file))
				if *update {
					require.NoError(t, fsx.WriteFile(path, content))
					return
				}
				want, err := os.ReadFile(path) //nolint:gosec // fixed golden path
				require.NoError(t, err)
				assert.Equal(t, string(want), string(content))
			})
		}
	}
}

func TestSiteContentFillsProject(t *testing.T) {
	t.Parallel()
	content, err := templates.SiteContent("mkdocs", "mkdocs.yml", `Docs "quoted"`)
	require.NoError(t, err)
	assert.NotContains(t, string(content), "{{PROJECT}}")

	var config struct {
		SiteName string `yaml:"site_name"`
	}
	require.NoError(t, yaml.Unmarshal(content, &config))
	assert.Equal(t, `Docs "quoted"`, config.SiteName)
}

func TestSiteWorkflowsKeepGitHubExpressions(t *testing.T) {
	t.Parallel()
	for _, site := range templates.SiteNames() {
		t.Run(site, func(t *testing.T) {
			t.Parallel()
			content, err := templates.SiteContent(site, ".github/workflows/docs.yml", siteProject)
			require.NoError(t, err)
			assert.Contains(
				t,
				string(content),
				"${{ steps.deployment.outputs.page_url }}",
				"the workflow must keep its GitHub expression",
			)
		})
	}
}
