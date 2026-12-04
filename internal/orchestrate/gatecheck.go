package orchestrate

import (
	"context"
	"errors"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

// gateChecksName labels the built-in check in failures and plans.
const gateChecksName = "project checks"

// gateChecksRemedy says how a person adds a check or turns the refusal off.
const gateChecksRemedy = "no project checks in implement.verify or implement.final.verify; " +
	"run the gv-configure skill (good-vibes guide configure), or set implement.require_checks = false"

// GateChecksProblem reports why a new run would be refused for having no
// project checks, or nil. It is nil when either gate has a check or
// implement.require_checks is false.
func GateChecksProblem(cfg config.Config) *Warning {
	if !cfg.Implement.RequireChecks {
		return nil
	}
	if !cfg.Implement.Verify.Empty() || !cfg.Implement.Final.Verify.Empty() {
		return nil
	}
	return &Warning{Text: gateChecksRemedy}
}

// gateCheck returns the built-in check that refuses a new run with no project
// checks. A resume returns no check: the person already started that run, and
// it keeps the settings it saved.
func gateCheck(opts Options) []implement.BuiltinCheck {
	if opts.Plan != nil {
		return nil
	}
	return []implement.BuiltinCheck{{
		Name:   gateChecksName,
		Remedy: gateChecksRemedy,
		Run: func(context.Context) error {
			if problem := GateChecksProblem(opts.Config); problem != nil {
				return errors.New(problem.Text)
			}
			return nil
		},
	}}
}
