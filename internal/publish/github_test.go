package publish

import (
	"context"
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

type ghCall struct {
	dir   string
	stdin string
	name  string
	args  []string
}

type fakeExitErr int

func (e fakeExitErr) Error() string { return "exit error" }
func (e fakeExitErr) ExitCode() int { return int(e) }

func TestGitHubProvider_Commands(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("CreatePR draft and ready", func(t *testing.T) {
		t.Parallel()
		for _, draft := range []bool{true, false} {
			var calls []ghCall
			prov := NewGitHubProviderWithExec(
				func(_ context.Context, dir, stdin, name string, args ...string) (string, string, error) {
					calls = append(calls, ghCall{dir: dir, stdin: stdin, name: name, args: args})
					if len(args) >= 2 && args[0] == "pr" && args[1] == "create" {
						return "https://github.com/org/repo/pull/42\n", "", nil
					}
					return `{"number":42,"url":"https://github.com/org/repo/pull/42","headRefName":"gv/a","baseRefName":"main","isDraft":` +
						map[bool]string{true: "true", false: "false"}[draft] + `,"state":"OPEN"}`, "", nil
				},
			)

			pr, err := prov.CreatePR(ctx, "/repo", PRRequest{
				Head:  "gv/a",
				Base:  "main",
				Title: "Add feature A",
				Body:  "body text",
				Draft: draft,
			})
			if err != nil {
				t.Fatalf("CreatePR(draft=%v) error = %v", draft, err)
			}
			if pr.Number != 42 || pr.Draft != draft {
				t.Fatalf("CreatePR(draft=%v) = %+v", draft, pr)
			}
			if len(calls) != 2 {
				t.Fatalf("calls = %d, want 2", len(calls))
			}
			wantArgs := []string{
				"pr", "create", "--head", "gv/a", "--base", "main",
				"--title", "Add feature A", "--body-file", "-",
			}
			if draft {
				wantArgs = append(wantArgs, "--draft")
			}
			if !reflect.DeepEqual(calls[0].args, wantArgs) {
				t.Fatalf("create args = %v, want %v", calls[0].args, wantArgs)
			}
			if calls[0].stdin != "body text" {
				t.Fatalf("stdin = %q, want %q", calls[0].stdin, "body text")
			}
		}
	})

	t.Run("FindPR parses list response", func(t *testing.T) {
		t.Parallel()
		prov := NewGitHubProviderWithExec(
			func(_ context.Context, _, _, _ string, args ...string) (string, string, error) {
				want := []string{
					"pr",
					"list",
					"--head",
					"gv/a",
					"--state",
					"open",
					"--json",
					ghPRJSONFields,
					"--limit",
					"1",
				}
				if !reflect.DeepEqual(args, want) {
					t.Fatalf("list args = %v, want %v", args, want)
				}
				return `[{"number":7,"url":"https://github.com/org/repo/pull/7","headRefName":"gv/a","baseRefName":"main","isDraft":true,"state":"OPEN"}]`, "", nil
			},
		)

		pr, err := prov.FindPR(ctx, "/repo", "gv/a")
		if err != nil {
			t.Fatalf("FindPR() error = %v", err)
		}
		if pr == nil || pr.Number != 7 || !pr.Draft {
			t.Fatalf("FindPR() = %+v", pr)
		}
	})

	t.Run("LinkStack passes PR URLs and maps unsupported errors", func(t *testing.T) {
		t.Parallel()
		var gotArgs []string
		prov := NewGitHubProviderWithExec(
			func(_ context.Context, _, _, _ string, args ...string) (string, string, error) {
				gotArgs = args
				return "", "", nil
			},
		)
		prs := []PR{
			{Number: 1, URL: "https://github.com/org/repo/pull/1"},
			{Number: 2, URL: "https://github.com/org/repo/pull/2"},
			{Number: 3, URL: "https://github.com/org/repo/pull/3"},
		}
		if err := prov.LinkStack(ctx, "/repo", "main", prs); err != nil {
			t.Fatalf("LinkStack() error = %v", err)
		}
		want := []string{
			"stack", "link", "--base", "main",
			"https://github.com/org/repo/pull/1",
			"https://github.com/org/repo/pull/2",
			"https://github.com/org/repo/pull/3",
		}
		if !reflect.DeepEqual(gotArgs, want) {
			t.Fatalf("LinkStack args = %v, want %v", gotArgs, want)
		}

		for _, tc := range []struct {
			name   string
			stderr string
			err    error
		}{
			{name: "exit code 9", err: fakeExitErr(9)},
			{name: "unknown command", stderr: `unknown command "stack" for "gh"`, err: fakeExitErr(1)},
			{name: "exec not found", err: exec.ErrNotFound},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				p := NewGitHubProviderWithExec(
					func(_ context.Context, _, _, _ string, _ ...string) (string, string, error) {
						return "", tc.stderr, tc.err
					},
				)
				err := p.LinkStack(ctx, "/repo", "main", prs)
				if !errors.Is(err, ErrStacksUnsupported) {
					t.Fatalf("LinkStack() error = %v, want ErrStacksUnsupported", err)
				}
			})
		}
	})
}

func TestGitHubProvider_UpdatePR(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const stackBaseErr = "GraphQL: Cannot change the base branch because the pull request " +
		"is part of a stack. (updatePullRequest)"

	updatePR := func(t *testing.T, current PR, req PRRequest, editErr error, stderr string) ([]string, *PR, error) {
		t.Helper()
		var calls []ghCall
		prov := NewGitHubProviderWithExec(
			func(_ context.Context, dir, stdin, name string, args ...string) (string, string, error) {
				calls = append(calls, ghCall{dir: dir, stdin: stdin, name: name, args: args})
				if len(args) >= 2 && args[0] == "pr" && args[1] == "edit" {
					return "", stderr, editErr
				}
				return `{"number":42,"url":"https://github.com/org/repo/pull/42",` +
					`"headRefName":"gv/a","baseRefName":"` + current.Base +
					`","isDraft":false,"state":"OPEN"}`, "", nil
			},
		)
		pr, err := prov.UpdatePR(ctx, "/repo", current, req)
		if err != nil {
			return nil, nil, err
		}
		return calls[0].args, pr, nil
	}

	t.Run("never passes --draft or an unchanged base", func(t *testing.T) {
		t.Parallel()
		args, pr, err := updatePR(
			t,
			PR{Number: 42, Base: "main"},
			PRRequest{Head: "gv/a", Base: "main", Title: "Updated title", Body: "updated body", Draft: true},
			nil,
			"",
		)
		if err != nil {
			t.Fatalf("UpdatePR() error = %v", err)
		}
		if pr == nil || pr.Number != 42 || pr.Draft {
			t.Fatalf("UpdatePR() = %+v", pr)
		}
		wantArgs := []string{"pr", "edit", "42", "--title", "Updated title", "--body-file", "-"}
		if !reflect.DeepEqual(args, wantArgs) {
			t.Fatalf("edit args = %v, want %v", args, wantArgs)
		}
	})

	t.Run("passes --base only when the base changes", func(t *testing.T) {
		t.Parallel()
		args, _, err := updatePR(
			t,
			PR{Number: 42, Base: "main"},
			PRRequest{Head: "gv/a", Base: "release/v1", Title: "Updated title", Body: "updated body"},
			nil,
			"",
		)
		if err != nil {
			t.Fatalf("UpdatePR() error = %v", err)
		}
		wantArgs := []string{
			"pr", "edit", "42",
			"--title", "Updated title", "--body-file", "-",
			"--base", "release/v1",
		}
		if !reflect.DeepEqual(args, wantArgs) {
			t.Fatalf("edit args = %v, want %v", args, wantArgs)
		}
	})

	t.Run("explains a stacked base change", func(t *testing.T) {
		t.Parallel()
		prov := NewGitHubProviderWithExec(
			func(_ context.Context, _, _, _ string, _ ...string) (string, string, error) {
				return "", stackBaseErr, fakeExitErr(1)
			},
		)

		_, err := prov.UpdatePR(ctx, "/repo", PR{Number: 42, Base: "main"}, PRRequest{
			Head:  "gv/a",
			Base:  "release/v1",
			Title: "Updated title",
			Body:  "updated body",
		})
		if err == nil {
			t.Fatal("UpdatePR() error = nil, want stack constraint error")
		}
		for _, want := range []string{"PR #42", "part of a GitHub stack", "gh stack"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("UpdatePR() error = %v, want %q", err, want)
			}
		}
	})
}

func TestGitHubProvider_SquashSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("reads the repository settings", func(t *testing.T) {
		t.Parallel()
		var gotArgs []string
		prov := NewGitHubProviderWithExec(
			func(_ context.Context, _, _, name string, args ...string) (string, string, error) {
				if name != "gh" {
					t.Fatalf("command = %q, want gh", name)
				}
				gotArgs = args
				return `{"allow_squash_merge":true,"squash_merge_commit_title":"PR_TITLE",` +
					`"squash_merge_commit_message":"PR_BODY"}`, "", nil
			},
		)

		got, ok, err := prov.SquashSettings(ctx, "/repo")
		if err != nil {
			t.Fatalf("SquashSettings() error = %v", err)
		}
		if !ok {
			t.Fatal("SquashSettings() ok = false, want true")
		}
		want := SquashSettings{AllowSquash: true, Title: "PR_TITLE", Message: "PR_BODY"}
		if got != want {
			t.Fatalf("SquashSettings() = %+v, want %+v", got, want)
		}
		if want := []string{"api", "repos/{owner}/{repo}"}; !reflect.DeepEqual(gotArgs, want) {
			t.Fatalf("args = %v, want %v", gotArgs, want)
		}
	})

	t.Run("a read error has no answer", func(t *testing.T) {
		t.Parallel()
		prov := NewGitHubProviderWithExec(
			func(_ context.Context, _, _, _ string, _ ...string) (string, string, error) {
				return "", "HTTP 403: Resource not accessible by integration", fakeExitErr(1)
			},
		)

		_, ok, err := prov.SquashSettings(ctx, "/repo")
		if err == nil || ok {
			t.Fatalf("SquashSettings() = ok %v, err %v; want a silent failure", ok, err)
		}
		if !strings.Contains(err.Error(), "gh api repos/{owner}/{repo}") {
			t.Fatalf("SquashSettings() error = %v, want the gh api operation", err)
		}
	})
}
