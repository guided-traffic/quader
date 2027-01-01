package repository

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Namespace claims (R-REPO-023). A claim is a name pattern on a local repository;
// the claims decide where a name resolves from in the virtual repositories that
// the claiming repository takes part in. This file holds the pattern form, the
// per-replica claim index, and the API service (read and replace the manual set
// of a repository under If-Match on claims_version). The routing that uses the
// index and the auto claim of a first publish are in routing.go.

// Limits of R-REPO-023.
const (
	// MaxClaims is the number of manual claims of one repository. The automatic ones never take the place of a manual one: a prefix
	// claim is what protects the names a full repository claims no longer (Q-REPO-747).
	MaxClaims = 1000
	// MaxAutoClaims is the number of automatic claims of one repository, counted apart: the claims of first publishes never keep a
	// person from claiming a prefix, and a first publish beyond them goes on without its claim (Q-REPO-106, Q-REPO-747).
	MaxAutoClaims = 10000
	// MaxClaimPatternLength is the length of a claim or pin-rule pattern in
	// bytes: that of every pattern. No format's package name is longer
	// (Q-REPO-746), so every name a local repository takes can be claimed.
	MaxClaimPatternLength = MaxPatternLength
)

// The claim scopes and sources (R-REPO-023).
const (
	ScopeMembers = "members"
	ScopeGlobal  = "global"

	SourceManual = "manual"
	SourceAuto   = "auto"
)

// EventClaimsChanged is the audit event of a change of a repository's claims,
// made through the API or by the auto claim of a first publish (R-OPS-016); it is
// registered in internal/audit/events_repository.go.
const EventClaimsChanged = "repository.claims_changed"

const (
	codeClaimOverlaps = "claim_overlaps"
)

type claimKind uint8

const (
	claimExact claimKind = iota
	claimStar
	claimGlobstar
)

// ClaimPattern is a claim or pin-rule pattern: an exact name, or a literal
// (possibly empty) followed by one trailing `*` or `**`. These are the forms for
// which "most specific wins" is a total order (R-REPO-023). It matches what the
// matcher of R-AUTHZ-005 matches for these forms, so `*` stops at `/`, by
// comparing the literal.
type ClaimPattern struct {
	literal string
	kind    claimKind
}

// ParseClaimPattern parses a name pattern that is already folded with the name
// rule of its format. A pattern outside the two forms is refused.
func ParseClaimPattern(p string) (ClaimPattern, error) {
	if len(p) > MaxClaimPatternLength {
		return ClaimPattern{}, errors.New("a claim or pin-rule pattern is at most " + strconv.Itoa(MaxClaimPatternLength) + " bytes")
	}
	if _, err := CompilePattern(SubjectName, p); err != nil {
		return ClaimPattern{}, err
	}
	rs := []rune(p)
	var lit strings.Builder
	kind := claimExact
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '\\':
			i++ // CompilePattern refused a lone trailing backslash
			lit.WriteRune(rs[i])
		case '?':
			return ClaimPattern{}, errors.New(`a claim or pin-rule pattern is an exact name or a literal followed by one trailing "*" or "**"; "?" is not allowed`)
		case '*':
			for _, r := range rs[i:] {
				if r != '*' {
					return ClaimPattern{}, errors.New(`a claim or pin-rule pattern is an exact name or a literal followed by one trailing "*" or "**"; a wildcard is allowed only at the end`)
				}
			}
			kind = claimStar
			if len(rs)-i > 1 {
				kind = claimGlobstar
			}
			i = len(rs)
		default:
			lit.WriteRune(rs[i])
		}
	}
	return ClaimPattern{literal: lit.String(), kind: kind}, nil
}

// parseFolded folds a pattern with the name rule of the format and parses it.
func parseFolded(cat *catalog.Registry, format, raw string) (ClaimPattern, error) {
	folded, ok := cat.NormalizeName(format, raw)
	if !ok {
		return ClaimPattern{}, errors.New("not a package name or name prefix of this format")
	}
	return ParseClaimPattern(folded)
}

// String is the folded form that is stored and shown.
func (c ClaimPattern) String() string {
	var b strings.Builder
	for _, r := range c.literal {
		if r == '\\' || r == '*' || r == '?' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	switch c.kind {
	case claimStar:
		b.WriteByte('*')
	case claimGlobstar:
		b.WriteString("**")
	}
	return b.String()
}

// Match reports whether the pattern covers a normalized name.
func (c ClaimPattern) Match(name string) bool {
	rest, ok := strings.CutPrefix(name, c.literal)
	switch c.kind {
	case claimExact:
		return ok && rest == ""
	case claimStar:
		return ok && !strings.Contains(rest, "/")
	}
	return ok
}

// rank orders patterns that match one name: an exact name beats any wildcard
// pattern, a longer literal beats a shorter one, and with equal literals a
// trailing `*` beats `**` (R-REPO-023 "most specific wins").
func (c ClaimPattern) rank() int { return c.rankIn(0) }

// rankIn is rank on a longer spelling of the name the pattern matched: extra is what that one has more at its start (ruleFor).
func (c ClaimPattern) rankIn(extra int) int {
	switch c.kind {
	case claimExact:
		return 1 << 30
	case claimStar:
		return (len(c.literal)+extra)*4 + 2
	}
	return (len(c.literal)+extra)*4 + 1
}

func (c ClaimPattern) moreSpecific(o ClaimPattern) bool { return c.rank() > o.rank() }
func (c ClaimPattern) sameRank(o ClaimPattern) bool     { return c.rank() == o.rank() }

// Overlaps reports whether some name is covered by both patterns.
func (c ClaimPattern) Overlaps(o ClaimPattern) bool {
	switch {
	case c.kind == claimExact && o.kind == claimExact:
		return c.literal == o.literal
	case c.kind == claimExact:
		return o.Match(c.literal)
	case o.kind == claimExact:
		return c.Match(o.literal)
	}
	a, b := c, o
	if len(a.literal) > len(b.literal) {
		a, b = b, a
	}
	if !strings.HasPrefix(b.literal, a.literal) {
		return false
	}
	return a.kind == claimGlobstar || !strings.Contains(b.literal[len(a.literal):], "/")
}

// claimRef is the value a claim carries in the index.
type claimRef struct {
	repoID int64
	scope  string
	source string
}

// claimHit is a claim that covers a name.
type claimHit struct {
	claimRef
	pattern ClaimPattern
}

// claimIndex is every claim of the installation, one set of patterns per format
// (R-REPO-023). A lookup costs no query.
type claimIndex struct {
	byFormat map[string]*patSet[claimRef]
	// gone leaves out the claims of the repositories it reports (nil: none), see without.
	gone func(int64) bool
	// released is the one claim left out beside them, see withoutClaim; the zero claim leaves out none.
	released basisClaim
}

// without is the index without the claims of the repositories gone reports; it shares the sets. The shadowing checks use it for the
// claims of a repository being deleted, which routing keeps until the deletion job removes the row (Q-REPO-106, Q-REPO-530).
func (x *claimIndex) without(gone func(int64) bool) *claimIndex {
	return &claimIndex{byFormat: x.byFormat, gone: gone, released: x.released}
}

// withoutClaim is the index without one claim of a repository, as the claims stand once it is removed; it shares the sets.
func (x *claimIndex) withoutClaim(repoID int64, pattern string) *claimIndex {
	return &claimIndex{byFormat: x.byFormat, gone: x.gone, released: basisClaim{repo: repoID, pattern: pattern}}
}

// deletingIn reports the repositories the snapshot shows being deleted.
func deletingIn(snap *snapshot) func(int64) bool {
	return func(id int64) bool {
		r, ok := snap.byID(id)
		return ok && r.Lifecycle == Deleting
	}
}

func buildClaimIndex(rows []q.ListNamespaceClaimsRow, log *slog.Logger) *claimIndex {
	x := &claimIndex{byFormat: map[string]*patSet[claimRef]{}}
	for _, r := range rows {
		pat, err := ParseClaimPattern(r.Pattern) // stored folded
		if err != nil {
			log.Error("repository: a stored claim does not parse and protects nothing", "repository", r.RepoID, "pattern", r.Pattern, "error", err)
			continue
		}
		t := x.byFormat[r.Format]
		if t == nil {
			t = &patSet[claimRef]{}
			x.byFormat[r.Format] = t
		}
		t.add(pat, claimRef{repoID: r.RepoID, scope: r.Scope, source: r.Source})
	}
	return x
}

// lookup returns every claim of the format that covers the normalized name, the
// most specific first; claims of equal specificity are in the order of their
// repository ids.
func (x *claimIndex) lookup(format, name string) []claimHit {
	t := x.byFormat[format]
	if t == nil || name == "" {
		return nil
	}
	var out []claimHit
	for _, e := range t.matches(name) {
		if x.released.repo == e.val.repoID && x.released.pattern == e.pat.String() {
			continue
		}
		if x.gone == nil || !x.gone(e.val.repoID) {
			out = append(out, claimHit{claimRef: e.val, pattern: e.pat})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].pattern.sameRank(out[j].pattern) {
			return out[i].pattern.moreSpecific(out[j].pattern)
		}
		return out[i].repoID < out[j].repoID
	})
	return out
}

// StoredClaim is a claim as a caller read it from the table, for [MatchClaims].
type StoredClaim struct {
	RepoID     int64
	Repository string
	Pattern    string
	Scope      string
	Source     string
}

// MatchClaims returns the claims that cover the normalized name in the order of [Routing.ClaimsFor]: the most specific first,
// equal specificity by repository id. It is for a caller that holds the claims from a read of its own transaction and must not
// load the replica's index (which loads through the pool); the pattern semantics and the order are those of the index. A
// stored pattern that does not parse protects nothing, as in the index.
func MatchClaims(claims []StoredClaim, name string) []ClaimMatch {
	if name == "" {
		return nil
	}
	type hit struct {
		c StoredClaim
		p ClaimPattern
	}
	var hits []hit
	for _, c := range claims {
		p, err := ParseClaimPattern(c.Pattern)
		if err != nil || !p.Match(name) {
			continue
		}
		hits = append(hits, hit{c, p})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if !hits[i].p.sameRank(hits[j].p) {
			return hits[i].p.moreSpecific(hits[j].p)
		}
		return hits[i].c.RepoID < hits[j].c.RepoID
	})
	out := make([]ClaimMatch, len(hits))
	for i, h := range hits {
		out[i] = ClaimMatch{Repository: h.c.Repository, RepoID: h.c.RepoID, Pattern: h.p.String(), Scope: h.c.Scope, Source: h.c.Source}
	}
	return out
}

// mostSpecific keeps the hits that share the highest rank. hits are sorted.
func mostSpecific(hits []claimHit) []claimHit {
	n := 0
	for n < len(hits) && hits[n].pattern.sameRank(hits[0].pattern) {
		n++
	}
	return hits[:n]
}

// Claim is one claim of a repository as the API shows it.
type Claim struct {
	Pattern   string
	Source    string
	Scope     string
	CreatedAt time.Time
	// Reservation is the claim's reservation (R-AUTHZ-018 rule 1), nil for a claim without one.
	Reservation *Reservation
}

// ClaimSet is the claims of a repository with the revision they were read at
// (the ETag of the resource) and, after a write, the warnings of the write.
type ClaimSet struct {
	// Claims are the manual claims, with the automatic ones where the read asked for them.
	Claims []Claim
	// Auto is the number of the automatic claims, at most MaxAutoClaims but for a replay of the revocation journal.
	Auto     int64
	Version  int64
	Warnings []Warning
}

// ClaimEntry is one manual claim of a write.
type ClaimEntry struct {
	Pattern string
	// Scope is "members" or "global"; empty means "members".
	Scope string
	// Reservation is the claim's reservation, nil for a claim without one (R-AUTHZ-018 rule 1).
	Reservation *ReservationEntry
}

// ClaimInput is the body of PUT .../claims: the complete set of manual claims,
// and the automatic claims to remove (R-REPO-023). Automatic claims that are not
// listed in RemoveAuto stay.
type ClaimInput struct {
	Claims     []ClaimEntry
	RemoveAuto []string
	// ResolveOwner resolves the owner references of the reservations in the write's transaction; needed when a claim
	// names an owner.
	ResolveOwner OwnerResolver
}

// GlobalGuard decides whether the caller may write a global claim, which needs
// repositories:write-config where a members claim needs only manage on the
// repository (R-REPO-023). The service calls it, inside the write transaction,
// when the request adds, keeps, narrows or removes a global claim; its error is
// returned as it is.
type GlobalGuard func(ctx context.Context) error

// claimsPayload is the payload of a change of the area claims.
type claimsPayload struct {
	ID  string `json:"id"`
	Key string `json:"key"`
	Op  string `json:"op"`
}

// Claims implements GET .../claims: the manual claims of a repository from PostgreSQL,
// the number of its automatic ones and their revision; includeAuto lists the automatic
// ones too (Q-REPO-747). A repository that cannot hold claims (not local, or of a
// format without claims) has none.
func (s *Service) Claims(ctx context.Context, name qname.Repo, includeAuto bool) (ClaimSet, error) {
	var out ClaimSet
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.GetRepositoryByName(ctx, q.GetRepositoryByNameParams{Project: name.Project, Key: name.Key})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound(name)
		}
		out, err = claimSetOf(ctx, qs, rows[0].ID, includeAuto)
		out.Version = rows[0].ClaimsVersion
		return err
	})
	if err != nil {
		return ClaimSet{}, err
	}
	return out, nil
}

// claimSetOf reads the claims of a repository with the owners of the reservations, and the number of the automatic claims.
func claimSetOf(ctx context.Context, qs *q.Queries, repoID int64, includeAuto bool) (ClaimSet, error) {
	claims, err := storedClaims(ctx, qs, repoID, includeAuto)
	if err != nil {
		return ClaimSet{}, err
	}
	auto, err := qs.CountAutoClaims(ctx, repoID)
	if err != nil {
		return ClaimSet{}, err
	}
	owners, err := storedReservations(ctx, qs, repoID, claims)
	if err != nil {
		return ClaimSet{}, err
	}
	return ClaimSet{Claims: toClaims(claims, owners), Auto: auto}, nil
}

// storedClaims are the claims of a repository in the order of their patterns; without includeAuto the manual ones alone.
func storedClaims(ctx context.Context, qs *q.Queries, repoID int64, includeAuto bool) ([]q.ListRepositoryClaimsRow, error) {
	if includeAuto {
		return qs.ListRepositoryClaims(ctx, repoID)
	}
	manual, err := qs.ListManualClaims(ctx, repoID)
	if err != nil {
		return nil, err
	}
	rows := make([]q.ListRepositoryClaimsRow, len(manual))
	for i, m := range manual {
		rows[i] = q.ListRepositoryClaimsRow(m)
	}
	return rows, nil
}

// toClaims is the claims as the API shows them; owners are the owners of the reservations by pattern (storedReservations).
func toClaims(rows []q.ListRepositoryClaimsRow, owners map[string][]ClaimOwner) []Claim {
	out := make([]Claim, len(rows))
	for i, r := range rows {
		out[i] = Claim{Pattern: r.Pattern, Source: r.Source, Scope: r.Scope, CreatedAt: r.CreatedAt.Time, Reservation: reservationOf(r.Reserved, owners[r.Pattern])}
	}
	return out
}

// wantClaims is a validated PUT: the manual set by pattern, and the automatic
// claims to drop.
type wantClaims struct {
	scope      map[string]string
	order      []string
	removeAuto []string
	// reserve holds the owner references of the claims that carry a reservation, by pattern; index the position of a pattern
	// in the body, for the pointers of a later check.
	reserve map[string][]string
	index   map[string]int
}

// parseClaimInput checks the two lists of a write: their counts first, before an entry of either is parsed (at most MaxClaims
// claims, and no more removals than the repository holds automatic claims, which auto counts), then the shape of every pattern
// and scope, and that a list names a pattern once.
func parseClaimInput(cat *catalog.Registry, format string, in ClaimInput, auto int, v *validation) wantClaims {
	w := wantClaims{scope: map[string]string{}, reserve: map[string][]string{}, index: map[string]int{}}
	if len(in.Claims) > MaxClaims {
		v.put(errs.AtMost("/claims", MaxClaims, errs.UnitEntries))
	}
	if len(in.RemoveAuto) > auto {
		v.put(errs.AtMost("/removeAuto", int64(auto), errs.UnitEntries))
	}
	if len(v.fields) > 0 {
		return w
	}
	for i, e := range in.Claims {
		ptr := "/claims/" + strconv.Itoa(i)
		pat, err := parseFolded(cat, format, e.Pattern)
		if err != nil {
			v.add(ptr+"/pattern", errs.ReasonPattern, err.Error())
			continue
		}
		scope := e.Scope
		switch scope {
		case "":
			scope = ScopeMembers
		case ScopeMembers, ScopeGlobal:
		default:
			v.put(errs.NotOneOf(ptr+"/scope", ScopeMembers, ScopeGlobal))
			continue
		}
		p := pat.String()
		if _, dup := w.scope[p]; dup {
			v.put(errs.Duplicate(ptr+"/pattern", listedTwice))
			continue
		}
		w.scope[p] = scope
		w.order = append(w.order, p)
		w.index[p] = i
		if e.Reservation != nil {
			if len(e.Reservation.Owners) > MaxReservationOwners {
				v.put(errs.AtMost(ptr+"/reservation/owners", MaxReservationOwners, errs.UnitEntries))
				continue
			}
			w.reserve[p] = e.Reservation.Owners
		}
	}
	w.removeAuto = parseRemoveAuto(cat, format, in.RemoveAuto, v)
	return w
}

// listedTwice is the detail of a pattern a list of the write names twice.
const listedTwice = "the pattern is listed twice"

// parseRemoveAuto parses the automatic claims a write removes. A refused entry stays, empty, so that every other one keeps its place in
// the body for the pointers of validateClaimWrite.
func parseRemoveAuto(cat *catalog.Registry, format string, patterns []string, v *validation) []string {
	out, seen := make([]string, len(patterns)), make(map[string]bool, len(patterns))
	for i, raw := range patterns {
		ptr := "/removeAuto/" + strconv.Itoa(i)
		pat, err := parseFolded(cat, format, raw)
		if err != nil {
			v.add(ptr, errs.ReasonPattern, err.Error())
			continue
		}
		p := pat.String()
		if seen[p] {
			v.put(errs.Duplicate(ptr, listedTwice))
			continue
		}
		seen[p], out[i] = true, p
	}
	return out
}

// PutClaims implements PUT .../claims: it replaces the manual claims of the
// repository and removes the named automatic claims, under If-Match on
// claims_version (R-REPO-023). guard is called, in the transaction, when a global
// claim is added, kept, narrowed or removed. A write that changes nothing writes
// nothing and keeps the revision. A write that removes or narrows a claim runs the
// shadowing check of R-REPO-048 (Q-REPO-502): the names the claim kept to the
// repository answer 409 shadowing_unconfirmed unless c confirms them.
func (s *Service) PutClaims(ctx context.Context, c Caller, name qname.Repo, pre Precondition, in ClaimInput, guard GlobalGuard) (ClaimSet, error) {
	if !pre.Any && pre.Version < 1 {
		return ClaimSet{}, errors.New("repository: a claims write needs a precondition")
	}
	var out ClaimSet
	err := s.WithShadowing(ctx, c, func(c Caller) error {
		return s.run.InTx(ctx, func(tx meta.Tx) error {
			var err error
			out, err = s.putClaimsTx(ctx, tx, c, name, pre, in, guard)
			return err
		})
	})
	if err != nil {
		return ClaimSet{}, err
	}
	return out, nil
}

// readClaimsWrite checks, on plain reads, what of a write of claims needs no lock: that the repository is there and can hold claims, the
// precondition, the counts of the two lists and the shape of every entry. It returns the wanted claims and the row they were parsed for.
// The checks of the row are repeated under the locks and decided there; each removal is checked against the stored claims there.
func (s *Service) readClaimsWrite(ctx context.Context, qs *q.Queries, name qname.Repo, pre Precondition, in ClaimInput) (wantClaims, q.Repository, error) {
	rows, err := qs.GetRepositoryByName(ctx, q.GetRepositoryByNameParams{Project: name.Project, Key: name.Key})
	if err != nil {
		return wantClaims{}, q.Repository{}, err
	}
	row, err := claimsWritable(rows, name, pre)
	if err != nil {
		return wantClaims{}, row, err
	}
	v := &validation{}
	info, known := s.cat.Lookup(row.Format)
	if Class(row.Class) != Local || !known || !info.PinsAndClaims {
		v.add("/claims", errs.ReasonNotForKind,
			"claims belong to local repositories of a format with package names that supports them")
		return wantClaims{}, row, v.err()
	}
	auto := int64(0)
	if len(in.RemoveAuto) > 0 {
		if auto, err = qs.CountAutoClaims(ctx, row.ID); err != nil {
			return wantClaims{}, row, err
		}
	}
	want := parseClaimInput(s.cat, row.Format, in, int(auto), v)
	return want, row, v.err()
}

// claimsWritable is the repository of a write of claims as a read returned it, or why the write is refused: no repository of the name, one
// being deleted, or claims of another version than the precondition names.
func claimsWritable(rows []q.Repository, name qname.Repo, pre Precondition) (q.Repository, error) {
	if len(rows) == 0 {
		return q.Repository{}, notFound(name)
	}
	row := rows[0]
	if Lifecycle(row.Lifecycle) == Deleting {
		return row, errs.E(errs.Conflict, errs.CodeConflict, "the repository is being deleted")
	}
	if !pre.Any && pre.Version != row.ClaimsVersion {
		return row, errs.Stale("The claims", row.ClaimsVersion)
	}
	return row, nil
}

// putClaimsTx is one run of PutClaims in its transaction.
func (s *Service) putClaimsTx(ctx context.Context, tx meta.Tx, c Caller, name qname.Repo, pre Precondition, in ClaimInput, guard GlobalGuard) (ClaimSet, error) {
	qs, err := queries(tx)
	if err != nil {
		return ClaimSet{}, err
	}
	want, read, err := s.readClaimsWrite(ctx, qs, name, pre, in)
	if err != nil {
		return ClaimSet{}, err
	}
	if err := lockSerial(ctx, tx, c); err != nil {
		return ClaimSet{}, err
	}
	// The lock of the automatic claims then, exclusively, in the order the pre-commit step of a first publish takes it (shared,
	// or exclusively for an auto claim into a virtual member) before the repository row: a manual write and the step of a first
	// publish then decide one after the other, so neither decides on the other's uncommitted claim (F-108, Q-REPO-285,
	// Q-REPO-624). The row is taken FOR NO KEY UPDATE: a publish into the repository holds it FOR KEY SHARE until its commit and
	// wants the configuration lock in its pre-commit step.
	if err := cluster.LockConfigObject(ctx, tx, cluster.ConfigAutoClaims); err != nil {
		return ClaimSet{}, err
	}
	rows, err := postgres.TakeRows(ctx, changing(name), func() ([]q.Repository, error) {
		return qs.LockRepositoryForClaims(ctx, q.LockRepositoryForClaimsParams{Project: name.Project, Key: name.Key})
	})
	if err != nil {
		return ClaimSet{}, err
	}
	row, err := claimsWritable(rows, name, pre)
	if err != nil {
		return ClaimSet{}, err
	}
	if row.ID != read.ID { // another repository took the name: the runner runs the write again, which reads the claims for its format
		return ClaimSet{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "The repository changed while its claims were saved; try again.",
			errs.WithRetryAfter(time.Second), errs.WithCause(meta.ErrConcurrentChange))
	}
	return s.putClaims(ctx, tx, qs, c, row, name.Project, want, in.ResolveOwner, guard)
}

func (s *Service) putClaims(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, row q.Repository, project string,
	want wantClaims, resolve OwnerResolver, guard GlobalGuard,
) (ClaimSet, error) {
	v := &validation{}
	existing, err := qs.ListRepositoryClaims(ctx, row.ID)
	if err != nil {
		return ClaimSet{}, err
	}
	manual, auto := splitClaims(existing)
	validateClaimWrite(v, want, auto)
	stored, err := storedReservations(ctx, qs, row.ID, existing)
	if err != nil {
		return ClaimSet{}, err
	}
	r, _ := toRepository(row, project, s.cat)
	wanted, err := resolveReservations(ctx, tx, v, want, stored, ReservationTarget{ID: row.ID, Project: project, Format: row.Format},
		r.PackageOwnership() == "enforce", resolve)
	if err != nil {
		return ClaimSet{}, err
	}
	if err := v.err(); err != nil {
		return ClaimSet{}, err
	}

	added, journaled, removed, touchesGlobal := diffClaims(want, manual)
	if touchesGlobal && guard != nil {
		if err := guard(ctx); err != nil {
			return ClaimSet{}, err
		}
	}
	res := diffReservations(want, wanted, stored, removed)

	warnings, err := s.claimOverlaps(ctx, qs, row, want)
	if err != nil {
		return ClaimSet{}, err
	}
	owned, err := namesOwnedWarnings(ctx, qs, row, s.cat.FoldOf(row.Format), want, wanted, res)
	if err != nil {
		return ClaimSet{}, err
	}
	warnings = append(warnings, owned...)
	version := row.ClaimsVersion
	if len(added) > 0 || len(removed) > 0 || res.changes() {
		base, sc, err := s.claimsBaseline(ctx, tx, qs, row, existing, added, removed)
		if err != nil {
			return ClaimSet{}, err
		}
		change := claimChangeSet{added: added, journaled: journaled, removed: removed, global: touchesGlobal, reservations: res}
		if version, err = s.applyClaimChange(ctx, tx, qs, c, row, project, change); err != nil {
			return ClaimSet{}, err
		}
		if base != nil {
			if err := s.checkShadowing(ctx, tx, qs, c, base, sc); err != nil {
				return ClaimSet{}, err
			}
		}
	}
	out, err := claimSetOf(ctx, qs, row.ID, false)
	out.Version, out.Warnings = version, warnings
	return out, err
}

// claimsBaseline is the routing before a write of claims that removes a claim or narrows one from global to members: the names it
// kept to the repository can fall to another member of a virtual repository (R-REPO-048 "Configuration changes", Q-REPO-502). The
// scope is the virtual repositories that list the repository and, where a lost claim was global, every virtual repository of the
// format; of their names, those a lost pattern covers. Nil when nothing is lost or no virtual repository can move. It is read under the
// lock of virtual membership (heldSerial).
func (s *Service) claimsBaseline(ctx context.Context, tx meta.Tx, qs *q.Queries, row q.Repository, existing []q.ListRepositoryClaimsRow,
	added []claimChange, removed []string,
) (*shadowBase, shadowScope, error) {
	scopeOf := make(map[string]string, len(existing))
	for _, e := range existing {
		scopeOf[e.Pattern] = e.Scope
	}
	lost, global := slices.Clone(removed), false
	for _, p := range removed {
		global = global || scopeOf[p] == ScopeGlobal
	}
	for _, a := range added {
		if a.Scope == ScopeMembers && scopeOf[a.Pattern] == ScopeGlobal {
			lost, global = append(lost, a.Pattern), true
		}
	}
	if len(lost) == 0 {
		return nil, shadowScope{}, nil
	}
	if !global {
		member, err := qs.RepositoryIsMember(ctx, row.ID)
		if err != nil || !member {
			return nil, shadowScope{}, err
		}
	}
	if err := heldSerial(tx); err != nil {
		return nil, shadowScope{}, err
	}
	snap, err := s.shadowSnapshot(ctx, qs)
	if err != nil {
		return nil, shadowScope{}, err
	}
	rows, err := qs.ListNamespaceClaims(ctx)
	if err != nil {
		return nil, shadowScope{}, err
	}
	sc := shadowScope{changed: []int64{row.ID}, cause: causeClaims, names: s.coveredNames(snap, row.Format, lost)}
	if global {
		sc.format = row.Format
	}
	return &shadowBase{before: snap, claims: buildClaimIndex(rows, s.log).without(deletingIn(snap))}, sc, nil
}

// coveredNames reports of a name of the format whether one of the claim patterns covers it. A claim decides a name in both its spellings
// for a remote that has two (ruleFor), so with such a remote in the snapshot a pattern covers the name also through the other one.
func (s *Service) coveredNames(snap *snapshot, format string, patterns []string) func(string) bool {
	var pats patSet[struct{}]
	for _, p := range patterns {
		if cp, err := ParseClaimPattern(p); err == nil {
			pats.add(cp, struct{}{})
		}
	}
	var spelling []Repository
	for _, r := range snap.list {
		if r.Format == format && r.spell != nil {
			spelling = append(spelling, r)
		}
	}
	return func(n string) bool {
		if folded, ok := s.cat.NormalizeName(format, n); ok {
			n = folded
		}
		return len(pats.matches(n)) > 0 || slices.ContainsFunc(spelling, func(r Repository) bool {
			second, ok := r.spelled(n)
			return ok && len(pats.matches(second.second)) > 0
		})
	}
}

// splitClaims separates the claims of a repository into the manual ones
// (pattern to scope) and the set of patterns of the automatic ones.
func splitClaims(existing []q.ListRepositoryClaimsRow) (manual map[string]string, auto map[string]bool) {
	manual, auto = map[string]string{}, map[string]bool{}
	for _, e := range existing {
		if e.Source == SourceManual {
			manual[e.Pattern] = e.Scope
		} else {
			auto[e.Pattern] = true
		}
	}
	return manual, auto
}

// validateClaimWrite adds the violations of the removal of automatic claims to v:
// each entry names an automatic claim that the write does not also list as a manual one.
func validateClaimWrite(v *validation, want wantClaims, auto map[string]bool) {
	for i, p := range want.removeAuto {
		switch {
		case p == "": // refused by parseRemoveAuto
		case !auto[p]:
			v.put(errs.InvalidValue("/removeAuto/"+strconv.Itoa(i), errs.ReasonUnknown, "the repository has no automatic claim with this pattern"))
		case want.scope[p] != "":
			v.put(errs.Duplicate("/removeAuto/"+strconv.Itoa(i), "the pattern is also listed under claims"))
		}
	}
}

// diffClaims computes what a replace changes. A global claim that is added, kept,
// narrowed or removed needs repositories:write-config: the claim set is one
// resource, and whoever may drop a global claim by omitting it from a replace
// could reopen a dependency-confusion path (Q-REPO-105). added lists every claim
// that is new or has another scope; journaled the ones of them a restore must
// bring back, those created and those widened from members to global: a narrowing
// to members and a removal widen, and a replay never undoes them (R-REPO-061).
func diffClaims(want wantClaims, manual map[string]string) (added, journaled []claimChange, removed []string, touchesGlobal bool) {
	for _, p := range want.order {
		sc := want.scope[p]
		touchesGlobal = touchesGlobal || sc == ScopeGlobal
		if old, had := manual[p]; !had || old != sc {
			added = append(added, claimChange{Pattern: p, Scope: sc})
			if !had || (old == ScopeMembers && sc == ScopeGlobal) {
				journaled = append(journaled, claimChange{Pattern: p, Scope: sc})
			}
		}
	}
	for p, sc := range manual {
		if _, kept := want.scope[p]; !kept {
			removed = append(removed, p)
			touchesGlobal = touchesGlobal || sc == ScopeGlobal
		} else if sc == ScopeGlobal {
			touchesGlobal = true
		}
	}
	removed = append(removed, want.removeAuto...)
	sort.Strings(removed)
	return added, journaled, removed, touchesGlobal
}

// claimChangeSet is what a write of the manual claims changes: the claims added (new or of another scope), those of them a
// restore brings back, the patterns removed, whether a global claim is involved, and the reservations.
type claimChangeSet struct {
	added, journaled []claimChange
	removed          []string
	global           bool
	reservations     reservationDiff
}

// applyClaimChange writes a change of the manual claims, bumps claims_version and
// records the audit event and the change notification, in the transaction. It
// returns the new version.
func (s *Service) applyClaimChange(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, row q.Repository, project string,
	ch claimChangeSet,
) (int64, error) {
	actor := c.principalID()
	if len(ch.removed) > 0 {
		if err := qs.DeleteClaims(ctx, q.DeleteClaimsParams{RepoID: row.ID, Patterns: ch.removed}); err != nil {
			return 0, err
		}
	}
	if len(ch.added) > 0 {
		up := q.UpsertManualClaimsParams{RepoID: row.ID, Actor: actor}
		for _, a := range ch.added {
			up.Patterns, up.Scopes = append(up.Patterns, a.Pattern), append(up.Scopes, a.Scope)
		}
		if err := qs.UpsertManualClaims(ctx, up); err != nil {
			return 0, err
		}
	}
	if err := applyReservations(ctx, qs, row.ID, actor, ch.reservations); err != nil {
		return 0, err
	}
	bumped, err := qs.BumpClaimsVersion(ctx, row.ID)
	if err != nil {
		return 0, err
	}
	version := bumped.ClaimsVersion
	r, _ := toRepository(row, project, s.cat)
	if err := recordClaims(ctx, tx, s.rec, s.notif, c, r, claimsRecord{
		source: SourceManual, added: ch.added, journaled: ch.journaled, removed: ch.removed, version: version, reservations: ch.reservations,
	}); err != nil {
		return 0, err
	}
	if len(ch.added)+len(ch.removed) == 0 {
		return version, nil // a change of reservations alone changes no name's resolution
	}
	if err := s.reevaluateClaimed(ctx, tx, qs, row.Format, ch.added, ch.removed); err != nil {
		return 0, err
	}
	// The format's data port follows the change in the same transaction (the build of Debian's virtual repositories, R-DEB-025).
	if err := runClaimsChangedHooks(ctx, tx, CreatedRepo{ID: row.ID, Name: r.Name, Format: row.Format}, ch.global); err != nil {
		return 0, err
	}
	return version, nil
}

// claimOverlaps returns the warning claim_overlaps for the manual claims that
// overlap a claim of another repository of the format which is in effect
// together with it (R-REPO-023): either of the two is global, or the two
// repositories are members of one virtual repository. The detail does not name
// the other repository, because a holder of manage on this one need not be able
// to read it.
func (s *Service) claimOverlaps(ctx context.Context, qs *q.Queries, row q.Repository, want wantClaims) ([]Warning, error) {
	if len(want.order) == 0 {
		return nil, nil
	}
	others, err := qs.ListOtherClaims(ctx, q.ListOtherClaimsParams{RepoID: row.ID, Format: row.Format})
	if err != nil {
		return nil, err
	}
	var out []Warning
	for i, over := range overlapping(want, others) {
		if over {
			out = append(out, Warning{
				Code: codeClaimOverlaps, Pointer: "/claims/" + strconv.Itoa(i),
				Detail: "the pattern overlaps a claim of another repository; the more specific claim decides where a name resolves from",
			})
		}
	}
	return out, nil
}

// warnClaimsOverlap adds the warning claim_overlaps to an update that switches a local repository on again whose manual claims overlap
// a claim of another repository in effect together with them (R-REPO-023): the condition of claimOverlaps, on the stored claims, whose
// number the detail names, and once, because the update's body holds no claim a pointer could name.
func warnClaimsOverlap(ctx context.Context, qs *q.Queries, v *validation, id int64, cur, nd *Document) error {
	if nd.Class != Local || !cur.Disabled || nd.Disabled {
		return nil
	}
	stored, err := qs.ListManualClaims(ctx, id)
	if err != nil || len(stored) == 0 {
		return err
	}
	have := wantClaims{scope: make(map[string]string, len(stored))}
	for _, c := range stored {
		have.order, have.scope[c.Pattern] = append(have.order, c.Pattern), c.Scope
	}
	others, err := qs.ListOtherClaims(ctx, q.ListOtherClaimsParams{RepoID: id, Format: nd.Format})
	if err != nil {
		return err
	}
	n := 0
	for _, over := range overlapping(have, others) {
		if over {
			n++
		}
	}
	if n > 0 {
		v.warnings = append(v.warnings, Warning{
			Code: codeClaimOverlaps, Pointer: "/disabled",
			Detail: strconv.Itoa(n) + " of the manual claims of the repository overlap a claim of another repository; the more specific claim decides where a name resolves from",
		})
	}
	return nil
}

// overlapping reports, for each wanted claim in their order, whether a claim of another repository in effect together with it covers
// a name it covers. An exact claim, as every automatic one is, is looked up among the wanted ones: the write holds the configuration
// lock of the claims, and each sibling may hold MaxAutoClaims of them.
func overlapping(want wantClaims, others []q.ListOtherClaimsRow) []bool {
	mine := make([]ClaimPattern, len(want.order))
	var set patSet[int]
	for i, p := range want.order {
		pat, err := ParseClaimPattern(p) // folded and parsed by parseClaimInput
		if err != nil {
			continue
		}
		mine[i] = pat
		set.add(pat, i)
	}
	over := make([]bool, len(mine))
	for _, o := range others {
		theirs, err := ParseClaimPattern(o.Pattern)
		if err != nil {
			continue
		}
		together := o.Scope == ScopeGlobal || o.SharesVirtual
		if theirs.kind == claimExact {
			for _, e := range set.matches(theirs.literal) {
				over[e.val] = over[e.val] || together || want.scope[want.order[e.val]] == ScopeGlobal
			}
			continue
		}
		for i, pat := range mine {
			if !over[i] && (together || want.scope[want.order[i]] == ScopeGlobal) && pat.Overlaps(theirs) {
				over[i] = true
			}
		}
	}
	return over
}
