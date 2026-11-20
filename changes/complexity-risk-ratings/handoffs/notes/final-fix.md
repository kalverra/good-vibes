## Commit

Propagate risk final config and clean up leftovers

Risk-based `final.verify` and `final.land` overrides were previously trapped on the unexported start-plan config, silently dropping them in `--print` and started runs. Exposing `FinalConfig` on `StartChoice` and `tui.Selection` ensures both preview and execution honor risk-level final gate settings, while removing legacy fixture fields, the `changeRatings` disk re-read, duplicated badge formatters, and inaccurate prefill-marker docs aligns the rest of the change.
