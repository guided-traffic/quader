package conda

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The virtual class (formats/conda.md R-CONDA-017, R-CONDA-019). A virtual repository takes each package name of a subdir whole from one
// member (Q-CONDA-14): after the claims, pin rules and patterns (searchguard.KeepsPackage, R-REPO-023), the first member in the resolution order
// whose index of the subdir or of noarch lists the name. The core resolves no path of it: the handlers (handlers_virtual.go) plan the
// members, read what each holds of the subdir and noarch, and keep the choice per replica, keyed by the members' states:
//
//	per member  ─▶ local: its revision; remote: the shard index it serves of the subdir and of noarch (else its classic index)
//	key         ─▶ the members, their states, settings and delivery rules ─▶ a kept choice whose claim decisions still hold, or:
//	choose      ─▶ per name the first member that holds it in the subdir or noarch and is not kept away from it
//	shard index ─▶ each name its chosen member lists in the subdir, with that member's shard's hash; 404 unless every member has shards
//	shard <hex> ─▶ from the member whose shard of a chosen name has the hash          file ─▶ from the member the name is chosen from
//	classic     ─▶ the build of the members' classic indexes, each record kept from the name's member (build.go, handlers_built.go)
//
// An upload goes to the deploy target, which the dispatcher redirects it to (R-CONDA-019, R-REPO-021).

// virtualFacts are the descriptor's rows of the class virtual (R-CONDA-001, R-CONDA-017): the class; priority members are the format's.
func virtualFacts(d *formats.Descriptor) { d.Classes = append(d.Classes, formats.Virtual) }

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter is what the format contributes to the core's virtual resolution: nothing is resolved by the core, so no path is merged
// (Strategy) and Merge and LocalDocument are never asked.
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// Strategy: no path is merged by the core; the handlers choose each name's member and serve its shards and files from it.
func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// Merge is never asked: no path is merged by the core.
func (virtualAdapter) Merge(context.Context, *formats.Request, formats.Path, []formats.MemberDocument) (formats.MergeResult, error) {
	return formats.MergeResult{}, errNoCoreMerge()
}

// LocalDocument is never asked: the merged-metadata cache keeps no conda document.
func (virtualAdapter) LocalDocument(context.Context, *formats.Request, formats.RepoRef, formats.Path, string) ([]byte, formats.RevSeq, bool, error) {
	return nil, 0, false, errNoCoreMerge()
}

// ArtifactPrefix: a name's files are not below one prefix per package.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

func errNoCoreMerge() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The conda format chooses a virtual repository's members in its own handlers, not in the core.")
}

// virtualRenderVersion is part of a kept choice's key: a change of what the choice holds or the index writes raises it.
const virtualRenderVersion = 1

// How a member holds a subdir.
const (
	// heldShards: the member's index of the subdir is a shard index, a local's or a remote's.
	heldShards uint8 = iota + 1
	// heldClassic: a remote whose upstream has the subdir's classic index and no shard index.
	heldClassic
	// heldNone: a remote whose upstream has neither, an empty subdir; or a remote member that was left out.
	heldNone
)

// vheld is what a remote member holds of one subdir.
type vheld struct {
	how uint8
	// index is the shard index it serves (heldShards); classic the stored classic index and zst whether it is the .zst (heldClassic).
	index   served
	classic *formats.RemoteDocument
	zst     bool
}

// vmember is one member of a virtual repository's choice for a subdir.
type vmember struct {
	pm  formats.PlannedMember
	mrq *formats.Request
	// set is a remote member's delivery rules, nil for none (R-CUR-003).
	set *rules.Set
	// rev is a local member's revision; sub and arch are a remote member's subdir and noarch (arch the zero value for noarch itself).
	rev       rows.Revision
	sub, arch vheld
	// failure is what left a remote member out (R-REPO-020): it holds nothing in the choice, which is then partial and kept for no one.
	failure error
	// classic is a remote member's stored classic index of the subdir as the build reads it (build.go), classicZst whether it is the
	// .zst; nil for a request, which reads it through the member's engine.
	classic    *formats.RemoteDocument
	classicZst bool
}

// local reports whether the member is a local repository.
func (m *vmember) local() bool { return m.pm.Tier == formats.TierLocal }

// vview is a request's view of a virtual repository's subdir: its plan, its members in the resolution order and the choice.
type vview struct {
	subdir string
	plan   *formats.VirtualPlan
	ms     []*vmember
	c      *vchoice
	// partial says that a member was left out: the choice is kept for no one and the answers carry the partial Cache-Status.
	partial bool
}

// vchoice is the choice of a subdir's names, as it is kept.
type vchoice struct {
	key string
	// picks are every name the members hold in the subdir or in noarch, each with its member.
	picks map[string]vpick
	// byHash finds a listed name by its shard's hash.
	byHash map[[32]byte]string
	// shards says that every member's index of the subdir and of noarch is a shard index, so that the virtual repository serves one.
	shards bool
	// body is the shard index of a caller who reads every member whole, and sum its SHA-256; nil without shards.
	body []byte
	sum  [32]byte
	// changed is the newest time of the members' states: their revisions and their upstream indexes' created_at.
	changed time.Time
	// decisions are the answers of the claims, pin rules and patterns the choice was made under (searchguard.KeepsPackage).
	decisions []decision
}

// vpick is the member a name is chosen from: its place in the view's members, and whether its index of the subdir lists the name, with
// its shard's hash where that index is a shard index. A name the member holds in noarch alone is listed by no member in the subdir.
type vpick struct {
	member int
	inSub  bool
	hash   [32]byte
}

// decision is one answer of searchguard.KeepsPackage about a name in a member: a kept choice is used only while every answer it was made
// under is the same, since a claim set by hand changes no member's state.
type decision struct {
	member int
	name   string
	away   bool
}

// virtualView reads the members of a virtual repository for the subdir, and the choice of its names: the kept one when the members'
// states and the claim decisions are those it was made under, else a new one, kept unless a member was left out. The plan decides the
// members' read and fill anywhere in each (the index's PathInfo.NameFiltered, Q-CONDA-74), and the members' requests fetch so
// (formats.Request.WithRepositoryFill, Q-CONDA-68): a caller whose grants name packages uses a member as it would directly, and is shown
// that member's names as its own indexes show them (vview.show).
func (f *Format) virtualView(ctx context.Context, rq *formats.Request, subdir string) (*vview, error) {
	rq = rq.WithRepositoryFill()
	p := formats.Path{Path: subdir + "/" + FileShardIndex}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
	if err != nil {
		return nil, err
	}
	v := &vview{subdir: subdir, plan: plan}
	if !plan.Admitted {
		return v, nil
	}
	if v.ms, err = f.virtualMembers(ctx, rq, plan, subdir); err != nil {
		return nil, err
	}
	v.partial = slices.ContainsFunc(v.ms, func(m *vmember) bool { return m.failure != nil })
	key := v.key(rq)
	if !v.partial {
		if c := f.choices.get(key); c != nil {
			ok, err := v.valid(ctx, rq, c)
			if err != nil {
				return nil, err
			}
			if ok {
				v.c = c
				return v, nil
			}
		}
	}
	if v.c, err = f.choose(ctx, rq, v, key); err != nil {
		return nil, err
	}
	if !v.partial {
		f.choices.put(v.c)
	}
	return v, nil
}

// virtualMembers are the members of the plan in the resolution order, local before remote and each in its position, with their states of
// the subdir and of noarch.
func (f *Format) virtualMembers(ctx context.Context, rq *formats.Request, plan *formats.VirtualPlan, subdir string) ([]*vmember, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	pms := slices.Clone(plan.Members)
	slices.SortStableFunc(pms, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	ms := make([]*vmember, 0, len(pms))
	for _, pm := range pms {
		mrq, ok, err := memberRequest(rq, pm.Member.Name)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		m := &vmember{pm: pm, mrq: mrq}
		if m.local() {
			if m.rev, err = st.Revision(ctx, pm.Member.ID); err != nil {
				return nil, err
			}
		} else {
			m.set = formats.Delivery(mrq)
			if err := f.readHeld(ctx, m, subdir); err != nil {
				return nil, err
			}
		}
		ms = append(ms, m)
	}
	return ms, nil
}

// readHeld reads what a remote member holds of the subdir and of noarch through its engine (fresh, revalidated or fetched for a caller who
// may fill it, what it stored for another). A member whose upstream fails with nothing stored is left out; a caller who may not fill it
// sees what it stored, and nothing where it stored nothing.
func (f *Format) readHeld(ctx context.Context, m *vmember, subdir string) error {
	subs := []string{subdir}
	if subdir != noarch {
		subs = append(subs, noarch)
	}
	for i, s := range subs {
		h, err := f.held(ctx, m.mrq, s)
		switch {
		case err != nil && ctx.Err() == nil && errs.IsMemberFailure(err):
			m.failure, m.sub, m.arch = err, vheld{how: heldNone}, vheld{}
			return nil
		case err != nil:
			return err
		case i == 0:
			m.sub = h
		default:
			m.arch = h
		}
	}
	return nil
}

// held is what a remote holds of one subdir: its shard index, else its classic index, else nothing.
func (f *Format) held(ctx context.Context, mrq *formats.Request, subdir string) (vheld, error) {
	s, err := f.servedIndex(ctx, mrq, subdir, "")
	if err := noFill(err); err != nil {
		return vheld{}, err
	}
	if s.doc != nil && !s.doc.Status.Negative && s.body != nil {
		return vheld{how: heldShards, index: s}, nil
	}
	doc, zst, err := classicDoc(ctx, mrq, subdir, false)
	if err := noFill(err); err != nil {
		return vheld{}, err
	}
	if doc != nil && !doc.Status.Negative && doc.Open != nil {
		return vheld{how: heldClassic, classic: doc, zst: zst}, nil
	}
	return vheld{how: heldNone}, nil
}

// noFill is err, except the refusal of a fill to a caller who may read a remote and not fill it: what it stored is all it holds.
func noFill(err error) error {
	if e, ok := errs.As(err); ok && e.Code == errs.CodePopulateNotPermitted {
		return nil
	}
	return err
}

// memberRequest is the request made for the member of the virtual repository that key names; ok is false for a key that names none of
// its active members.
func memberRequest(rq *formats.Request, key qname.Repo) (*formats.Request, bool, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name == key {
			if m.Disabled || string(m.Lifecycle) != "active" || (m.Class != formats.Local && m.Class != formats.Remote) {
				return nil, false, nil
			}
			mrq, err := rq.Member(&m)
			return mrq, err == nil, err
		}
	}
	return nil, false, nil
}

// key is the key of the view's choice: the virtual repository, its settings, the endpoint, the subdir, and of each member in the
// resolution order its id, tier, fill right, settings, delivery rules and state (a local's revision, a remote's documents).
func (v *vview) key(rq *formats.Request) string {
	h := sha256.New()
	put := func(ss ...string) {
		for _, s := range ss {
			_, _ = io.WriteString(h, s)
			_, _ = h.Write([]byte{0})
		}
	}
	put(strconv.FormatInt(rq.RepoRef().ID, 10), strconv.FormatInt(rq.Repo.Version, 10), rq.Endpoint.Name, rq.Endpoint.ExposureFingerprint,
		v.subdir, strconv.Itoa(virtualRenderVersion))
	for _, m := range v.ms {
		put(strconv.FormatInt(m.pm.Member.ID, 10), strconv.Itoa(int(m.pm.Tier)), strconv.FormatBool(m.pm.MayFill),
			strconv.FormatInt(m.mrq.Repo.Version, 10), m.set.Fingerprint(), strconv.FormatInt(m.rev.Revision, 10))
		for _, x := range []vheld{m.sub, m.arch} {
			put(strconv.Itoa(int(x.how)), x.index.key.Variant)
			if x.classic != nil {
				put(hex.EncodeToString(x.classic.Digest[:]), strconv.FormatBool(x.zst))
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// valid reports whether a kept choice's claim decisions are still the answers of the claims, pin rules and patterns.
func (v *vview) valid(ctx context.Context, rq *formats.Request, c *vchoice) (bool, error) {
	for _, d := range c.decisions {
		if d.member >= len(v.ms) {
			return false, nil
		}
		away, err := searchguard.KeepsPackage(ctx, rq, v.ms[d.member].pm.Member, d.name)
		if err != nil {
			return false, err
		}
		if away != d.away {
			return false, nil
		}
	}
	return true, nil
}

// vpart is what one member holds of a subdir: the names of its index of the subdir, each with its shard's hash where that index is a shard
// index, and for a platform subdir the names of its noarch.
type vpart struct {
	sub  map[string][32]byte
	arch map[string]bool
}

// holds reports whether the part holds the name in the subdir or in noarch.
func (p vpart) holds(name string) bool {
	if _, ok := p.sub[name]; ok {
		return true
	}
	return p.arch[name]
}

// choose makes the choice of the view's subdir: each member's part read, each name chosen (pick), the shard index of a caller who reads
// every member written when every member has shards.
func (f *Format) choose(ctx context.Context, rq *formats.Request, v *vview, key string) (*vchoice, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	return choice(ctx, st, v, key, func(ctx context.Context, m *vmember, name string) (bool, error) {
		return searchguard.KeepsPackage(ctx, rq, m.pm.Member, name)
	})
}

// choice is the choice of the view's subdir with keeps as the claims, pin rules and patterns in effect (searchguard.KeepsPackage): the
// request's, and the build's (build.go) with the repository model's.
func choice(ctx context.Context, st Store, v *vview, key string, keeps func(ctx context.Context, m *vmember, name string) (bool, error)) (*vchoice, error) {
	c := &vchoice{key: key, shards: true}
	parts := make([]vpart, len(v.ms))
	for i, m := range v.ms {
		p, changed, shards, err := v.part(ctx, st, m)
		if err != nil {
			return nil, err
		}
		parts[i], c.shards = p, c.shards && shards
		if changed.After(c.changed) {
			c.changed = changed
		}
	}
	asked := map[decisionKey]bool{}
	away := func(i int, name string) (bool, error) {
		k := decisionKey{member: i, name: name}
		if a, ok := asked[k]; ok {
			return a, nil
		}
		a, err := keeps(ctx, v.ms[i], name)
		if err != nil {
			return false, err
		}
		asked[k] = a
		c.decisions = append(c.decisions, decision{member: i, name: name, away: a})
		return a, nil
	}
	var err error
	if c.picks, err = pick(parts, away); err != nil {
		return nil, err
	}
	c.byHash = map[[32]byte]string{}
	for name, p := range c.picks {
		if p.inSub && p.hash != ([32]byte{}) {
			c.byHash[p.hash] = name
		}
	}
	if c.shards {
		if c.body, err = c.index(v.subdir, nil); err != nil {
			return nil, err
		}
		c.sum = sha256.Sum256(c.body)
	}
	return c, nil
}

type decisionKey struct {
	member int
	name   string
}

// pick is the per-name source rule of a virtual repository (Q-CONDA-14): every name of the parts, each from the first part in the
// resolution order that holds it in the subdir or in noarch and that the claims, pin rules and patterns do not keep it away from (away).
// A name no part may serve is chosen from none. away is asked only of a part that holds the name, and at most once per part.
func pick(parts []vpart, away func(member int, name string) (bool, error)) (map[string]vpick, error) {
	names := map[string]bool{}
	for _, p := range parts {
		for n := range p.sub {
			names[n] = true
		}
		for n := range p.arch {
			names[n] = true
		}
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	slices.Sort(sorted)
	out := make(map[string]vpick, len(sorted))
	for _, n := range sorted {
		for i, p := range parts {
			if !p.holds(n) {
				continue
			}
			a, err := away(i, n)
			if err != nil {
				return nil, err
			}
			if a {
				continue
			}
			h, inSub := p.sub[n]
			out[n] = vpick{member: i, inSub: inSub, hash: h}
			break
		}
	}
	return out, nil
}

// part reads what a member holds of the view's subdir and of noarch: a local's current shards, a remote's served shard index or the names
// of its classic index. changed is the newest time of its state; shards is false when a remote's index of either is a classic one.
func (v *vview) part(ctx context.Context, st Store, m *vmember) (p vpart, changed time.Time, shards bool, err error) {
	p.sub = map[string][32]byte{}
	if v.subdir != noarch {
		p.arch = map[string]bool{}
	}
	if m.local() {
		begin := func(rev rows.Revision) error {
			if rev.ChangedAt.After(changed) {
				changed = rev.ChangedAt
			}
			return nil
		}
		if err := st.ShardIndex(ctx, m.pm.Member.ID, v.subdir, begin, func(e rows.ShardEntry) error {
			p.sub[e.Name] = e.SHA256
			return nil
		}); err != nil {
			return vpart{}, time.Time{}, false, err
		}
		if p.arch != nil {
			if err := st.ShardIndex(ctx, m.pm.Member.ID, noarch, begin, func(e rows.ShardEntry) error {
				p.arch[e.Name] = true
				return nil
			}); err != nil {
				return vpart{}, time.Time{}, false, err
			}
		}
		return p, changed, true, nil
	}
	shards = true
	read := func(x vheld, subdir string, add func(name string, sum [32]byte)) error {
		switch x.how {
		case heldShards:
			ix, err := repodata.ReadShardIndex(x.index.body, shardLimits())
			if err != nil {
				return invalidUpstream("shard index", err)
			}
			if ix.Info.CreatedAt.After(changed) {
				changed = ix.Info.CreatedAt
			}
			for n, sum := range ix.Shards {
				add(n, sum)
			}
		case heldClassic:
			shards = false
			return classicNames(ctx, x, subdir, m.set, func(n string) { add(n, [32]byte{}) })
		}
		return nil
	}
	if err := read(m.sub, v.subdir, func(n string, sum [32]byte) { p.sub[n] = sum }); err != nil {
		return vpart{}, time.Time{}, false, err
	}
	if p.arch != nil {
		if err := read(m.arch, noarch, func(n string, _ [32]byte) { p.arch[n] = true }); err != nil {
			return vpart{}, time.Time{}, false, err
		}
	}
	return p, changed, shards, nil
}

// classicNames calls add with each name a remote's stored classic index lists of the versions its rules deliver, by a streaming scan.
func classicNames(ctx context.Context, x vheld, subdir string, set *rules.Set, add func(string)) error {
	rc, err := openDoc(ctx, x.classic, x.zst)
	if err != nil || rc == nil {
		return err
	}
	defer rc.Close()
	r := repodata.NewReader(untrusted.WithContext(ctx, rc), untrusted.DefaultLimits())
	seen := map[string]bool{}
	for {
		e, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return invalidUpstream("classic index of "+subdir, err)
		}
		fn, err := condapkg.ParseFileName(e.File)
		if err != nil || seen[fn.Name] || (set != nil && !set.Decide(fn.Name, fn.Version).Delivered) {
			continue
		}
		if len(seen) == repodata.MaxMergedNames {
			return invalidUpstream("classic index of "+subdir, repodata.ErrMergeTooLarge)
		}
		seen[fn.Name] = true
		add(fn.Name)
	}
}

// index writes the subdir's shard index of the names a caller sees (R-CONDA-006, R-CONDA-017): each name its member lists in the subdir,
// with that member's shard's hash; show decides a member's names for a caller whose read depends on the package (nil: every name).
func (c *vchoice) index(subdir string, show func(member int, name string) bool) ([]byte, error) {
	shards := map[string][32]byte{}
	for name, p := range c.picks {
		if p.inSub && (show == nil || show(p.member, name)) {
			shards[name] = p.hash
		}
	}
	return repodata.WriteShardIndex(repodata.ShardIndex{Info: repodata.IndexInfo{Subdir: subdir, CreatedAt: c.changed}, Shards: shards})
}

// listed reports whether the choice lists a name in the subdir: a platform subdir without one has no index (404).
func (c *vchoice) listed() bool {
	for _, p := range c.picks {
		if p.inSub {
			return true
		}
	}
	return false
}

// choiceCache keeps the choices of the virtual repositories a replica served last, by key. It holds at most choiceCacheNames names over all
// its choices, at least the last one made; a member's new state is a new key, so nothing is ever stale but a claim decision, which
// virtualView checks before it uses a kept choice.
type choiceCache struct {
	mu      sync.Mutex
	entries []*vchoice // the most recently used last
	names   int
}

// choiceCacheNames bounds the names the cache holds: a virtual repository over conda-forge holds about 25,000 in noarch [V-live].
const choiceCacheNames = 200_000

func (c *choiceCache) get(key string) *vchoice {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.key == key {
			c.entries = append(append(c.entries[:i:i], c.entries[i+1:]...), e)
			return e
		}
	}
	return nil
}

func (c *choiceCache) put(ch *vchoice) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.key == ch.key {
			c.names -= len(e.picks)
			c.entries = append(c.entries[:i:i], c.entries[i+1:]...)
			break
		}
	}
	c.entries = append(c.entries, ch)
	c.names += len(ch.picks)
	for len(c.entries) > 1 && c.names > choiceCacheNames {
		c.names -= len(c.entries[0].picks)
		c.entries = c.entries[1:]
	}
}
