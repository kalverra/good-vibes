package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// SignProbe signs a throwaway commit on the empty tree. It writes one dangling
// commit object and no ref, so a missing or locked key fails before a run
// starts. The caller's context bounds the whole probe, including a pinentry
// prompt.
func (r *Repo) SignProbe(ctx context.Context) error {
	tree, err := r.probeGit(ctx, []byte{}, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return err
	}
	if _, err := r.probeGit(
		ctx,
		nil,
		"commit-tree",
		strings.TrimSpace(string(tree)),
		"-S",
		"-m",
		"good-vibes signing probe",
	); err != nil {
		return err
	}
	return nil
}

// probeGit runs one git command with the caller's context. It keeps stderr in
// the error because a signing failure explains itself there.
func (r *Repo) probeGit(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	r.calls.Add(1)
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // arguments are fixed subcommands, not shell input
	cmd.Dir = r.Dir
	cmd.Env = os.Environ()
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), ctxErr)
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return nil, fmt.Errorf(
			"git %s: %w: %s",
			strings.Join(args, " "),
			err,
			strings.TrimSpace(string(exitErr.Stderr)),
		)
	}
	return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
}
