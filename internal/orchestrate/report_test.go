package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunnerReportByTarget(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		environ []string
		split   string
		want    string
	}{
		"desktop app wins even with the multiplexer's variables": {
			environ: []string{"HC_TERMINAL_ID=t16", "HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"},
			split:   "right",
			want:    "runner: herdr (agents as sub-agents of this terminal)",
		},
		"multiplexer names the split direction": {
			environ: []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"},
			split:   "down",
			want:    "runner: herdr (agent panes split down)",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, runnerReport(tc.environ, tc.split))
		})
	}
}
