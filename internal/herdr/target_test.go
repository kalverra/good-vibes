package herdr_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/herdr"
)

func TestDetectTarget(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		environ  []string
		kind     herdr.TargetKind
		terminal string
	}{
		"core": {
			environ:  []string{"HC_TERMINAL_ID=t16"},
			kind:     herdr.TargetCore,
			terminal: "t16",
		},
		"legacy": {
			environ: []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"},
			kind:    herdr.TargetLegacy,
		},
		"both prefers the desktop app": {
			environ:  []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1", "HC_TERMINAL_ID=t16"},
			kind:     herdr.TargetCore,
			terminal: "t16",
		},
		"neither": {
			environ: []string{},
			kind:    herdr.TargetNone,
		},
		"unrelated variables": {
			environ: []string{"HC_SCOPE=abc", "HERDR_ENV=0", "HERDR_PANE_ID=w1:p1"},
			kind:    herdr.TargetNone,
		},
		"empty core address falls back to legacy": {
			environ: []string{"HC_TERMINAL_ID=", "HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"},
			kind:    herdr.TargetLegacy,
		},
		"empty core address without legacy": {
			environ: []string{"HC_TERMINAL_ID="},
			kind:    herdr.TargetNone,
		},
		"legacy without a pane": {
			environ: []string{"HERDR_ENV=1"},
			kind:    herdr.TargetNone,
		},
		"legacy with an empty pane": {
			environ: []string{"HERDR_ENV=1", "HERDR_PANE_ID="},
			kind:    herdr.TargetNone,
		},
		"legacy env must be 1": {
			environ: []string{"HERDR_ENV=true", "HERDR_PANE_ID=w1:p1"},
			kind:    herdr.TargetNone,
		},
		"later values win": {
			environ:  []string{"HC_TERMINAL_ID=t1", "HC_TERMINAL_ID=t16"},
			kind:     herdr.TargetCore,
			terminal: "t16",
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			target := herdr.Detect(test.environ)
			assert.Equal(t, test.kind, target.Kind)
			assert.Equal(t, test.terminal, target.Terminal)
		})
	}
}

// A nil environment must not read the process environment. Tests run inside a
// Herdr terminal would otherwise write status records and labels to it.
func TestDetectNilIgnoresProcessEnvironment(t *testing.T) {
	t.Setenv("HC_TERMINAL_ID", "t16")
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	assert.Equal(t, herdr.TargetNone, herdr.Detect(nil).Kind)
}
