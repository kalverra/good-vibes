package publish

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestParseGitHubRemoteURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		remoteURL string
		want      string
		wantOK    bool
	}{
		{
			name:      "ssh scp with .git",
			remoteURL: "git@github.com:kalverra/good-vibes.git",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "ssh scp without .git",
			remoteURL: "git@github.com:kalverra/good-vibes",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "ssh url with .git",
			remoteURL: "ssh://git@github.com/kalverra/good-vibes.git",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "https with .git",
			remoteURL: "https://github.com/kalverra/good-vibes.git",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "https without .git",
			remoteURL: "https://github.com/kalverra/good-vibes",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "non-github gitlab",
			remoteURL: "git@gitlab.com:kalverra/good-vibes.git",
			wantOK:    false,
		},
		{
			name:      "non-github https",
			remoteURL: "https://bitbucket.org/kalverra/good-vibes.git",
			wantOK:    false,
		},
		{
			name:      "local path",
			remoteURL: "/tmp/bare-repo.git",
			wantOK:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := parseGitHubRemoteURL(tt.remoteURL)
			if ok != tt.wantOK {
				t.Fatalf("parseGitHubRemoteURL(%q) ok = %v, want %v", tt.remoteURL, ok, tt.wantOK)
			}
			if got != tt.want {
				t.Fatalf("parseGitHubRemoteURL(%q) = %q, want %q", tt.remoteURL, got, tt.want)
			}
		})
	}
}

func TestGitHubProvider_RepoURL(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	ghView := ghCall{
		dir:  "/repo",
		name: "gh",
		args: []string{"repo", "view", "--json", "url", "-q", ".url"},
	}

	tests := []struct {
		name      string
		remoteURL string
		sshOut    string
		sshErr    error
		ghOut     string
		ghErr     error
		want      string
		wantOK    bool
		wantCalls []ghCall
	}{
		{
			name:      "literal https remote",
			remoteURL: "https://github.com/kalverra/good-vibes.git",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "literal scp remote",
			remoteURL: "git@github.com:kalverra/good-vibes.git",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "literal ssh url remote",
			remoteURL: "ssh://git@github.com/kalverra/good-vibes.git",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "scp alias resolving to github",
			remoteURL: "git@github.com-work:kalverra/good-vibes.git",
			sshOut:    "Host github.com-work\n  HostName github.com\n  User git\n",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{{
				dir:  "/repo",
				name: "ssh",
				args: []string{"-G", "github.com-work"},
			}},
		},
		{
			name:      "ssh url alias resolving to github",
			remoteURL: "ssh://git@gh-personal/kalverra/good-vibes",
			sshOut:    "hostname GitHub.com\n",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{{
				dir:  "/repo",
				name: "ssh",
				args: []string{"-G", "gh-personal"},
			}},
		},
		{
			name:      "alias resolving elsewhere falls through to gh",
			remoteURL: "git@corp-git:kalverra/good-vibes.git",
			sshOut:    "hostname gitlab.corp.internal\n",
			ghOut:     "https://github.com/kalverra/good-vibes\n",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{
				{dir: "/repo", name: "ssh", args: []string{"-G", "corp-git"}},
				ghView,
			},
		},
		{
			name:      "alias lookup failure falls through to gh",
			remoteURL: "git@github.com-work:kalverra/good-vibes.git",
			sshErr:    errors.New("ssh failed"),
			ghOut:     "https://github.com/kalverra/good-vibes\n",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{
				{dir: "/repo", name: "ssh", args: []string{"-G", "github.com-work"}},
				ghView,
			},
		},
		{
			name:      "host starting with dash never runs ssh",
			remoteURL: "git@-evil:kalverra/good-vibes.git",
			sshOut:    "hostname github.com\n",
			ghOut:     "https://github.com/kalverra/good-vibes\n",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{ghView},
		},
		{
			name:      "empty remote runs gh repo view",
			remoteURL: "",
			ghOut:     "https://github.com/kalverra/good-vibes\n",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{ghView},
		},
		{
			name:      "non-github remote falls through to gh",
			remoteURL: "https://bitbucket.org/kalverra/good-vibes.git",
			ghOut:     "https://github.com/kalverra/good-vibes\n",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{ghView},
		},
		{
			name:      "local path falls through to gh",
			remoteURL: "/tmp/bare-repo.git",
			ghOut:     "https://github.com/kalverra/good-vibes\n",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{ghView},
		},
		{
			name:      "gh failure",
			remoteURL: "",
			ghErr:     errors.New("gh failed"),
			wantOK:    false,
			wantCalls: []ghCall{ghView},
		},
		{
			name:      "gh empty output",
			remoteURL: "",
			ghOut:     "\n",
			wantOK:    false,
			wantCalls: []ghCall{ghView},
		},
		{
			name:      "gh http url",
			remoteURL: "",
			ghOut:     "http://github.com/kalverra/good-vibes\n",
			want:      "http://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{ghView},
		},
		{
			name:      "gh non-http scheme",
			remoteURL: "",
			ghOut:     "git://github.com/kalverra/good-vibes\n",
			wantOK:    false,
			wantCalls: []ghCall{ghView},
		},
		{
			name:      "gh url without an owner path",
			remoteURL: "",
			ghOut:     "https://github.com/\n",
			wantOK:    false,
			wantCalls: []ghCall{ghView},
		},
		{
			name:      "gh trailing slash is trimmed",
			remoteURL: "",
			ghOut:     "https://github.com/kalverra/good-vibes/\n",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
			wantCalls: []ghCall{ghView},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls []ghCall
			prov := NewGitHubProviderWithExec(
				func(ctx context.Context, dir, stdin, name string, args ...string) (string, string, error) {
					if _, ok := ctx.Deadline(); !ok {
						t.Fatalf("%s call has no timeout", name)
					}
					calls = append(calls, ghCall{dir: dir, stdin: stdin, name: name, args: args})
					switch name {
					case "ssh":
						return tt.sshOut, "", tt.sshErr
					case "gh":
						return tt.ghOut, "", tt.ghErr
					default:
						t.Fatalf("unexpected command %q", name)
						return "", "", nil
					}
				},
			)

			got, ok := prov.RepoURL(ctx, "/repo", tt.remoteURL)
			if ok != tt.wantOK {
				t.Fatalf("RepoURL(%q) ok = %v, want %v", tt.remoteURL, ok, tt.wantOK)
			}
			if got != tt.want {
				t.Fatalf("RepoURL(%q) = %q, want %q", tt.remoteURL, got, tt.want)
			}
			if !reflect.DeepEqual(calls, tt.wantCalls) {
				t.Fatalf("RepoURL(%q) calls = %+v, want %+v", tt.remoteURL, calls, tt.wantCalls)
			}
		})
	}
}

func TestGitHubProvider_Permalink(t *testing.T) {
	t.Parallel()

	prov := NewGitHubProviderWithExec(
		func(_ context.Context, _, _, _ string, _ ...string) (string, string, error) {
			t.Fatal("Permalink must not run a command")
			return "", "", nil
		},
	)

	got := prov.Permalink("https://github.com/kalverra/good-vibes", "abc123", "changes/feat/proposal.md")
	want := "https://github.com/kalverra/good-vibes/blob/abc123/changes/feat/proposal.md"
	if got != want {
		t.Fatalf("Permalink() = %q, want %q", got, want)
	}
}
