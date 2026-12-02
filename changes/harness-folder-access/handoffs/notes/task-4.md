# Task 4 notes

## Done

- `harness.Command` gains `Env []string`, and the headless `invocation` carries the same field; `run` appends it to
  `os.Environ()` so a headless session still inherits the caller's environment.
- `runner/core.go` starts a command with `Env` as `hc run ... -- env KEY=value bin args`; a command without `Env`
  keeps today's `-- bin args` form.
- The dashboard's attach sets `cmd.Env` the same way as `run`.
- `runner/warm.go`'s spare spec copies and compares `Env`, so a spare built for one environment is never adopted for a
  turn that builds another.
- Tests cover the headless environment (added and inherited-only), the exact `hc run` argv with an `env` prefix, and a
  warm spare whose `Env` differs being discarded instead of adopted.

## Deviations

None.

## Open issues

None. No adapter sets `Env` yet; the OpenCode grant is the next task and is the first caller.

## Next-phase notes

- Build the OpenCode grant as `Command{Env: []string{"OPENCODE_CONFIG_CONTENT=" + document}}` in `Start` and the same
  in the `invocation` passed to `run`; the env plumbing reaches both paths already.
- The spare spec compares `Env` with `slices.Equal`, so a document that differs only in path order still counts as a
  mismatch. Keep the document deterministic to avoid needless spare discards.

## Commit

Thread extra command environment through every start path

OpenCode needs to inject an inline config, and only some hosts can set a child's environment directly. Commands can now
carry extra variables, and the headless, runner, and dashboard paths each pass them through without losing the
inherited environment.
