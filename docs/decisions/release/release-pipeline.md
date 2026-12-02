---
id: adr-release-pipeline
title: Release pipeline and Homebrew tap
type: decision
summary: Add a goreleaser config and a tag-triggered GitHub Actions workflow.
area: release
closed: "2026-10-28"
---

# Release pipeline and Homebrew tap

## Context

People cannot install a release. `go install` works for anyone with a Go toolchain, and the README documents it, but the
project has no tagged artifact, no checksums, and no package-manager path. The binary also reports `dev` as its version,
so a bug report cannot say which build it came from.

There is no release process at all: no build config, no workflow, and no tap. Cutting a release means building by hand
on one machine and hoping the binaries match. Homebrew users have no package, and there is nothing to verify a
downloaded binary against.

## Goals and non-goals

Set up GoReleaser release automation and Homebrew tap publishing. Non-goals: maintaining native packages across Linux
distributions.

## Decision

Add a goreleaser config and a tag-triggered GitHub Actions workflow. A `v*` tag builds Linux and macOS binaries for
amd64 and arm64, writes checksums, publishes a GitHub release, and pushes a Homebrew cask to the `kalverra/homebrew-tap`
repository. The build stamps the version into the binary.

The tap push uses a `HOMEBREW_TAP_GITHUB_TOKEN` secret with write access to the tap. Publishing stays unverified until
the owner adds the git remote and the secret; the docs name both.
