package orchestrate

import (
	"context"
	"errors"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

// gateChecksName labels the built-in check in failures and plans.
const gateChecksName = "project checks"

// gateChecksCause is the short reason the check reports; the remedy says how
// to fix it.
const gateChecksCause = "neither implement.verify nor implement.final.verify has a check"

// gateChecksRemedy says how a person adds a check or turns the refusal off. A
// repo without a project file leads with the private local file, because the
// project file is the committed layer and the local one is where an un-adopted
// repo keeps its own settings.
func gateChecksRemedy(adopted bool) string {
	if adopted {
		return "no project checks in implement.verify or implement.final.verify; " +
			"run the gv-configure skill (good-vibes guide configure), or set implement.require_checks = false"
	}
	return "no checks in implement.verify or implement.final.verify; " +
		"add the repo's own checks to good-vibes.local.toml (good-vibes guide configure), " +
		"or set implement.require_checks = false"
}

// GateChecksProblem reports why a new run would be refused for having no
// project checks, or nil. It is nil when either gate has a check or
// implement.require_checks is false. adopted is true when the repo has a
// good-vibes.toml, which changes the remedy the refusal points at.
func GateChecksProblem(cfg config.Config, adopted bool) *Warning {
	if !cfg.Implement.RequireChecks {
		return nil
	}
	if !cfg.Implement.Verify.Empty() || !cfg.Implement.Final.Verify.Empty() {
		return nil
	}
	return &Warning{Text: gateChecksRemedy(adopted)}
}

// gateCheck returns the built-in check that refuses a new run with no project
// checks. A resume returns no check: the person already started that run, and
// it keeps the settings it saved.
func gateCheck(opts Options) []implement.BuiltinCheck {
	if opts.Plan != nil {
		return nil
	}
	adopted := config.HasProjectFile(opts.ProjectDir)
	return []implement.BuiltinCheck{{
		Name:   gateChecksName,
		Remedy: gateChecksRemedy(adopted),
		Run: func(context.Context) error {
			if GateChecksProblem(opts.Config, adopted) != nil {
				return errors.New(gateChecksCause)
			}
			return nil
		},
	}}
}
