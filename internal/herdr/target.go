package herdr

// TargetKind is which Herdr a run sits in.
type TargetKind int

const (
	// TargetNone means no Herdr: the display and runner stay quiet.
	TargetNone TargetKind = iota
	// TargetLegacy is the `herdr` terminal multiplexer.
	TargetLegacy
	// TargetCore is the Herdr desktop app, whose terminals run on herdr-core.
	TargetCore
)

// Target is the Herdr a run reports to.
type Target struct {
	Kind TargetKind
	// Terminal is the desktop app's terminal address (t16). Empty unless Kind
	// is TargetCore.
	Terminal string
}

// Detect picks the target from KEY=VALUE entries. Nil means no Herdr: only
// the binary's entry point reads the process environment, so a test that runs
// inside a Herdr terminal never reports to it. The desktop app wins when both
// are set, because its terminals may also carry the multiplexer's variables.
func Detect(environ []string) Target {
	return detect(environMap(environ))
}

// detect is Detect for callers that already have the environment as a map.
func detect(values map[string]string) Target {
	if terminal := values["HC_TERMINAL_ID"]; terminal != "" {
		return Target{Kind: TargetCore, Terminal: terminal}
	}
	if values["HERDR_ENV"] == "1" && values["HERDR_PANE_ID"] != "" {
		return Target{Kind: TargetLegacy}
	}
	return Target{Kind: TargetNone}
}
