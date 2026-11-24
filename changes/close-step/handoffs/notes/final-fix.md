## Commit

Build the squash close bullet from the checkpoint

The squash message rebuilt the close body by hand, so it hard-coded the
`changes/` spelling again and could drift from the real commit body. It now
reuses the close checkpoint's body, which auto-close already builds from the
configured dirs, and the unused `closeADRPath` helper is gone.
