package templates

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Site is a docs site starter: the files live under sites/<name> and the
// ignore list keeps the generated site out of commits.
type Site struct {
	Name   string
	Ignore []string
}

// siteCatalog is the supported starter list. Add a starter here and its files
// under sites/<name>; the command and tests pick it up.
var siteCatalog = []Site{
	{Name: "hugo", Ignore: []string{"public/", "resources/", ".hugo_build.lock"}},
	{Name: "mkdocs", Ignore: []string{"site/"}},
}

// siteProjectMarker is replaced with the JSON-quoted project name. The quotes
// are part of the replacement, so a template writes the marker where a string
// belongs and stays valid YAML and JavaScript.
const siteProjectMarker = "{{PROJECT}}"

//go:embed all:sites
var siteFiles embed.FS

// Sites lists the supported starters.
func Sites() []Site {
	return slices.Clone(siteCatalog)
}

// SiteNames lists the supported starter names, in catalog order.
func SiteNames() []string {
	names := make([]string, 0, len(siteCatalog))
	for _, site := range siteCatalog {
		names = append(names, site.Name)
	}
	return names
}

// LookupSite returns one starter by name.
func LookupSite(name string) (Site, bool) {
	for _, site := range siteCatalog {
		if site.Name == name {
			return site, true
		}
	}
	return Site{}, false
}

// SiteFiles lists a starter's files as project-relative slash paths.
func SiteFiles(name string) ([]string, error) {
	if _, ok := LookupSite(name); !ok {
		return nil, unknownSite(name)
	}
	var files []string
	root := path.Join("sites", name)
	err := fs.WalkDir(siteFiles, root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, ok := strings.CutPrefix(file, root+"/")
		if !ok {
			return fmt.Errorf("site file %s is outside %s", file, root)
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk site %s: %w", name, err)
	}
	slices.Sort(files)
	return files, nil
}

// SiteContent returns one starter file with the project name filled in. It
// reads the file verbatim rather than rendering text/template because GitHub
// workflows contain expressions like ${{ secrets.TOKEN }}.
func SiteContent(name, file, project string) ([]byte, error) {
	if _, ok := LookupSite(name); !ok {
		return nil, unknownSite(name)
	}
	if !fs.ValidPath(file) {
		return nil, fmt.Errorf("site %s file %q must be a relative path inside the site", name, file)
	}
	raw, err := fs.ReadFile(siteFiles, path.Join("sites", name, file))
	if err != nil {
		return nil, fmt.Errorf("site %s file %s: %w", name, file, err)
	}
	quoted, err := json.Marshal(project)
	if err != nil {
		return nil, fmt.Errorf("encode project name: %w", err)
	}
	return bytes.ReplaceAll(raw, []byte(siteProjectMarker), quoted), nil
}

// unknownSite renders the error for a misspelled starter.
func unknownSite(name string) error {
	return fmt.Errorf("unknown site %q; supported: %s", name, strings.Join(SiteNames(), ", "))
}
