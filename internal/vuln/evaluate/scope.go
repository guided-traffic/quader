// Package evaluate is the evaluation of stored versions against advisory data and the lifecycle of findings
// (docs/spec/vulnerability-scanning.md R-VULN-009 to R-VULN-012, R-VULN-014; docs/developer/vulnerabilities.md, work
// package B): the commit hook and the remote miss (the [vuln.Evaluator] port), the jobs vuln-evaluate, vuln-rescan and
// vuln-findings-retention, the claims rule of R-VULN-010 and the repository hook that enqueues a rescan.
//
// It is a domain package. The formats' adapters reach it through the composition root as [Ecosystem] values, by structural
// typing ([match.Adapter]); it never imports a format.
package evaluate

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
)

// Ecosystem is one OSV ecosystem the installation scans: the formats that store its packages and the adapter that
// normalizes names and versions and orders versions (R-VULN-009).
type Ecosystem struct {
	// Name is the OSV ecosystem ("npm", "NuGet").
	Name string
	// Formats are the IDs of the formats whose repositories are matched in the ecosystem.
	Formats []string
	Adapter match.Adapter
	// Keys, when set, maps a stored version to the names the ecosystem's advisories use ([DebianKeys], [RPMKeys]); nil matches a version
	// under its own name.
	Keys Keys
	// Repositories, when set, says whether a repository of Formats is matched in the ecosystem, by its class, a remote's upstream URL
	// ("" for another class) and its stored document: a format with several ecosystems matches each repository in the one its settings or
	// its upstream name, or in none (formats.RepositoryEcosystems, ADR-714); named says that the settings do. Nil matches every repository
	// of Formats that stores packages.
	Repositories func(class repository.Class, upstreamURL string, document []byte) (matched, named bool)
}

// Scope is how a stored version relates to public advisories (R-VULN-010).
type Scope int

// The scopes. A version in scope [ScopeMatched] is evaluated; [ScopeInternal] is the evaluation state `internal`, and
// [ScopeNotCovered] the state `not_covered` of an unrecognised upstream.
const (
	ScopeMatched Scope = iota
	ScopeInternal
	ScopeNotCovered
)

// ClaimIndex is the replica's claim index (repository.Routing implements it): the claims that cover a name and the reach of a claim of
// scope members, from the per-replica copies and without a query.
type ClaimIndex interface {
	ClaimsFor(ctx context.Context, format, name string) ([]repository.ClaimMatch, error)
	// SharesVirtual reports whether the repositories repo and other, by id, are effective members of one virtual repository of the
	// format, nested ones included (R-REPO-018): where a claim of scope members of the one is in effect for the other (R-REPO-023).
	SharesVirtual(ctx context.Context, format string, repo, other int64) (bool, error)
}

// ClaimHolder is what the claims rule needs of the repository that holds a claim.
type ClaimHolder struct {
	Key      string
	Format   string
	Class    repository.Class
	Settings vuln.Settings
}

// counts reports whether a claim of the holder makes a name internal for the format: a local repository of the format that does
// not declare, with matchPublicAdvisories always, that it holds public packages.
func (h ClaimHolder) counts(format string) bool {
	return h.Class == repository.Local && h.Format == format && h.Settings.MatchPublicAdvisories != vuln.MatchAlways
}

// HolderIndex is a [ClaimIndex] that brings the holders of its claims with it, so that the rule does not read the repository
// snapshot: the index of a writing transaction (see txClaims), whose reads must stay on the transaction's connection.
type HolderIndex interface {
	ClaimIndex
	// Holder returns the holder of a claim the index returned; false when it knows none for the key.
	Holder(key string) (ClaimHolder, bool)
}

// ClaimRule is the internal-names rule of R-VULN-010, in one place for the evaluation and the client audits: a package name is
// internal where a namespace claim is in effect that covers it, held by a local repository of the format that does not set
// matchPublicAdvisories always. A repository with always declares that it holds public packages, so its claims serve routing only.
//
//   - [ClaimRule.Claim] decides for a version a local repository stores (Q-VULN-402, Q-VULN-9560);
//   - [ClaimRule.InternalNames] decides for a client audit, by the holders the audited repository reaches (Q-VULN-301);
//   - [ClaimRule.Claimant] asks for any claim of the installation: the claimed-name matches, which warn and hide nothing.
//
// Claims and their reach come from the claim index, the holder's setting from the snapshot: the rule costs no query. A [HolderIndex]
// brings the holders itself; the commit's evaluation uses one read in its transaction.
type ClaimRule struct {
	Claims ClaimIndex
	Repos  repository.Reader
}

// Claim reports whether a version of the name that the local repository repo (its id) stores is internal, and the key of the repository
// whose claim makes it so. fetched is the version's mark that a copy brought files of it out of a remote (package_versions.fetched): those
// are the public package of the name, as they are in the remote, whatever lies beside them, so no claim makes the version internal
// (Q-VULN-9560, Q-VULN-78610).
//
// The claim is the most specific claim's first holder that counts, among the claims in effect in the repository. These
// are the repository's own, those of a local repository it shares a virtual repository of the format with, and the global ones. The
// caller asks for a repository whose scope its names decide (matchPublicAdvisories auto), so its own claim needs no look at its
// setting, which the snapshot of this replica may not hold yet. Another holder the snapshot does not hold (a repository created on
// another replica a moment ago) counts only for a global claim: whether it reaches the repository is not known, and a guess would
// hide a finding.
func (r ClaimRule) Claim(ctx context.Context, format, name string, fetched bool, repo int64) (claimRepo string, internal bool, err error) {
	if r.Claims == nil || fetched {
		return "", false, nil
	}
	matches, err := r.Claims.ClaimsFor(ctx, format, name)
	if err != nil {
		return "", false, err
	}
	for _, m := range matches {
		if m.RepoID == repo {
			return m.Repository, true, nil
		}
		global := m.Scope == repository.ScopeGlobal
		if !global {
			shares, err := r.Claims.SharesVirtual(ctx, format, repo, m.RepoID)
			if err != nil {
				return "", false, err
			}
			if !shares {
				continue
			}
		}
		h, known, err := r.holder(ctx, m)
		if err != nil {
			return "", false, err
		}
		if known && h.counts(format) || !known && global {
			return m.Repository, true, nil
		}
	}
	return "", false, nil
}

// Claimant reports whether a claim of any local repository of the format covers the name, wherever it is in effect, and the key of
// its holder, "" for one this replica does not know yet: what a claimed-name match is recorded by. It hides nothing, so a holder the
// snapshot does not hold counts.
func (r ClaimRule) Claimant(ctx context.Context, format, name string) (claimRepo string, claimed bool, err error) {
	if r.Claims == nil {
		return "", false, nil
	}
	matches, err := r.Claims.ClaimsFor(ctx, format, name)
	if err != nil {
		return "", false, err
	}
	for _, m := range matches {
		h, known, err := r.holder(ctx, m)
		if err != nil {
			return "", false, err
		}
		if !known || h.counts(format) {
			return m.Repository, true, nil
		}
	}
	return "", false, nil
}

// holder is the holder of a claim, from the index when it brings its holders and from the replica's snapshot otherwise; known is
// false for a repository neither holds.
func (r ClaimRule) holder(ctx context.Context, m repository.ClaimMatch) (h ClaimHolder, known bool, err error) {
	if m.Repository == "" {
		return ClaimHolder{}, false, nil // the claim index knows the holder's id and this replica's snapshot does not
	}
	if holders, ok := r.Claims.(HolderIndex); ok {
		h, known = holders.Holder(m.Repository)
		return h, known, nil
	}
	name, err := qname.ParseRepo(m.Repository)
	if err != nil {
		return ClaimHolder{}, false, err // a claim naming no valid repository is corrupt data, not a holder to guess about
	}
	repo, err := r.Repos.ByName(ctx, name)
	if err != nil {
		if errs.KindOf(err) == errs.NotFound {
			return ClaimHolder{}, false, nil
		}
		return ClaimHolder{}, false, err
	}
	return ClaimHolder{Key: repo.Name.String(), Format: repo.Format, Class: repo.Class, Settings: repo.VulnerabilitySettings()}, true, nil
}

// Reach is what a client audit through one repository honours of the claims (R-VULN-010, Q-VULN-301): the local repositories
// whose claims make a name internal for that audit. It holds the audited repository when it is local, the local effective members
// of a virtual one (those of nested virtual repositories included, Q-VULN-371), and nothing for a remote; a holder that sets
// matchPublicAdvisories always is left out, as for [ClaimRule.Claim].
// Through a remote, or a virtual repository without the claiming member, a name means the public package a client fetches
// there, so the public advisories apply.
type Reach struct {
	holders map[string]bool
	ids     []int64
}

// Key is the text of the reach: the ids of its holders in order, "" for none. Two repositories with the same key withhold the
// same names, so a cached answer is shared by them and by no other.
func (h Reach) Key() string {
	parts := make([]string, len(h.ids))
	for i, id := range h.ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",")
}

// Reach resolves the reach of an audit through the repository from the replica's snapshot: one read, no query. A repository the
// snapshot does not hold (removed a moment ago) reaches nothing.
func (r ClaimRule) Reach(ctx context.Context, format string, through qname.Repo) (Reach, error) {
	if r.Repos == nil {
		return Reach{}, nil
	}
	repo, err := r.Repos.ByName(ctx, through)
	if err != nil {
		if errs.KindOf(err) == errs.NotFound {
			return Reach{}, nil
		}
		return Reach{}, err
	}
	var candidates []repository.Repository
	switch repo.Class {
	case repository.Local:
		candidates = []repository.Repository{repo}
	case repository.Virtual:
		// The effective members: the local and remote repositories the member list expands into, a nested virtual repository's own
		// members in its place (R-REPO-018, Q-VULN-371), so a claim of a local repository reached through one makes its names internal.
		candidates = repo.Members()
	}
	out := Reach{holders: map[string]bool{}}
	for _, m := range candidates {
		h := ClaimHolder{Key: m.Name.String(), Format: m.Format, Class: m.Class, Settings: m.VulnerabilitySettings()}
		if h.counts(format) && !out.holders[h.Key] {
			out.holders[h.Key] = true
			out.ids = append(out.ids, m.NumericID())
		}
	}
	slices.Sort(out.ids)
	return out, nil
}

// ReachKey is the [Reach.Key] of an audit through the repository: what keys a cached audit answer (the NuGet page).
func (r ClaimRule) ReachKey(ctx context.Context, format string, through qname.Repo) (string, error) {
	h, err := r.Reach(ctx, format, through)
	if err != nil {
		return "", err
	}
	return h.Key(), nil
}

// InternalNames reports which of the names are internal for a client audit through the repository (R-VULN-010, R-VULN-017,
// R-VULN-018): a claim of a holder in the audit's [Reach] covers the name. A claim whose holder the snapshot does not name is
// in no reach. It is the implementation of vuln.InternalNames; the map holds the internal names only. The claims
// come from the replica's claim index and the reach from its snapshot, so a call costs no query.
func (r ClaimRule) InternalNames(ctx context.Context, format string, through qname.Repo, names []string) (map[string]bool, error) {
	out := map[string]bool{}
	if r.Claims == nil || len(names) == 0 {
		return out, nil
	}
	reach, err := r.Reach(ctx, format, through)
	if err != nil || len(reach.holders) == 0 {
		return out, err
	}
	for _, n := range names {
		matches, err := r.Claims.ClaimsFor(ctx, format, n)
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			if reach.holders[m.Repository] {
				out[n] = true
				break
			}
		}
	}
	return out, nil
}

// repoView is what the evaluation needs of a repository: its facts and the scanning inputs. The hot path builds it from the
// replica's snapshot, a rescan from the repository row, so that it sees a setting committed just before it ran.
type repoView struct {
	ID        int64
	Key       string
	Format    string
	Class     repository.Class
	Ecosystem string
	Settings  vuln.Settings
	// UpstreamHost is the lowercased host of a remote repository's upstream URL.
	UpstreamHost string
}

// viewOf builds the view of a repository of the snapshot; false for a repository the scanning does not apply to (virtual, or
// a format without the adapter).
func viewOf(repo repository.Repository) (repoView, bool) {
	eco := repo.VulnerabilityEcosystem()
	if eco == "" || repo.Class == repository.Virtual {
		return repoView{}, false
	}
	id, err := strconv.ParseInt(repo.ID, 10, 64)
	if err != nil {
		return repoView{}, false
	}
	v := repoView{ID: id, Key: repo.Name.String(), Format: repo.Format, Class: repo.Class, Ecosystem: eco, Settings: repo.VulnerabilitySettings()}
	if rs, ok := repo.Remote(); ok {
		v.UpstreamHost = hostOf(rs.URL)
	}
	return v, true
}

// hostOf is the lowercased host name of a URL, "" for one that does not parse.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// scopeOf applies the table of R-VULN-010 with the rule given to a version of the name. For a local repository with
// matchPublicAdvisories auto the claims in effect there and whether the version holds fetched files decide ([ClaimRule.Claim]), and claimRepo names
// the repository whose claim made it internal.
func (s *Service) scopeOf(ctx context.Context, rv repoView, name string, fetched bool, rule ClaimRule) (sc Scope, claimRepo string, err error) {
	if sc, decided := repositoryScope(s.o.PublicUpstreams, rv); decided {
		return sc, "", nil
	}
	repo, internal, err := rule.Claim(ctx, rv.Format, name, fetched, rv.ID)
	if err != nil {
		return ScopeMatched, "", err
	}
	if internal {
		return ScopeInternal, repo, nil
	}
	return ScopeMatched, "", nil
}

// ScopeOf is the table of R-VULN-010 for a reader that is not the evaluation, the views of the report: the one scope function
// of the installation, the claim rule included (A5, Q-VULN-70). It reads the repository's own facts and the replica's claim
// index only; fetched is the stored version's mark, false for a name as a whole; claimRepo names the repository whose claim made the
// version internal. A repository the scanning does not apply to
// (virtual, or a format without the adapter) is [ScopeNotCovered].
func ScopeOf(ctx context.Context, repo repository.Repository, name string, fetched bool, rule ClaimRule, publicUpstreams map[string][]string) (
	sc Scope, claimRepo string, err error,
) {
	rv, ok := viewOf(repo)
	if !ok {
		return ScopeNotCovered, "", nil
	}
	s := &Service{rule: rule, o: Options{PublicUpstreams: publicUpstreams}}
	return s.scopeOf(ctx, rv, name, fetched, rule)
}

// publicUpstream reports whether the host is listed in vulnerabilities.matching.public_upstreams for the format.
func publicUpstream(public map[string][]string, format, host string) bool {
	if host == "" {
		return false
	}
	for _, h := range public[format] {
		if strings.EqualFold(h, host) {
			return true
		}
	}
	return false
}

// repositoryScope is the part of the table of R-VULN-010 that the repository alone decides: a remote repository by its
// matchPublicAdvisories and upstream host, a local one by always (matched) and never (internal). decided is false for a local
// repository with auto, whose scope depends on the name.
func repositoryScope(public map[string][]string, rv repoView) (sc Scope, decided bool) {
	if rv.Ecosystem == advisory.EcosystemOCI {
		// An image is read for what is inside it, so where it came from and who claims its name do not decide (R-VULN-010): the packages in
		// it are public packages whatever the image is called.
		if rv.Settings.MatchPublicAdvisories == vuln.MatchNever {
			return ScopeNotCovered, true
		}
		return ScopeMatched, true
	}
	switch rv.Class {
	case repository.Remote:
		switch rv.Settings.MatchPublicAdvisories {
		case vuln.MatchAlways:
			return ScopeMatched, true
		case vuln.MatchNever:
			return ScopeNotCovered, true
		}
		if publicUpstream(public, rv.Format, rv.UpstreamHost) {
			return ScopeMatched, true
		}
		return ScopeNotCovered, true
	case repository.Local:
		switch rv.Settings.MatchPublicAdvisories {
		case vuln.MatchAlways:
			return ScopeMatched, true
		case vuln.MatchNever:
			return ScopeInternal, true
		}
		return ScopeMatched, false
	}
	return ScopeNotCovered, true
}

// RepositoryCovered reports whether versions of the repository can be in scope, as the snapshot and the configured public
// upstreams (vulnerabilities.matching.public_upstreams by format) alone say (no query): false for a remote repository whose
// upstream is not public and for a local one with matchPublicAdvisories never, whose versions are never evaluated, so never
// pending (R-VULN-015, R-VULN-001). A local repository with auto is covered here, because a claimed name is internal and the
// name is not known to the caller (Q-VULN-75); a repository the evaluation does not apply to is covered as well, so that the
// answer never withholds less.
func RepositoryCovered(public map[string][]string, repo repository.Repository) bool {
	rv, ok := viewOf(repo)
	if !ok {
		return true
	}
	sc, decided := repositoryScope(public, rv)
	return !decided || sc == ScopeMatched
}

// NameDecides reports whether the scope of a version of the repository depends on its name and its mark fetched, which the claim rule
// decides (a local repository with matchPublicAdvisories auto, R-VULN-010); false where the repository alone decides and where the evaluation does
// not apply.
func NameDecides(public map[string][]string, repo repository.Repository) bool {
	rv, ok := viewOf(repo)
	if !ok {
		return false
	}
	_, decided := repositoryScope(public, rv)
	return !decided
}
