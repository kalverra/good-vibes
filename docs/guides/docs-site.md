---
id: docs-site
title: Publish the docs site
type: guide
summary: Write a Hugo or MkDocs starter with init and publish docs/ with GitHub Pages.
tags: [docs, publishing, github-pages, hugo, mkdocs]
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
   good-vibes init --site hugo
   # or
   good-vibes init --site mkdocs
   ```

   Hugo adds `hugo.toml`, minimal Diátaxis templates under `layouts/` and `static/style.css`, and
   `.github/workflows/docs.yml`, and ignores `public/`, `resources/`, and `.hugo_build.lock`. MkDocs adds `mkdocs.yml`
   and the same workflow path, and ignores `site/`. Other project files are written as usual.

2. Add a page. Both generators route files under `docs/` by path. For MkDocs, a site home page can live at
   `docs/guides/index.md` (`/guides/`); Hugo already serves a Diátaxis landing page at `/`:

   ```sh
   good-vibes docs template guide --id home --title Home > docs/guides/index.md
   good-vibes docs index
   ```

3. Commit and push, then enable Pages once: repository **Settings → Pages → Source: GitHub Actions**. The workflow
   cannot change that setting.

4. Watch the `docs` workflow. It builds on changes under `docs/`, the generator config, and the workflow file itself,
   then deploys the Pages artifact. The workflow reads the live URL from Pages and passes it to Hugo as `baseURL`, so a
   project site under `/repo/`, a user site, and a custom domain all get working links. The `baseURL` in `hugo.toml` is
   only the default for local builds.

## Preview locally

Hugo:

```sh
hugo server
```

MkDocs:

```sh
pip install mkdocs-material
mkdocs serve
```

## How the generator reads the docs

Both starters map their content folder to `docs/`, so a doc's path is its URL path.

- Hugo reads `title` and `summary` from the front matter and ignores the rest (`id`, `type`, `tags`, `covers`). Its
  built-in `layouts/` order the sidebar by Diátaxis section (`guides`, `concepts`, `reference`, `runbooks`,
  `decisions`).
- MkDocs reads the first Markdown heading, ignores the rest of the front matter, and uses the folder tree for navigation
  until you add a `nav` list in `mkdocs.yml`.

Generated-region markers are HTML comments, so Hugo and MkDocs render nothing for them: only the text between
`<!-- good-vibes:generated <name> -->` and `<!-- good-vibes:end <name> -->` appears on the page. Keep the markers in the
Markdown source, where good-vibes reads them; they do not show up in the built site.

## Keep the starter current

The starter versions are a starting point. The workflow and templates are yours to edit; `good-vibes` never rewrites
them.
