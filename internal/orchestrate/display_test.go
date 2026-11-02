package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/herdr"
)

// stubDisplay stands in for an injected display.
type stubDisplay struct{}

func (stubDisplay) Progress(herdr.Event)        {}
func (stubDisplay) Stopped(herdr.Event, string) {}
func (stubDisplay) Done(herdr.Event)            {}

func TestNewDisplayChoosesByTarget(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		environ []string
		want    any
	}{
		"desktop app": {environ: []string{"HC_TERMINAL_ID=t16"}, want: &herdr.CoreDisplay{}},
		"both": {
			environ: []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1", "HC_TERMINAL_ID=t16"},
			want:    &herdr.CoreDisplay{},
		},
		"multiplexer": {environ: []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"}, want: &herdr.Reporter{}},
		"neither":     {environ: []string{}, want: &herdr.Reporter{}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			display := newDisplay(Options{Environ: test.environ})
			assert.IsType(t, test.want, display)
		})
	}
}

func TestNewDisplayKeepsInjectedDisplay(t *testing.T) {
	t.Parallel()
	injected := &stubDisplay{}

	display := newDisplay(Options{Display: injected, Environ: []string{"HC_TERMINAL_ID=t16"}})

	assert.Same(t, injected, display)
}
