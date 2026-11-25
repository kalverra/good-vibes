package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// markdownTimeout bounds one rumdl run. Change files are small, so a run that
// hits this limit is broken, not slow.
const markdownTimeout = 30 * time.Second

// rumdlDiagnostic is one entry in rumdl's JSON output.
type rumdlDiagnostic struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// Markdown lints proposal and design files with rumdl. It returns no findings
// when rumdl is not installed or the project has no rumdl.toml, so check keeps
// working without the external tool and without inventing a default rule set.
// The project config is the Markdown standard, and the files are the change
// artifacts an agent just wrote.
func Markdown(ctx context.Context, dir string, paths []string) ([]Finding, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	if _, err := os.Stat(filepath.Join(dir, "rumdl.toml")); err != nil {
		return nil, nil //nolint:nilerr // the config is optional
	}
	bin, err := exec.LookPath("rumdl")
	if err != nil {
		return nil, nil //nolint:nilerr // the linter is optional
	}
	return runRumdl(ctx, bin, dir, paths)
}

// runRumdl runs one rumdl check and turns its diagnostics into findings. A
// non-zero exit with diagnostics is how rumdl reports findings; any other
// failure is an error, so a broken binary never passes silently.
func runRumdl(ctx context.Context, bin, dir string, paths []string) ([]Finding, error) {
	runCtx, cancel := context.WithTimeout(ctx, markdownTimeout)
	defer cancel()

	args := append([]string{"check", "--quiet", "--output-format", "json"}, paths...)
	//nolint:gosec // rumdl comes from PATH and paths come from the change store
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if runCtx.Err() != nil {
		return nil, fmt.Errorf("rumdl: %w", runCtx.Err())
	}
	if err != nil {
		var exitErr *exec.ExitError
		// Exit 1 means rumdl found issues and printed them on stdout.
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			return nil, fmt.Errorf("rumdl: %s", commandError(err, stderr.String()))
		}
	}

	var diagnostics []rumdlDiagnostic
	if err := json.Unmarshal(stdout.Bytes(), &diagnostics); err != nil {
		return nil, fmt.Errorf("parse rumdl output: %w", err)
	}
	findings := make([]Finding, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		path := diagnostic.File
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		findings = append(findings, Finding{
			Path:     path,
			Rule:     "markdown",
			Severity: Error,
			Message:  fmt.Sprintf("line %d: %s: %s", diagnostic.Line, diagnostic.Rule, diagnostic.Message),
		})
	}
	return findings, nil
}

// commandError keeps the useful part of a failed command: stderr when it has
// any, else the exit status.
func commandError(err error, stderr string) string {
	if stderr = strings.TrimSpace(stderr); stderr != "" {
		return stderr
	}
	return err.Error()
}
