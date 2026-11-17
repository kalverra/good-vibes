# Design: Pin mmdc for Herdr diagram rendering

## Context

`herdr.embeddedFiles` customizes the embedded mod before installation. It pins the absolute current good-vibes executable
in `feed.js`, because the desktop app need not inherit the invoking shell's PATH. Every installed file's hash includes
that customized content, so edited-file detection and outdated state remain based on the files setup actually wrote.

`mod/mermaid.js` currently calls `exec("mmdc", args)` directly. Resolving only its absolute source path is insufficient:
package-manager launchers often execute another runtime. The reported mise-managed mmdc is a shell script that executes
`node` through PATH. With Herdr's minimal system PATH, the renderer itself can exist while that child lookup still fails.
The captured setup environment must therefore accompany the renderer path.

## Approach

Generalize the existing marker-based pin helper so it can replace a named JavaScript constant line with JSON-quoted text.
Keep the current good-vibes behavior unchanged. Add marked constants in `mermaid.js` for:

- `MMDC`, defaulting to the bare renderer name;
- `MMDC_PATH`, defaulting to empty and meaning no captured tool PATH.

During `embeddedFiles`, look up mmdc with `exec.LookPath`. On success, make the result absolute, pin it in `MMDC`, and pin
`os.Getenv("PATH")` in `MMDC_PATH`. On lookup failure, leave both embedded defaults unchanged. No package-manager-specific
branches or version-path parsing are needed.

```mermaid
sequenceDiagram
  participant S as herdr setup
  participant R as renderer resolution
  participant M as installed mermaid.js
  participant A as Herdr app
  S->>R: LookPath(mmdc)
  alt renderer found
    R-->>S: absolute renderer + setup PATH
    S->>M: pin renderer and PATH in marked constants
  else renderer missing
    R-->>S: not found
    S->>M: keep bare renderer and empty PATH
  end
  A->>M: render Mermaid fence
  alt PATH was pinned
    M->>A: sh restores captured PATH, then execs absolute renderer
  else no renderer at setup
    M->>A: existing direct mmdc call
  end
```

At render time, keep one helper that supplies the timeout and result handling. With no captured path it retains the
existing direct call. With a captured path it invokes `sh` with a fixed script and passes the path, absolute renderer,
and original mmdc arguments as positional parameters. The script assigns and exports the captured PATH, drops that setup
parameter with `shift`, and uses `exec "$@"`; it performs no command-string interpolation or evaluation of document
text. The diagram arguments and error handling stay unchanged.

The captured PATH includes directories for Node and other package-manager shims as well as mmdc. Re-running setup refreshes
both constants. Existing hash recording includes the modified Mermaid file, main.js remains the last mod file written,
and no public Go interface changes.

A trade-off is that changing PATH between setup invocations can make the installed mod look outdated. That accurately
signals that its captured tool environment differs, and matches setup's existing environment-sensitive executable pin.
Login shells at render time and hardcoded mise fallbacks were rejected because they add shell-specific behavior or miss
other installation methods.

## Verification

- Unit-test the generalized pin helper with ordinary text, quotes, and an empty path. Verify the embedded Mermaid source
  contains both markers and executes through the pinned renderer rather than an ignored constant.
- With a temporary executable directory on PATH, install into a temp Herdr home and assert `mermaid.js`'s installed content
  uses the absolute fake renderer and captured test PATH, while install state is current. With mmdc absent, assert both
  defaults remain.
- Preserve all installer tests: edited-mod refusal and force behavior, outdated refresh, record hashes, obsolete cleanup,
  and main.js-last ordering.
- Reproduce the dependency case with a renderer shim that invokes a second tool available only in the captured PATH;
  prove the positional shell invocation succeeds under an initially minimal PATH without interpolating arguments.
- Run the normal Go tests, lint, optional embedded-mod check, docs lint, and `good-vibes check herdr-mmdc-path`.
- For the live check, run `good-vibes herdr setup` from the shell where mise finds mmdc, reopen a proposal or design with
  a Mermaid fence, and confirm the diagram renders in the existing Herdr app despite its minimal PATH. Do not restart or
  stop Herdr or its core as part of the check.

## Risks

Incorrect positional-parameter handling could drop or reinterpret renderer arguments. Tests use fixed spaces and shell
metacharacters in arguments, and only fixed setup constants affect PATH. Capturing PATH makes setup environment-sensitive;
outdated-state tests document that rerunning setup is the refresh path. A moved or removed renderer after setup still
fails with the existing visible error, and an initial missing renderer still requires a later setup run after install.

## TODO

Effort: easy (one installer transformation and one fixed shell wrapper, with no new state or public interface)

### Phase 1: Pin the renderer and its tool environment

- [x] Extend Herdr setup to pin mmdc's absolute path and the setup PATH, use them for Mermaid rendering with safe
  positional arguments, retain the missing-renderer fallback, and cover pinning, dependency lookup, state, and installer
  regressions.
- [x] Docs: update `docs/guides/herdr.md` and the Mermaid source comments to explain setup-time discovery and when to
  rerun setup, then run the Go, mod, docs, and affected-app checks.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
