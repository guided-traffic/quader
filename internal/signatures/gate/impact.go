package gate

import (
	"cmp"
	"context"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/signatures"
)

// The impact of a change of anchors, blocks or the switch before it is saved (signatures.md R-SIG-071, Q-SIG-90): how many artifacts of
// repositories whose gate is on stop passing. It is the gate's own decision twice, under the snapshot of now and under the snapshot the
// change would make, over the artifacts whose counting signatures the change can touch: whatever the gate subtracts at once (R-SIG-066),
// the count subtracts the same way, and another counting signature that still passes an artifact keeps it out of the count. A release
// passes its artifact whatever the change does (R-SIG-070): such an artifact is not counted as refused, and is listed apart instead, so
// that whoever blocks a stolen key sees what releases keep serving of it (Q-SIG-424).

// The changes of an anchor (R-SIG-071).
const (
	AnchorRemove  = "remove"
	AnchorDisable = "disable"
	AnchorNarrow  = "narrow"
)

// Change is one change before it is saved: an anchor removed, switched off or narrowed (its material changed); a block added; or project
// anchors switched off. Exactly one is set.
type Change struct {
	Anchor       int64
	AnchorChange string
	Block        *Block
	// ProjectAnchorsOff is the switch for project Owners turned off (R-SIG-019).
	ProjectAnchorsOff bool
}

// ImpactQuery is what the store reads candidates by: the trust rows naming one of AnchorIDs, as one that knows the signer or as an authority
// of the time, the signatures carrying one of KeyIDs, or with Identity the signatures that carry a Sigstore identity.
type ImpactQuery struct {
	AnchorIDs []int64
	KeyIDs    []string
	Identity  bool
}

// Candidate is an artifact attached in a repository whose counting signatures a change can touch; Identity and OIDCIssuer are read for a
// block of an identity, which the gate matches itself.
type Candidate struct {
	RepoID     int64
	Subject    [32]byte
	Identity   string
	OIDCIssuer string
}

// Gated is a repository whose gate is on, with the repositories whose attachments its gate reads: itself, or a virtual repository's
// members.
type Gated struct {
	Repo    Repo
	Members []Repo
}

// RepositoryImpact is the count of one repository.
type RepositoryImpact struct {
	Name      qname.Repo
	Artifacts int
}

// Released is an artifact of the change's candidates that the change would refuse in a gated repository were it not for the repository's
// release (R-SIG-070, Q-SIG-424).
type Released struct {
	RepoID  int64
	Name    qname.Repo
	Subject [32]byte
}

// Impact is the answer: the artifacts that stop passing and in how many repositories, at most MaxImpactRepositories of them the most
// first; Released the artifacts a release keeps passing, at most MaxImpactReleases of them, the repository's name and the digest in
// order, and ReleasedCount all of them; Complete false when the candidates were cut at the limit (the counts are lower bounds); Upper when
// the count is an upper bound: the change was counted as a removal (a narrowed material), or an artifact it counts waits for a judgement
// that may pass it again (the end of a timestamping authority, Q-SIG-139350).
type Impact struct {
	Artifacts     int
	Repositories  int
	ByRepository  []RepositoryImpact
	Released      []Released
	ReleasedCount int
	Complete      bool
	Upper         bool
}

// MaxImpactRepositories is the most repositories an impact names; MaxImpactReleases the most releases it names, as many as a repository's
// list of releases answers.
const (
	MaxImpactRepositories = 20
	MaxImpactReleases     = 1000
)

// Impact counts what the change makes the gates of the repositories refuse (R-SIG-071). An anchor or a block the snapshot does not know
// is no error here: the count is 0.
func (g *Gate) Impact(ctx context.Context, ch Change, gated []Gated, limit int) (Impact, error) {
	out := Impact{Complete: true, ByRepository: []RepositoryImpact{}, Released: []Released{}}
	if !g.Enabled() || len(gated) == 0 {
		return out, nil
	}
	before, err := g.o.Store.GateSnapshot(ctx)
	if err != nil {
		return out, err
	}
	after, q, upper := before.with(ch)
	out.Upper = upper
	if len(q.AnchorIDs) == 0 && len(q.KeyIDs) == 0 && !q.Identity {
		return out, nil
	}
	views := make([]view, len(gated))
	var all []int64
	for i, gr := range gated {
		views[i] = viewOf(gr.Repo, gr.Members)
		all = append(all, views[i].repoIDs...)
	}
	slices.Sort(all)
	all = slices.Compact(all)
	cands, err := g.o.Store.GateImpact(ctx, q, all, limit+1)
	if err != nil {
		return out, err
	}
	if len(cands) > limit {
		cands, out.Complete = cands[:limit], false
	}
	if ch.Block != nil && ch.Block.Kind == signatures.BlockIdentity {
		cands = slices.DeleteFunc(cands, func(c Candidate) bool {
			return !signatures.BlockMatches(ch.Block.Kind, ch.Block.Value, ch.Block.Issuer, nil, c.OIDCIssuer, c.Identity)
		})
	}
	for _, vw := range views {
		n, waits, released, err := g.lost(ctx, vw, before, after, cands)
		if err != nil {
			return out, err
		}
		out.Upper = out.Upper || waits
		if n > 0 {
			out.Artifacts += n
			out.ByRepository = append(out.ByRepository, RepositoryImpact{Name: vw.repo.Name, Artifacts: n})
		}
		for _, s := range released {
			out.Released = append(out.Released, Released{RepoID: vw.repo.ID, Name: vw.repo.Name, Subject: s})
		}
	}
	out.Repositories = len(out.ByRepository)
	slices.SortStableFunc(out.ByRepository, func(a, b RepositoryImpact) int {
		return cmp.Or(cmp.Compare(b.Artifacts, a.Artifacts), cmp.Compare(a.Name.String(), b.Name.String()))
	})
	if len(out.ByRepository) > MaxImpactRepositories {
		out.ByRepository = out.ByRepository[:MaxImpactRepositories]
	}
	slices.SortFunc(out.Released, func(a, b Released) int {
		return cmp.Or(cmp.Compare(a.Name.String(), b.Name.String()), slices.Compare(a.Subject[:], b.Subject[:]))
	})
	out.ReleasedCount = len(out.Released)
	if len(out.Released) > MaxImpactReleases {
		out.Released = out.Released[:MaxImpactReleases]
	}
	return out, nil
}

// lost judges the candidates of one gate's view: it counts those that pass under before and not under after and that no release of the
// repository passes, says whether one of these waits under after instead of being refused, and answers apart those that do not pass under
// after and that a release passes, whether or not they passed before: an artifact released while its signer was unknown is the case a block
// of a stolen key must show (H-1223).
func (g *Gate) lost(ctx context.Context, vw view, before, after *Snapshot, cands []Candidate) (n int, waits bool, kept [][32]byte, err error) {
	var subjects [][32]byte
	for _, c := range cands {
		if slices.Contains(vw.repoIDs, c.RepoID) {
			subjects = append(subjects, c.Subject)
		}
	}
	subjects = unique(subjects)
	if len(subjects) == 0 {
		return 0, false, nil, nil
	}
	rows, _, err := g.read(ctx, view{repo: vw.repo, repoIDs: vw.repoIDs}, subjects)
	if err != nil {
		return 0, false, nil, err
	}
	bySubject := map[[32]byte][]Row{}
	for _, r := range rows {
		bySubject[r.Subject] = append(bySubject[r.Subject], r)
	}
	var chosenBefore, chosenAfter map[int64]bool
	if !vw.any {
		chosenBefore, chosenAfter = before.Chosen(vw.chosen, vw.repo.ProjectID), after.Chosen(vw.chosen, vw.repo.ProjectID)
	}
	var refused [][32]byte
	gone := map[[32]byte]Outcome{}
	for _, s := range subjects {
		ds := [][32]byte{s}
		now := Judge(after, chosenAfter, ds, bySubject[s], nil, false).Outcome
		if now == Pass {
			continue
		}
		refused = append(refused, s)
		if Judge(before, chosenBefore, ds, bySubject[s], nil, false).Outcome == Pass {
			gone[s] = now
		}
	}
	if len(refused) == 0 {
		return 0, false, nil, nil
	}
	released, err := g.o.Store.GateReleased(ctx, vw.repo.ID, refused)
	if err != nil {
		return 0, false, nil, err
	}
	for _, s := range refused {
		now, lost := gone[s]
		switch {
		case released[s]:
			kept = append(kept, s)
		case lost:
			n++
			waits = waits || now == Pending
		}
	}
	return n, waits, kept, nil
}

// SignedBy answers, per repository of the views, the artifacts its gate reads a counting signature of for the change's signer: a block's
// key, fingerprint, serial or identity, or an anchor's trust (the candidates of an impact, without the judgement); complete is false when
// the candidates were cut at the limit. The installation's list of releases filters by it (Q-SIG-424).
func (g *Gate) SignedBy(ctx context.Context, ch Change, views []Gated, limit int) (map[int64]map[[32]byte]bool, bool, error) {
	out := map[int64]map[[32]byte]bool{}
	var q ImpactQuery
	switch {
	case ch.Block != nil && ch.Block.Kind == signatures.BlockIdentity:
		q.Identity = true
	case ch.Block != nil:
		q.KeyIDs = keyForms(ch.Block.Value)
	case ch.Anchor != 0:
		q.AnchorIDs = []int64{ch.Anchor}
	default:
		return out, true, nil
	}
	vws := make([]view, len(views))
	var all []int64
	for i, gr := range views {
		vws[i] = viewOf(gr.Repo, gr.Members)
		all = append(all, vws[i].repoIDs...)
	}
	slices.Sort(all)
	all = slices.Compact(all)
	if len(all) == 0 {
		return out, true, nil
	}
	cands, err := g.o.Store.GateImpact(ctx, q, all, limit+1)
	if err != nil {
		return out, false, err
	}
	complete := len(cands) <= limit
	if !complete {
		cands = cands[:limit]
	}
	for _, c := range cands {
		if q.Identity && !signatures.BlockMatches(ch.Block.Kind, ch.Block.Value, ch.Block.Issuer, nil, c.OIDCIssuer, c.Identity) {
			continue
		}
		for _, vw := range vws {
			if !slices.Contains(vw.repoIDs, c.RepoID) {
				continue
			}
			if out[vw.repo.ID] == nil {
				out[vw.repo.ID] = map[[32]byte]bool{}
			}
			out[vw.repo.ID][c.Subject] = true
		}
	}
	return out, complete, nil
}

// with answers the snapshot the change makes, the query of its candidates, and whether the count is an upper bound. The block's epoch is
// above every row's, as a block created now is (R-SIG-066); a narrowed material counts as a removal.
func (s *Snapshot) with(ch Change) (*Snapshot, ImpactQuery, bool) {
	next := &Snapshot{Anchors: maps.Clone(s.Anchors), Blocks: slices.Clone(s.Blocks), ProjectAnchors: s.ProjectAnchors, Epoch: s.Epoch}
	var q ImpactQuery
	upper := false
	switch {
	case ch.Anchor != 0:
		a, ok := next.Anchors[ch.Anchor]
		if !ok {
			return next, q, false
		}
		q.AnchorIDs = []int64{ch.Anchor}
		switch ch.AnchorChange {
		case AnchorDisable:
			a.Enabled = false
			next.Anchors[ch.Anchor] = a
		case AnchorNarrow:
			upper = true
			delete(next.Anchors, ch.Anchor)
		default:
			delete(next.Anchors, ch.Anchor)
		}
	case ch.Block != nil:
		b := *ch.Block
		b.Epoch = math.MaxInt64
		next.Blocks = append(next.Blocks, b)
		if b.Kind == signatures.BlockIdentity {
			q.Identity = true
		} else {
			q.KeyIDs = keyForms(b.Value)
		}
	case ch.ProjectAnchorsOff:
		next.ProjectAnchors = false
		for id, a := range s.Anchors {
			if a.Scope == ScopeProject && s.inForce(a) {
				q.AnchorIDs = append(q.AnchorIDs, id)
			}
		}
		slices.Sort(q.AnchorIDs)
	}
	return next, q, upper
}

// keyForms are the spellings a stored key ID of the block's value may have: a hex fingerprint or key ID matches regardless of case
// (signatures.BlockMatches), and the gate's subtraction decides the match.
func keyForms(v string) []string {
	out := []string{v}
	for _, f := range []string{strings.ToLower(v), strings.ToUpper(v)} {
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}
