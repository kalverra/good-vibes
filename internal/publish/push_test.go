package publish

import (
	"errors"
	"testing"
)

func TestSafePush_States(t *testing.T) {
	t.Parallel()

	t.Run("fresh branch pushes without lease", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/feat"] = "sha-local"

		plan, err := SafePush(repo, "origin", "gv/feat", "")
		if err != nil {
			t.Fatalf("SafePush() error = %v", err)
		}
		if plan.Action != PushFastForward {
			t.Fatalf("Action = %q, want %q", plan.Action, PushFastForward)
		}
		if len(repo.pushes) != 1 || repo.pushes[0].leaseSHA != "" {
			t.Fatalf("pushes = %+v, want single non-lease push", repo.pushes)
		}
	})

	t.Run("up-to-date branch skips push", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/feat"] = "sha-1"
		repo.remoteRefs["origin/gv/feat"] = "sha-1"

		plan, err := SafePush(repo, "origin", "gv/feat", "sha-1")
		if err != nil {
			t.Fatalf("SafePush() error = %v", err)
		}
		if plan.Action != PushUpToDate {
			t.Fatalf("Action = %q, want %q", plan.Action, PushUpToDate)
		}
		if len(repo.pushes) != 0 {
			t.Fatalf("pushes = %+v, want 0", repo.pushes)
		}
	})

	t.Run("fast-forward branch pushes without lease", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/feat"] = "sha-2"
		repo.remoteRefs["origin/gv/feat"] = "sha-1"
		repo.ancestors["sha-1->sha-2"] = true

		plan, err := SafePush(repo, "origin", "gv/feat", "sha-1")
		if err != nil {
			t.Fatalf("SafePush() error = %v", err)
		}
		if plan.Action != PushFastForward {
			t.Fatalf("Action = %q, want %q", plan.Action, PushFastForward)
		}
		if len(repo.pushes) != 1 || repo.pushes[0].leaseSHA != "" {
			t.Fatalf("pushes = %+v, want single non-lease push", repo.pushes)
		}
	})

	t.Run("diverged matching PublishedHead uses force-with-lease", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/feat"] = "sha-rebased"
		repo.remoteRefs["origin/gv/feat"] = "sha-old"

		plan, err := SafePush(repo, "origin", "gv/feat", "sha-old")
		if err != nil {
			t.Fatalf("SafePush() error = %v", err)
		}
		if plan.Action != PushLease {
			t.Fatalf("Action = %q, want %q", plan.Action, PushLease)
		}
		if plan.LeaseSHA != "sha-old" {
			t.Fatalf("LeaseSHA = %q, want sha-old", plan.LeaseSHA)
		}
		if len(repo.pushes) != 1 || repo.pushes[0].leaseSHA != "sha-old" {
			t.Fatalf("pushes = %+v, want single lease push", repo.pushes)
		}
	})

	t.Run("diverged with foreign remote commits is refused", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/feat"] = "sha-local"
		repo.remoteRefs["origin/gv/feat"] = "sha-foreign"

		plan, err := SafePush(repo, "origin", "gv/feat", "sha-published")
		if !errors.Is(err, ErrRemoteDiverged) {
			t.Fatalf("SafePush() error = %v, want ErrRemoteDiverged", err)
		}
		if plan.Action != PushRefused {
			t.Fatalf("Action = %q, want %q", plan.Action, PushRefused)
		}
		if len(repo.pushes) != 0 {
			t.Fatalf("pushes = %+v, want 0", repo.pushes)
		}
	})

	t.Run("diverged with empty PublishedHead is refused", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/feat"] = "sha-local"
		repo.remoteRefs["origin/gv/feat"] = "sha-foreign"

		plan, err := SafePush(repo, "origin", "gv/feat", "")
		if !errors.Is(err, ErrRemoteDiverged) {
			t.Fatalf("SafePush() error = %v, want ErrRemoteDiverged", err)
		}
		if plan.Action != PushRefused {
			t.Fatalf("Action = %q, want %q", plan.Action, PushRefused)
		}
	})
}
