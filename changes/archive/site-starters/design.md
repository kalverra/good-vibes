# Design: Site starters and a Pages workflow

## Context

`init` writes project files through `initWriter`, which skips existing files unless `--force` and prints what it
does. Templates are embedded under `internal/templates/files` and rendered with `text/template`. A GitHub
Actions workflow is not safe for that path: `${{ secrets.X }}` would be parsed as a template action.

Living docs are plain CommonMark under `docs/`. `docs index` already writes `llms.txt` and an optional JSON nav,
so a generator can read the same folder and front matter without help from the binary.

## Approach

### Where the starter lives

Add a second embedded tree, `internal/templates/sites/<name>/`, so site files never enter `templates.Names()` or
the existing golden test. `internal/templates/site.go` exposes:

```go
type Site struct { Name string; Ignore []string }
func Sites() []Site
func SiteFiles(name string) ([]SiteFile, error)   // destination paths
func SiteContent(name, file, project string) ([]byte, error)
```

`SiteContent` reads the file verbatim and replaces `{{PROJECT}}` with the project folder name. It does not run
`text/template`, because workflows contain GitHub expressions. Only `mkdocs.yml`, the Astro config, and
`package.json` use the marker.

The starter owns its ignore entries (`site/` for MkDocs; `node_modules/`, `dist/`, `.astro/` for Starlight) so
`init` does not gain a second list of generator facts.

### Files

MkDocs: `mkdocs.yml` with `docs_dir: docs`, Material theme, and the `.github/workflows/docs.yml` that installs
`mkdocs-material`, builds with `--strict`, and deploys through Pages.

Starlight: `package.json`, `astro.config.mjs`, `tsconfig.json`, and `src/content.config.ts`. The content
collection uses Astro's `glob` loader with `base: './docs'` and Starlight's `docsSchema`, so pages keep their
`docs/` paths and existing front matter. The workflow uses `withastro/action` and deploys through Pages.

Neither starter writes a landing page or touches doc types. A project with no docs yet gets an empty site; that
is visible in the first build, and writing `docs/index.md` would fail the existing type-folder rule. The guide
says to add a page under a doc type first.

### Command

`init --site mkdocs|starlight` runs after the normal files. It writes each starter file through
`initWriter.writeFileBytes`, so collisions are skipped unless `--force`, and adds the starter's ignore entries
to `.gitignore` through the existing `ensureGitignore` path, widened to take extra entries.

Publishing needs a one-time repository setting: Settings → Pages → Source: GitHub Actions. The guide says so;
the workflow cannot set it.

## Risks

- Generator versions move. `package.json` pins major ranges and the guide says to run `npm outdated`; a stale
  starter fails at the first workflow run, which is visible.
- Starlight's schema may reject unknown front-matter keys in a future release. The starter is a local file the
  user owns, and the guide names the schema as the place to extend.
- `--site` on an existing site skips every file and prints `skipped`, so it cannot overwrite a working setup by
  accident.
- A repo named with a quote could break YAML. The marker is quoted with single quotes; names with quotes stay a
  documented limit.

## TODO

### Phase 1: Embedded site starters

- [x] Add `sites/mkdocs` and `sites/starlight` files with the Pages workflows
- [x] Add the site API, `{{PROJECT}}` replacement, and catalog tests
- [x] Docs: none (internal API, documented with the command in phase 2)

### Phase 2: The init flag

- [x] Add `--site` to `init` and write the starter files and ignore entries
- [x] Add CLI tests for each starter, collisions, and an unknown name
- [x] Docs: update docs/reference/commands.md and README.md

### Phase 3: Publishing guide

- [x] Add docs/guides/docs-site.md with the init, Pages, content, and schema steps
- [x] Regenerate docs/llms.txt
- [x] Docs: add the guide and link it from docs/guides/getting-started.md
