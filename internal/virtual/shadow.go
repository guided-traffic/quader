package virtual

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// DefaultShadowRetryAfter is the Retry-After of shadow_check_unavailable when no circuit says how
// long it stays open (R-REPO-048).
const DefaultShadowRetryAfter = 30 * time.Second

// ShadowOutcome is the result of the shadowing check of R-REPO-048.
type ShadowOutcome struct {
	// Proceed says that the write may go on to its commit.
	Proceed bool
	// Code is shadows_remote_package or shadow_check_unavailable when Proceed is false.
	Code       string
	RetryAfter time.Duration
	// Undetermined is set when the write proceeds although a remote member could not be asked:
	// the publish's audit event records `shadowCheck: undetermined`.
	Undetermined bool
	// Why is why a remote member could not be asked: failed where one of them failed, else late; what Err tells a refused writer.
	Why Why
	// Unasked is set when no remote is known to serve the name and one of them could be asked only by a replica that contacts upstreams
	// (errs.ErrUpstreamElsewhere, the role api): the check decided nothing and counted nothing, whoever the caller is. Proceed is false,
	// and the write belongs to a job.
	Unasked bool
	// Shadowed are the pairs (V, R) in which R serves the name, for the security audit event
	// repository.remote_package_shadowed that the commit transaction records.
	Shadowed []repository.Exposure
	// Virtuals are the keys of the virtual repositories the write would shadow in and the caller
	// holds read on; the error body names them and never a remote member.
	Virtuals []string
	// InFront are the pairs of Shadowed the writer of an outcome that proceeds is told (Q-REPO-219780), and InFrontMore that they read
	// more: a pair whose virtual repository the caller does not read is left out, and a remote member they do not read has no name.
	InFront     []repository.InFrontPair
	InFrontMore bool
	// Outcome is the label of quader_shadow_checks_total; empty when the check did not run.
	Outcome string
	// Copies says that the local repository holds the name and only as copies of versions a remote repository fetched, and AutoClaims that
	// it claims a name by itself (local.autoClaim): what Err tells a refused writer.
	Copies, AutoClaims bool
	// Basis is the membership the exposure set was read from, which the publish's pre-commit step confirms
	// (repository.Routing.AutoClaim); the zero basis when the check read none.
	Basis repository.ShadowBasis
}

// Err is the refusal of an outcome that does not proceed: 403 shadows_remote_package naming the
// package and the virtual repositories the caller can read, with what a version of its own changes
// for a name the repository holds only as copies, or 503 shadow_check_unavailable with
// the reason and Retry-After, naming no remote repository, or errs.UpstreamElsewhere for a check that asked nobody (Unasked). It is nil for an outcome that proceeds.
func (o ShadowOutcome) Err(pkg string) error {
	if o.Proceed {
		return nil
	}
	if o.Unasked {
		return errs.UpstreamElsewhere()
	}
	if o.Code == errs.CodeShadowCheckUnavailable {
		return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether a remote repository already serves the package "+pkg+" could not be determined"+undeterminedBecause(o.Why),
			errs.WithRetryAfter(o.RetryAfter))
	}
	detail := "Publishing the package " + pkg + " would replace a package that a remote repository serves for the clients of the virtual repositories that contain this repository; a holder of manage decides that, or claims the name first."
	if o.Copies {
		detail = "This repository holds " + pkg + " only as copies of versions a remote repository fetched. A version published here is the repository's own: " +
			"the clients of the virtual repositories that contain this repository get it in front of the remote repository's versions"
		if o.AutoClaims {
			detail += ", and with the automatic claim only the versions stored here"
		}
		detail += ". A holder of manage decides that, or claims the name first."
	}
	return errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage, detail,
		errs.WithExtension("package", pkg), errs.WithExtension("virtualRepositories", o.Virtuals))
}

// undeterminedBecause ends the sentence of a refusal of a name that could not be checked.
func undeterminedBecause(w Why) string {
	switch w {
	case WhyLate:
		return ": a remote repository did not answer in time; retry later."
	case WhyFailed:
		return ": a remote repository refused the request, or its answer could not be used. Trying again does not help until that is mended: " +
			"test the connection of the remote repositories. A holder of manage can publish the name, or claims it first."
	}
	return ": a remote repository gave no usable answer in time; retry later."
}

// NameServers answers the shadowing check for a format without a package document (R-REPO-048, Q-REPO-270): it asks the remote member
// whether it serves the name in the scope of the virtual repository of the pair x, from the rows of the indexes the remote holds
// (the format's NameServer). Undetermined says the scope is not settled yet; the format enqueues what settles it, and the question is
// asked again as long as the asking allows. "Not served" goes by current indexes: one that is due is renewed first, and where that fails,
// one past its period decides as it is and one an invalidation covers leaves the name undetermined, with why. For a
// publish (Caller.Publish) of a format whose indexes stand beside the packages, the upstream itself is asked for them; an error with the
// cause errs.ErrUpstreamElsewhere says that this replica cannot.
type NameServers interface {
	ServesName(ctx context.Context, c Caller, x Exposure, name string, as Asking) (ProbeResult, error)
	// Directories reports whether the indexes of the format stand beside its packages (formats.NameIndexer): a configuration change then
	// asks a pair by Held, since ServesName without a path reads stored indexes alone.
	Directories(format string) bool
	// Held reads, without a request, what the names a local member holds beside the remote member of x still need of its upstream
	// (Q-REPO-8360). x.Remote is the remote member as it is stored: its settings are what the upstream is asked with. c is who the change is
	// made by.
	Held(ctx context.Context, c Caller, x Exposure, names []HeldName) HeldQuestion
}

// Asking says for whom a name server is asked and how long it may ask the upstream; the zero value is a first publish.
type Asking struct {
	Mode AskMode
	// Since is when the check of a configuration change began: an index the upstream confirmed later is current for it, whatever its period.
	Since time.Time
	// End is when the asking of AskUntil ends.
	End time.Time
}

// AskMode is what a name server may do for an answer.
type AskMode uint8

const (
	// AskPublish asks for what the answer lacks and waits for it as long as a publish waits (R-REPO-048).
	AskPublish AskMode = iota
	// AskLook reads what the remote stores once and sends no request: an index that is due leaves the name undetermined.
	AskLook
	// AskStored reads what the remote stores once and sends no request: an index past its period decides as it is.
	AskStored
	// AskUntil asks and waits until End, for a configuration change.
	AskUntil
	// AskRows reads the rows there are once and has nothing fetched, parsed or renewed: a name they list is served, every other one is
	// undetermined.
	AskRows
)

// HeldName is a package name a local member holds, with the path of the first file it holds of it, "" for none.
type HeldName struct{ Name, Path string }

// HeldAnswer is what a remote member answers for a held name. Why says of an undetermined one why an index set it needs was not settled:
// WhyLate where the question asked again in a moment may be answered, WhyFailed where one of its sets failed; Unread that the end of the
// asking came before the name was read, while no set of its own was asked for in vain.
type HeldAnswer struct {
	Outcome ProbeOutcome
	Why     Why
	Unread  bool
}

// HeldQuestion is the question of a configuration change to one pair of a virtual repository and a remote member (NameServers.Held).
type HeldQuestion interface {
	// Sets is how many index sets the upstream has to be asked for: those the remote stores no index of, and those whose index is due.
	Sets() int
	// Ask asks the upstream for the first most of them, together and until end, has the remote store what it finds, and answers each
	// name, in the order given, from what the remote stores then. After end it asks nothing. ctx is the request's own.
	Ask(ctx context.Context, most int, end time.Time) []HeldAnswer
}

// shadowResult is what one remote repository of the exposure set answered.
type shadowResult struct {
	outcome ProbeOutcome
	retry   time.Duration
	why     Why
	// unasked is set beside Undetermined when this replica contacts no upstream (errs.ErrUpstreamElsewhere).
	unasked bool
	err     error
}

// ShadowCheck is the shadowing check of R-REPO-048 for a write that would give the local repository
// a version of the package name. docPath is the canonical path of the package's document upstream
// (Format.PackageDocumentPath). origin says whether the version is the repository's own or an
// upstream's a copy brings under its name. It runs after the write was authorized and before the commit, and
// it holds no transaction: every read it makes is its own, and the probes run concurrently.
//
// The check does nothing when the local repository already holds an own version, or any version while an
// upstream's arrives, or when a claim of its own covers the name. Otherwise it asks each remote repository of the exposure set once, however many
// virtual repositories contain it: stored state first (a stored document that is not gone serves the
// name), then the engine's probe. The remote repository a copy takes its version from is not asked where the copy hides nothing of it
// (besideSource). A docPath of "" is a format without a package document: the pair is then asked of Options.Names in
// the scope of its virtual repository (Q-REPO-270), once per pair of the exposure set. On a replica that contacts no upstream a name that
// no stored document answers is Unasked. A negative entry is never read, and nothing is stored: a probe
// that stored the document would advertise versions on behalf of a publisher who need not hold the
// cache-fill action.
func (r *Resolver) ShadowCheck(ctx context.Context, c Caller, local repository.Repository, name, docPath string, origin repository.NameOrigin) (ShadowOutcome, error) {
	proceed := ShadowOutcome{Proceed: true}
	if local.Class != repository.Local {
		return proceed, nil
	}
	held, own, err := r.o.Locals.HoldsVersion(ctx, local, name)
	if err != nil || own || held && origin == repository.FetchedName {
		return proceed, err
	}
	covered, err := r.o.Router.CoveredByOwnClaim(ctx, local, name)
	if err != nil || covered {
		return proceed, err
	}
	set, basis, err := r.o.Router.ExposureSet(ctx, local, name)
	if err != nil {
		return ShadowOutcome{}, err
	}
	proceed.Basis = basis
	if set = r.besideSource(set, c, local, origin); len(set) == 0 {
		r.m.checked(local.Name.String(), OutcomeNoExposure)
		proceed.Outcome = OutcomeNoExposure
		return proceed, nil
	}

	// A package document is asked of each remote once; a name server is asked of each pair, because the scope is the virtual
	// repository's (Q-REPO-270).
	var remotes []Exposure
	seen := map[string]bool{}
	for _, x := range set {
		k := x.Remote.Name.String()
		if docPath == "" {
			k += " via " + x.Virtual.Name.String()
		}
		if !seen[k] {
			seen[k] = true
			remotes = append(remotes, x)
		}
	}
	key := func(x Exposure) string {
		if docPath == "" {
			return x.Remote.Name.String() + " via " + x.Virtual.Name.String()
		}
		return x.Remote.Name.String()
	}
	results := make(map[string]*shadowResult, len(remotes))
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, x := range remotes {
		wg.Add(1)
		// A panic in the probe of a remote, the format's code included, fails the check with the internal error a handler's panic
		// answers (R-ARCH-028); it never ends the replica.
		var res shadowResult
		panics.Go(r.o.Log, "a probe of the shadowing check", func() {
			res = r.serves(ctx, c, x, name, docPath)
		}, func(err error) {
			if err != nil {
				res = shadowResult{err: errs.Wrap(err, "virtual.shadow")}
			}
			mu.Lock()
			results[key(x)] = &res
			mu.Unlock()
			wg.Done()
		})
	}
	wg.Wait()

	var served, undetermined, unasked bool
	var retry time.Duration
	var why Why
	for _, x := range remotes {
		res := results[key(x)]
		if res.err != nil {
			return ShadowOutcome{}, res.err
		}
		switch res.outcome {
		case Served:
			served = true
		case Undetermined:
			undetermined, unasked = true, unasked || res.unasked
			retry, why = max(retry, res.retry), max(why, res.why)
		}
	}
	if unasked && !served {
		return ShadowOutcome{Unasked: true}, nil
	}
	if !served && !undetermined {
		r.m.checked(local.Name.String(), OutcomeClear)
		proceed.Outcome = OutcomeClear
		return proceed, nil
	}

	manage := r.holdsManage(c, local, name)
	out := ShadowOutcome{Basis: basis, Copies: held, AutoClaims: local.AutoClaim()}
	switch {
	case served:
		for _, x := range set {
			if results[key(x)].outcome == Served {
				out.Shadowed = append(out.Shadowed, x)
			}
		}
		read := r.readable(ctx, c, out.Shadowed, manage)
		out.Virtuals = read.virtuals(out.Shadowed)
		if manage {
			out.Proceed, out.Outcome = true, OutcomeShadowingApproved
			out.InFront, out.InFrontMore = read.pairs(out.Shadowed)
		} else {
			out.Code, out.Outcome = errs.CodeShadowsRemotePackage, OutcomeRefused
		}
	default:
		out.Undetermined, out.Why = true, why
		if manage {
			out.Proceed, out.Outcome = true, OutcomeUndeterminedAllowed
		} else {
			out.Code, out.Outcome = errs.CodeShadowCheckUnavailable, OutcomeUnavailable
			out.RetryAfter = retry
			if out.RetryAfter <= 0 {
				out.RetryAfter = DefaultShadowRetryAfter
			}
		}
	}
	r.m.checked(local.Name.String(), out.Outcome)
	return out, nil
}

// besideSource is the exposure set without the pairs of the remote repository the caller copies an upstream's version from, where the copy
// hides nothing of that remote (repository.CopyHidesNothing, Q-REPO-233980); the set itself for every other write. Whether the target is a
// priority member is what the set was read with, which the commit confirms (ShadowOutcome.Basis), not what the copy read of it before
// (Q-REPO-249710).
func (r *Resolver) besideSource(set []Exposure, c Caller, local repository.Repository, origin repository.NameOrigin) []Exposure {
	if origin != repository.FetchedName || c.CopiedFrom == 0 || r.o.FixedVersions == nil {
		return set
	}
	fixed := r.o.FixedVersions(local.Format)
	return slices.DeleteFunc(slices.Clone(set), func(x Exposure) bool {
		if x.Remote.NumericID() != c.CopiedFrom {
			return false
		}
		members := x.Virtual.Members()
		i := slices.IndexFunc(members, func(m repository.Repository) bool { return m.NumericID() == local.NumericID() })
		return i >= 0 && repository.CopyHidesNothing(fixed, members[i], x.Remote)
	})
}

// Exposure is a pair (V, R) of the exposure set.
type Exposure = repository.Exposure

// serves decides whether one remote repository serves the name (R-REPO-048 "Whether R serves n").
func (r *Resolver) serves(ctx context.Context, c Caller, x Exposure, name, docPath string) shadowResult {
	if docPath == "" {
		if r.o.Names == nil {
			return shadowResult{outcome: Undetermined}
		}
		pr, err := r.o.Names.ServesName(ctx, c, x, name, Asking{})
		if err != nil {
			if ctx.Err() != nil {
				return shadowResult{err: ctx.Err()}
			}
			return shadowResult{outcome: Undetermined, unasked: errs.IsUpstreamElsewhere(err)}
		}
		return shadowResult{outcome: pr.Outcome, retry: pr.RetryAfter, why: pr.Why}
	}
	if r.o.Remotes == nil {
		// Without the remote engine nothing can be asked, and an unreachable upstream fails closed.
		return shadowResult{outcome: Undetermined}
	}
	// The document's path and, for a format whose upstream holds it under one spelling of the name, the paths of the others
	// (ADR-701): stored state first for each, then a probe of each until one is served.
	paths := []string{docPath}
	if r.o.Spellings != nil {
		paths = append(paths, r.o.Spellings(x.Remote.Format, docPath)...)
	}
	for _, p := range paths {
		st, err := r.o.Remotes.EntryState(ctx, repoID(x.Remote), p)
		if err != nil {
			return shadowResult{err: err}
		}
		if st.Stored {
			// A stored document is served, also one the upstream deleted: the cache keeps serving it (R-REPO-029, Q-REPO-494). A folder
			// document (Ollama's tags) is stored with an entry below it (ADR-581).
			return shadowResult{outcome: Served}
		}
	}
	res := shadowResult{outcome: NotServed}
	for _, p := range paths {
		pr, err := r.o.Remotes.Probe(ctx, RemoteCall{
			Remote: x.Remote, Addressed: x.Virtual, Path: p, Package: name, Subject: c.Subject, Endpoint: c.Subject.Endpoint,
		})
		switch {
		case err != nil && ctx.Err() != nil:
			return shadowResult{err: ctx.Err()}
		case errs.IsUpstreamElsewhere(err):
			return shadowResult{outcome: Undetermined, unasked: true}
		case err != nil:
			// Every failure the engine did not classify is undetermined (step 5).
			res.outcome = Undetermined
		case pr.Outcome == Served:
			return shadowResult{outcome: Served}
		case pr.Outcome == Undetermined:
			res.outcome, res.retry, res.why = Undetermined, max(res.retry, pr.RetryAfter), max(res.why, pr.Why)
		}
	}
	return res
}

// holdsManage reports whether the caller holds manage on the name in the local repository, or
// content:bypass, which the decision point folds into the same question.
func (r *Resolver) holdsManage(c Caller, local repository.Repository, name string) bool {
	ok, err := r.o.Decider.CheckOn(c.Index, c.Subject, []authz.CheckItem{{Repository: local.Name, Package: name, Action: authz.Manage}})
	return err == nil && len(ok) == 1 && ok[0]
}

// readRepos are the repositories of the exposure set's pairs the caller holds read on.
type readRepos map[qname.Repo]bool

// readable asks once which virtual repositories of the pairs the caller holds read on (R-REPO-048 "The error body names the package and
// the virtual repositories"), and with remotes which of their remote members. A question that fails names none.
func (r *Resolver) readable(ctx context.Context, c Caller, pairs []Exposure, remotes bool) readRepos {
	var keys []qname.Repo
	seen := map[qname.Repo]bool{}
	ask := func(n qname.Repo) {
		if !seen[n] {
			seen[n] = true
			keys = append(keys, n)
		}
	}
	for _, x := range pairs {
		ask(x.Virtual.Name)
		if remotes {
			ask(x.Remote.Name)
		}
	}
	names, err := r.o.Decider.ReadableOn(ctx, c.Index, c.Subject, keys)
	if err != nil {
		return nil
	}
	read := make(readRepos, len(names))
	for _, n := range names {
		read[n] = true
	}
	return read
}

// virtuals are the keys of the virtual repositories of the pairs that are read, each once.
func (read readRepos) virtuals(pairs []Exposure) []string {
	out := []string{}
	for _, x := range pairs {
		if k := x.Virtual.Name.String(); read[x.Virtual.Name] && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// pairs are the first repository.MaxInFrontPairs pairs whose virtual repository is read, the remote member named where it is read too,
// and whether there are more of them. A virtual repository that is not read is neither named nor counted; a remote member that is not
// read makes one pair without a name for its virtual repository.
func (read readRepos) pairs(pairs []Exposure) (named []repository.InFrontPair, more bool) {
	for _, x := range pairs {
		if !read[x.Virtual.Name] {
			continue
		}
		p := repository.InFrontPair{Virtual: x.Virtual.Name.String()}
		if read[x.Remote.Name] {
			p.Remote = x.Remote.Name.String()
		}
		if slices.Contains(named, p) {
			continue
		}
		if len(named) == repository.MaxInFrontPairs {
			return named, true
		}
		named = append(named, p)
	}
	return named, false
}

// ReleasedName says where a package name comes from once the repository's automatic claim of it is removed (R-REPO-023, Q-UI-143400).
type ReleasedName struct {
	// Holds says that the repository holds a version of the name: it then comes first beside the remote members' versions.
	Holds bool
	// Asked says that a virtual repository then asks a remote member for the name; Pairs are those the caller reads, as an outcome of the
	// shadowing check names them, and More that there are more of them.
	Asked bool
	Pairs []repository.InFrontPair
	More  bool
}

// ReleasedName answers who serves the name once the local repository's own claim of exactly this name is removed, from stored
// configuration alone: no upstream is asked whether it has the package. ok is false for a caller who does not hold manage on the name, who
// could not remove the claim.
func (r *Resolver) ReleasedName(ctx context.Context, c Caller, local repository.Repository, name string) (out ReleasedName, ok bool, err error) {
	if !r.holdsManage(c, local, name) {
		return ReleasedName{}, false, nil
	}
	set, err := r.o.Router.ExposureWithoutClaim(ctx, local, name)
	if err != nil {
		return ReleasedName{}, false, err
	}
	if out.Holds, _, err = r.o.Locals.HoldsVersion(ctx, local, name); err != nil {
		return ReleasedName{}, false, err
	}
	out.Asked = len(set) > 0
	out.Pairs, out.More = r.readable(ctx, c, set, true).pairs(set)
	return out, true, nil
}
