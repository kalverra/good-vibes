---
id: docs-site
title: Publish the docs site
type: guide
summary: Write a MkDocs or Starlight starter with init and publish docs/ with GitHub Pages.
tags: [docs, publishing, github-pages, mkdocs, starlight]
related: [commands, getting-started]
covers:
  - internal/cli/init.go
  - internal/templates/site.go
  - internal/templates/sites
---

# Publish the docs site

Living docs are plain CommonMark, so any static site generator can publish them. The starter writes the generator config
and a GitHub Pages workflow; good-vibes has no runtime dependency on either.

## Before you start

The starter points at `docs/` and writes a few root files. If you already run a docs site, do not pass `--site`; keep
your setup. On a repo with existing generator files, `init` skips them unless you pass `--force`.

## Steps

1. Write the starter:

   ```sh
   good-vibes init --site mkdocs
   # or
   good-vibes init --site starlight
   ```

   MkDocs adds `mkdocs.yml` and `.github/workflows/docs.yml`, and ignores `site/`. Starlight adds `package.json`,
   `astro.config.mjs`, `tsconfig.json`, `src/content.config.ts`, and the same workflow path, and ignores
   `node_modules/`, `dist/`, and `.astro/`. Other project files are written as usual.

2. Add a page. Both generators route files under `docs/` by path. Doc types keep docs in their folder, so a site home
   page can live at `docs/guides/index.md`, which becomes `/guides/`:

   ```sh
   good-vibes docs template guide --id home --title Home > docs/guides/index.md
   good-vibes docs index
   ```

3. Commit and push, then enable Pages once: repository **Settings → Pages → Source: GitHub Actions**. The workflow
   cannot change that setting.

4. Watch the `docs` workflow. It builds on changes under `docs/`, the generator config, and the workflow file itself,
   then deploys the Pages artifact.

## Preview locally

MkDocs:

```sh
pip install mkdocs-material
mkdocs serve
```

Starlight:

```sh
npm install        # commit the lockfile it writes
npm run dev
```

## How the generator reads the docs

Both starters map their content folder to `docs/`, so a doc's path is its URL path.

- MkDocs reads the first Markdown heading and ignores the rest of the front matter.
- Starlight reads `title` from the front matter and ignores good-vibes keys (`id`, `type`, `summary`, and so on). The
  schema in `src/content.config.ts` uses Starlight's `docsSchema()`; extend it there if a generator release starts
  rejecting an extra key.

Generated-region markers are HTML comments, so MkDocs and Starlight render nothing for them: only the text between
`<!-- good-vibes:generated <name> -->` and `<!-- good-vibes:end <name> -->` appears on the page. Keep the markers in
the Markdown source, where good-vibes reads them; they do not show up in the built site.

Neither starter writes a sidebar. MkDocs uses the folder tree, and Starlight autogenerates one. Add a `sidebar` entry in
`astro.config.mjs` or a `nav` list in `mkdocs.yml` when the order matters.

## Keep the starter current

The versions in the starter are a starting point. Update `package.json` with `npm outdated`, or run
`pip install --upgrade mkdocs-material` in the workflow, when the first build warns about old packages. The workflow is
yours to edit; good-vibes never rewrites it.
