package publish

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

type pushCall struct {
	remote   string
	branch   string
	leaseSHA string
}

type fakeGitRepo struct {
	mu                 sync.Mutex
	refs               map[string]string
	remoteRefs         map[string]string // key: remote + "/" + branch
	localDefaultBranch string
	defaultBranch      string
	ancestors          map[string]bool // key: ancestorSHA + "->" + commitSHA
	pushErr            error
	pushes             []pushCall
}

func newFakeGitRepo() *fakeGitRepo {
	return &fakeGitRepo{
		refs:          make(map[string]string),
		remoteRefs:    make(map[string]string),
		defaultBranch: "main",
		ancestors:     make(map[string]bool),
	}
}

func (f *fakeGitRepo) RefHash(ref string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sha, ok := f.refs[ref]
	return sha, ok, nil
}

func (f *fakeGitRepo) RemoteBranchSHA(remote, branch string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sha, ok := f.remoteRefs[remote+"/"+branch]
	return sha, ok, nil
}

func (f *fakeGitRepo) LocalDefaultBranch(_ string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.localDefaultBranch == "" {
		return "", false, nil
	}
	return f.localDefaultBranch, true, nil
}

func (f *fakeGitRepo) DefaultBranch(remote string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.defaultBranch == "" {
		return "", fmt.Errorf("no default branch for %s", remote)
	}
	return f.defaultBranch, nil
}

func (f *fakeGitRepo) IsAncestor(commit, other string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if commit == other {
		return true, nil
	}
	return f.ancestors[commit+"->"+other], nil
}

func (f *fakeGitRepo) PushBranch(remote, branch, leaseSHA string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pushes = append(f.pushes, pushCall{
		remote:   remote,
		branch:   branch,
		leaseSHA: leaseSHA,
	})
	if f.pushErr != nil {
		return f.pushErr
	}
	if sha, ok := f.refs["refs/heads/"+branch]; ok {
		f.remoteRefs[remote+"/"+branch] = sha
	}
	return nil
}

type fakeProvider struct {
	mu        sync.Mutex
	readyErr  error
	prsByHead map[string]PR
	nextNum   int
	created   []PRRequest
	updated   []struct {
		number  int
		current PR
		req     PRRequest
	}
	linkCalls []struct {
		base string
		prs  []PR
	}
	linkErr   error
	squash    SquashSettings
	squashOK  bool
	squashErr error
}

func newFakeProvider() *fakeProvider {
	return &fakeProvider{
		prsByHead: make(map[string]PR),
		nextNum:   100,
	}
}

func (p *fakeProvider) Name() string { return "fake" }

func (p *fakeProvider) RepoURL(context.Context, string, string) (string, bool) {
	return "", false
}

func (p *fakeProvider) Permalink(base, sha, relPath string) string {
	return base + "/blob/" + sha + "/" + relPath
}

func (p *fakeProvider) EnsureReady(_ context.Context, _ string) error {
	return p.readyErr
}

func (p *fakeProvider) FindPR(_ context.Context, _, head string) (*PR, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pr, ok := p.prsByHead[head]
	if !ok {
		return nil, nil
	}
	copyPR := pr
	return &copyPR, nil
}

func (p *fakeProvider) CreatePR(_ context.Context, _ string, req PRRequest) (*PR, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nextNum++
	pr := PR{
		Number: p.nextNum,
		URL:    fmt.Sprintf("https://github.com/org/repo/pull/%d", p.nextNum),
		Head:   req.Head,
		Base:   req.Base,
		Draft:  req.Draft,
		State:  "OPEN",
	}
	p.prsByHead[req.Head] = pr
	p.created = append(p.created, req)
	return &pr, nil
}

func (p *fakeProvider) UpdatePR(_ context.Context, _ string, current PR, req PRRequest) (*PR, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	existing, ok := p.prsByHead[req.Head]
	if !ok {
		return nil, errors.New("not found")
	}
	existing.Number = current.Number
	if req.Base != "" {
		existing.Base = req.Base
	}
	p.prsByHead[req.Head] = existing
	p.updated = append(p.updated, struct {
		number  int
		current PR
		req     PRRequest
	}{number: current.Number, current: current, req: req})
	copyPR := existing
	return &copyPR, nil
}

func (p *fakeProvider) SquashSettings(context.Context, string) (SquashSettings, bool, error) {
	return p.squash, p.squashOK, p.squashErr
}

func (p *fakeProvider) LinkStack(_ context.Context, _, base string, prs []PR) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	cp := make([]PR, len(prs))
	copy(cp, prs)
	p.linkCalls = append(p.linkCalls, struct {
		base string
		prs  []PR
	}{base: base, prs: cp})
	return p.linkErr
}
