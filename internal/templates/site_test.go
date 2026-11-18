package templates_test

import (
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/templates"
)

// siteProject is the project name used in site starter tests.
const siteProject = "good-vibes"

func TestSiteNames(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"hugo", "mkdocs"}, templates.SiteNames())
	for _, site := range templates.Sites() {
		assert.NotEmpty(t, site.Ignore, "site %s needs ignore entries", site.Name)
		_, ok := templates.LookupSite(site.Name)
		assert.True(t, ok)
	}
	_, ok := templates.LookupSite("sphinx")
	assert.False(t, ok)
}

func TestSiteFiles(t *testing.T) {
	t.Parallel()
	mkdocs, err := templates.SiteFiles("mkdocs")
	require.NoError(t, err)
	assert.Contains(t, mkdocs, "mkdocs.yml")
	assert.Contains(t, mkdocs, ".github/workflows/docs.yml")

	hugo, err := templates.SiteFiles("hugo")
	require.NoError(t, err)
	assert.Contains(t, hugo, "hugo.toml")
	assert.Contains(t, hugo, "layouts/index.html")
	assert.Contains(t, hugo, "static/style.css")
	assert.Contains(t, hugo, ".github/workflows/docs.yml")

	_, err = templates.SiteFiles("sphinx")
	require.ErrorContains(t, err, "unknown site")

	_, err = templates.SiteContent("mkdocs", "../mkdocs.yml", siteProject)
	require.ErrorContains(t, err, "must be a relative path")
}

func TestSiteFilesValid(t *testing.T) {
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
				assert.NotEmpty(t, content)
				assert.NotContains(t, string(content), "{{PROJECT}}")

				switch {
				case strings.HasSuffix(file, ".toml"):
					var v any
					require.NoError(t, toml.Unmarshal(content, &v))
				case strings.HasSuffix(file, ".yml"), strings.HasSuffix(file, ".yaml"):
					var v any
					require.NoError(t, yaml.Unmarshal(content, &v))
				}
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
