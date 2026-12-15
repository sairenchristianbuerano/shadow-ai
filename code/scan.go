package code

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/trustabl/shadow-ai/schema"
	"github.com/trustabl/shadow-ai/signatures"
)

// Analyzer states of one repo.
const (
	AnalyzerOK          = "ok"
	AnalyzerNotNeeded   = "not_needed"
	AnalyzerSkipped     = "skipped"
	AnalyzerUnavailable = "unavailable"
	AnalyzerFailed      = "failed"
)

// maxCommitterLookups is how many committer lookups one repo may make.
const maxCommitterLookups = 200

// Options says what Scan reads and how.
type Options struct {
	Repos           []RepoInput
	Bundle          *signatures.Bundle
	NoAnalyze       bool
	AnalyzerPath    string
	AnalyzerTimeout time.Duration
	Limits          Limits
	Now             time.Time
}

// RepoInput is one repo to scan. Name is any form schema.RepoName reads; Local
// means the history is the user's, so committers are read.
type RepoInput struct {
	Path, Name string
	Local      bool
}

// Candidate is a repo that may hold agents but was not analyzed.
type Candidate struct {
	Path, Framework, Language string
	Owner                     OwnerClaim
}

// RepoResult is what the scan found in one repo.
type RepoResult struct {
	Path, Name string
	Finding    *Finding
	Analyzer   string
	Agents     []Agent
	Setups     []RepoSetup
	Candidate  *Candidate
	LinkKeys   []string
	Gaps       []string
}

// Result is what the scan found in all repos. Gaps is the sorted union.
type Result struct {
	Repos           []RepoResult
	AnalyzerVersion string
	Gaps            []string
}

// analyzerState is the Analyzer, located at most once per scan.
type analyzerState struct {
	tried bool
	a     analyzer
	gap   string
}

// Scan reads each repo with the finder, runs the Analyzer on the repos that
// may hold agents and works out owners. It fails only for a nil bundle, no
// repos, a repo path that is not a readable folder, or a cancelled context.
func Scan(ctx context.Context, opt Options) (*Result, error) {
	if opt.Bundle == nil {
		return nil, errors.New("code scan needs a signatures bundle")
	}
	if len(opt.Repos) == 0 {
		return nil, errors.New("code scan needs at least one repo")
	}
	if opt.Limits == (Limits{}) {
		opt.Limits = DefaultLimits()
	}
	if opt.Now.IsZero() {
		opt.Now = time.Now()
	}
	res := &Result{}
	all := gaps{}
	az := &analyzerState{}
	for _, in := range opt.Repos {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r, err := scanRepo(ctx, opt, in, az)
		if err != nil {
			return nil, err
		}
		for _, g := range r.Gaps {
			all.add(g)
		}
		res.Repos = append(res.Repos, *r)
	}
	if az.gap == "" && az.tried {
		res.AnalyzerVersion = az.a.version
	}
	res.Gaps = all.list()
	return res, nil
}

// inWorkTree reports whether dir or a parent folder holds a .git entry.
func inWorkTree(dir string) bool {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return true
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}

func scanRepo(ctx context.Context, opt Options, in RepoInput, az *analyzerState) (*RepoResult, error) {
	abs, err := filepath.Abs(in.Path)
	if err != nil {
		return nil, fmt.Errorf("repo path %q is not usable", in.Path)
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("repo path %q is not a readable folder", in.Path)
	}
	if _, err := os.ReadDir(abs); err != nil {
		return nil, fmt.Errorf("repo path %q is not a readable folder", in.Path)
	}
	g := gaps{}
	r := &RepoResult{Path: in.Path}

	useGit := inWorkTree(abs)
	var git gitRunner
	gitOK := false
	if useGit {
		git, gitOK = lookGit()
	}

	// Name.
	if in.Name != "" {
		if n, ok := cleanRemote(in.Name); ok {
			r.Name = n
		}
	}
	if r.Name == "" {
		switch {
		case !useGit:
			g.add(GapRepoNoRemote)
		case !gitOK:
			g.add(GapGitNotInstalled)
		default:
			name, gap := remoteRepoName(ctx, git, abs)
			r.Name = name
			if gap != "" {
				g.add(gap)
			}
		}
	}

	f, err := find(ctx, abs, opt.Bundle, opt.Limits)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("repo path %q could not be read", in.Path)
	}
	r.Finding = f
	r.LinkKeys = append([]string(nil), f.LinkKeys...)
	for _, n := range f.Gaps {
		g.add(n)
	}

	if !f.Candidate() {
		r.Analyzer = AnalyzerNotNeeded
		r.Gaps = g.list()
		return r, nil
	}

	var a *analysis
	switch {
	case opt.NoAnalyze:
		r.Analyzer = AnalyzerSkipped
		g.add(GapAnalyzerSkipped)
	default:
		if !az.tried {
			az.tried = true
			az.a, az.gap = locateAnalyzer(ctx, opt.AnalyzerPath, opt.AnalyzerTimeout)
		}
		if az.gap != "" {
			r.Analyzer = AnalyzerUnavailable
			g.add(az.gap)
			break
		}
		data, gap := az.a.scan(ctx, abs)
		if gap == "" {
			a, err = decodeAnalysis(data)
			if err != nil {
				gap = GapAnalyzerBadOutput
				a = nil
			}
		}
		if gap != "" {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			r.Analyzer = AnalyzerFailed
			g.add(gap)
			break
		}
		r.Analyzer = AnalyzerOK
	}

	own := newOwnerLookup(ctx, opt, in, abs, f, git, useGit, gitOK, g)
	if a != nil {
		r.Agents = a.Agents
		for i := range r.Agents {
			r.Agents[i].Owner = own.claim(r.Agents[i].Path)
		}
		r.Setups = repoSetups(f, a, opt.Bundle)
		if a.FilesSkipped > 0 {
			g.add(GapAnalyzerFilesSkipped)
		}
		if a.RulesStale {
			g.add(GapAnalyzerRulesStale)
		}
		if a.RulesSkipped > 0 {
			g.add(GapAnalyzerRulesSkipped)
		}
		for _, s := range r.Setups {
			if !s.PartsRead {
				g.add(GapSetupPartsNotRead)
			}
		}
	} else {
		p, fw, lang := f.candidateFile()
		r.Candidate = &Candidate{Path: p, Framework: fw, Language: lang, Owner: own.claim(p)}
	}
	r.Gaps = g.list()
	return r, nil
}

// ownerLookup works out owner claims for the paths of one repo.
type ownerLookup struct {
	ctx       context.Context
	now       time.Time
	repo      string
	git       gitRunner
	co        codeOwners
	coRead    bool // CODEOWNERS was read, or there is none
	committer bool // committers apply (local repo inside a work tree)
	gitOK     bool
	broken    bool
	lookups   int
	g         gaps
}

func newOwnerLookup(ctx context.Context, opt Options, in RepoInput, abs string, f *Finding, git gitRunner, useGit, gitOK bool, g gaps) *ownerLookup {
	o := &ownerLookup{ctx: ctx, now: opt.Now, repo: abs, git: git, gitOK: gitOK, g: g,
		committer: in.Local && useGit, coRead: true}
	if f.CodeOwnersPath != "" {
		rfs := newRepoFS(abs, opt.Limits, g)
		if data, ok := rfs.read(f.CodeOwnersPath, opt.Limits.MaxFileBytes); ok {
			o.co = parseCodeOwners(data)
		} else {
			o.coRead = false
		}
	}
	if o.committer && !gitOK {
		g.add(GapGitNotInstalled)
	}
	return o
}

// claim gives the owner claim for a repo path (slash form).
func (o *ownerLookup) claim(path string) OwnerClaim {
	if path != "" {
		if p, ok := o.co.ownerOf(path); ok {
			return OwnerClaim{Via: ViaCodeOwners, Person: p, OwnerLooked: true}
		}
	}
	looked := o.coRead
	if o.committer && path != "" {
		switch {
		case !o.gitOK || o.broken:
			looked = false
		case o.lookups >= maxCommitterLookups:
			o.g.add(schema.GapSkippedCap)
			looked = false
		default:
			o.lookups++
			p, err := topCommitter(o.ctx, o.git, o.repo, path, o.now)
			switch {
			case err != nil:
				o.broken = true
				o.g.add(GapGitFailed)
				looked = false
			case p != "":
				return OwnerClaim{Via: ViaCommitter, Person: p, OwnerLooked: true}
			}
		}
	}
	return OwnerClaim{OwnerLooked: looked}
}
