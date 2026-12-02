package publish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

const ghPRJSONFields = "number,url,headRefName,baseRefName,isDraft,state"

// ExecFunc executes an external command without a shell.
type ExecFunc func(ctx context.Context, dir, stdin, name string, args ...string) (stdout, stderr string, err error)

type exitCoder interface {
	ExitCode() int
}

// GitHubProvider implements Provider using the gh CLI.
type GitHubProvider struct {
	exec     ExecFunc
	lookPath func(string) (string, error)
}

// NewGitHubProvider returns a GitHubProvider backed by the real gh binary.
func NewGitHubProvider() *GitHubProvider {
	return &GitHubProvider{
		exec:     defaultExec,
		lookPath: exec.LookPath,
	}
}

// NewGitHubProviderWithExec returns a GitHubProvider using execFn for tests.
func NewGitHubProviderWithExec(execFn ExecFunc) *GitHubProvider {
	if execFn == nil {
		return NewGitHubProvider()
	}
	return &GitHubProvider{
		exec: execFn,
	}
}

// Name returns "github".
func (p *GitHubProvider) Name() string {
	return "github"
}

// EnsureReady verifies that gh is installed and authenticated.
func (p *GitHubProvider) EnsureReady(ctx context.Context, dir string) error {
	if p.lookPath != nil {
		if _, err := p.lookPath("gh"); err != nil {
			return fmt.Errorf("gh CLI not found on PATH: %w", err)
		}
	}
	if _, stderr, err := p.run(ctx, dir, "", "auth", "status"); err != nil {
		return formatGHError("gh auth status", stderr, err)
	}
	return nil
}

// SquashSettings reads the repository's squash merge settings through gh api.
// The {owner}/{repo} placeholder resolves against the current directory, so no
// remote URL parsing is needed.
func (p *GitHubProvider) SquashSettings(ctx context.Context, dir string) (SquashSettings, bool, error) {
	stdout, stderr, err := p.run(ctx, dir, "", "api", "repos/{owner}/{repo}")
	if err != nil {
		return SquashSettings{}, false, formatGHError("gh api repos/{owner}/{repo}", stderr, err)
	}
	var item struct {
		AllowSquashMerge         bool   `json:"allow_squash_merge"`
		SquashMergeCommitTitle   string `json:"squash_merge_commit_title"`
		SquashMergeCommitMessage string `json:"squash_merge_commit_message"`
	}
	if err := json.Unmarshal([]byte(stdout), &item); err != nil {
		return SquashSettings{}, false, fmt.Errorf("parse gh api repos/{owner}/{repo} output: %w", err)
	}
	return SquashSettings{
		AllowSquash: item.AllowSquashMerge,
		Title:       item.SquashMergeCommitTitle,
		Message:     item.SquashMergeCommitMessage,
	}, true, nil
}

// FindPR returns the open pull request whose head branch matches head, or nil
// when none exists.
func (p *GitHubProvider) FindPR(ctx context.Context, dir, head string) (*PR, error) {
	stdout, stderr, err := p.run(
		ctx, dir, "",
		"pr", "list",
		"--head", head,
		"--state", "open",
		"--json", ghPRJSONFields,
		"--limit", "1",
	)
	if err != nil {
		return nil, formatGHError("gh pr list", stderr, err)
	}
	var items []ghPRJSON
	if err := json.Unmarshal([]byte(stdout), &items); err != nil {
		return nil, fmt.Errorf("parse gh pr list output: %w", err)
	}
	if len(items) == 0 {
		return nil, nil
	}
	pr := items[0].toPR()
	return &pr, nil
}

// CreatePR opens a new pull request and returns its structured metadata.
func (p *GitHubProvider) CreatePR(ctx context.Context, dir string, req PRRequest) (*PR, error) {
	args := []string{
		"pr", "create",
		"--head", req.Head,
		"--base", req.Base,
		"--title", req.Title,
		"--body-file", "-",
	}
	if req.Draft {
		args = append(args, "--draft")
	}
	stdout, stderr, err := p.run(ctx, dir, req.Body, args...)
	if err != nil {
		return nil, formatGHError("gh pr create", stderr, err)
	}
	prURL := strings.TrimSpace(stdout)
	if prURL == "" {
		return nil, errors.New("gh pr create returned empty PR URL")
	}
	return p.viewPR(ctx, dir, prURL)
}

// UpdatePR updates an existing pull request's title and body, and its base
// only when the request changes it, without altering its draft/ready state.
// Passing an unchanged base would make gh send baseRefName, which GitHub
// rejects for any pull request that belongs to a stack.
func (p *GitHubProvider) UpdatePR(ctx context.Context, dir string, current PR, req PRRequest) (*PR, error) {
	ref := strconv.Itoa(current.Number)
	args := []string{
		"pr", "edit", ref,
		"--title", req.Title,
		"--body-file", "-",
	}
	if req.Base != "" && req.Base != current.Base {
		args = append(args, "--base", req.Base)
	}
	if _, stderr, err := p.run(ctx, dir, req.Body, args...); err != nil {
		if strings.Contains(strings.ToLower(stderr), "part of a stack") {
			return nil, fmt.Errorf(
				"gh pr edit: cannot change PR #%d to base %q because it is part of a GitHub stack; restack it with gh stack: %s: %w",
				current.Number,
				req.Base,
				strings.TrimSpace(stderr),
				err,
			)
		}
		return nil, formatGHError("gh pr edit", stderr, err)
	}
	return p.viewPR(ctx, dir, ref)
}

// LinkStack links prs bottom-to-top onto base using gh stack link with PR URLs.
// It returns ErrStacksUnsupported when gh stack is missing or disabled on the
// repository (exit code 9).
func (p *GitHubProvider) LinkStack(ctx context.Context, dir, base string, prs []PR) error {
	if len(prs) < 2 {
		return nil
	}
	args := make([]string, 0, 4+len(prs))
	args = append(args, "stack", "link", "--base", base)
	for _, pr := range prs {
		if strings.TrimSpace(pr.URL) == "" {
			return fmt.Errorf("cannot link PR #%d with empty URL", pr.Number)
		}
		args = append(args, pr.URL)
	}
	_, stderr, err := p.run(ctx, dir, "", args...)
	if err == nil {
		return nil
	}
	if isStacksUnsupported(stderr, err) {
		return ErrStacksUnsupported
	}
	return formatGHError("gh stack link", stderr, err)
}

func (p *GitHubProvider) viewPR(ctx context.Context, dir, ref string) (*PR, error) {
	stdout, stderr, err := p.run(ctx, dir, "", "pr", "view", ref, "--json", ghPRJSONFields)
	if err != nil {
		return nil, formatGHError("gh pr view", stderr, err)
	}
	var item ghPRJSON
	if err := json.Unmarshal([]byte(stdout), &item); err != nil {
		return nil, fmt.Errorf("parse gh pr view output: %w", err)
	}
	pr := item.toPR()
	return &pr, nil
}

func (p *GitHubProvider) run(ctx context.Context, dir, stdin string, args ...string) (string, string, error) {
	return p.runCommand(ctx, dir, stdin, "gh", args...)
}

func (p *GitHubProvider) runCommand(
	ctx context.Context,
	dir, stdin, name string,
	args ...string,
) (string, string, error) {
	fn := p.exec
	if fn == nil {
		fn = defaultExec
	}
	return fn(ctx, dir, stdin, name, args...)
}

func defaultExec(ctx context.Context, dir, stdin, name string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // fixed binary and structured arguments, no shell
	cmd.Dir = dir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

func isStacksUnsupported(stderr string, err error) bool {
	if errors.Is(err, exec.ErrNotFound) {
		return true
	}
	var ec exitCoder
	if errors.As(err, &ec) && ec.ExitCode() == 9 {
		return true
	}
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, `unknown command "stack"`) ||
		strings.Contains(lower, `unknown command 'stack'`)
}

func formatGHError(op, stderr string, err error) error {
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		return fmt.Errorf("%s: %w", op, err)
	}
	return fmt.Errorf("%s: %s: %w", op, msg, err)
}

type ghPRJSON struct {
	Number      int    `json:"number"`
	URL         string `json:"url"`
	HeadRefName string `json:"headRefName"`
	BaseRefName string `json:"baseRefName"`
	IsDraft     bool   `json:"isDraft"`
	State       string `json:"state"`
}

func (g ghPRJSON) toPR() PR {
	return PR{
		Number: g.Number,
		URL:    g.URL,
		Head:   g.HeadRefName,
		Base:   g.BaseRefName,
		Draft:  g.IsDraft,
		State:  g.State,
	}
}
