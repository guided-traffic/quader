package conda

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The virtual class (formats/conda.md R-CONDA-017, R-CONDA-019). A virtual repository takes each package name of a subdir whole from one
// member (Q-CONDA-14): after the claims, pin rules and patterns (searchguard.KeepsPackage, R-REPO-023), the first member in the resolution order
// whose index of the subdir or of noarch lists the name. The core resolves no path of it: the handlers (handlers_virtual.go) plan the
// members, read what each holds of the subdir and noarch, and keep the choice in the replica's reading cache, keyed by the members' states:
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
const virtualRenderVersion = 2

// How a member holds a subdir.
const (
	// heldShards: the member's index of the subdir is a shard index, a local's or a remote's.
	heldShards uint8 = iota + 1
	// heldClassic: a remote whose upstream has the subdir's classic index and no shard index.
	heldClassic
	// heldNone: a remote whose upstream has neither, an empty subdir, or refuses both beside a subdir it serves; or a remote member that
	// was left out.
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
	// moved says that the merge read rows of a local member at another revision than the view's (mergeMembers).
	moved bool
}

// vchoice is the choice of a subdir's names, as it is kept.
type vchoice struct {
	key [32]byte
	// picks are every name the members hold in the subdir or in noarch, each with its member.
	picks map[string]vpick
	// names are the picks' names, sorted, and digest is what the picks give a caller who reads every member whole (seen).
	names  []string
	digest [32]byte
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
// that member's names as its own indexes show them (vview.reads).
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
	if v.partial {
		v.c, err = f.choose(ctx, rq, v, key)
		return v, err
	}
	kept, made := readingKey(readingChoice, "", key), false
	if v.c, err = formats.LoadReading(ctx, rq.Host.Readings(), kept, func(ctx context.Context) (*vchoice, int64, error) {
		made = true
		c, err := f.choose(ctx, rq, v, key)
		if err != nil {
			return nil, 0, err
		}
		return c, c.bytes(), nil
	}); err != nil || made {
		return v, err
	}
	ok, err := v.valid(ctx, rq, v.c)
	if err != nil || ok {
		return v, err
	}
	if v.c, err = f.choose(ctx, rq, v, key); err != nil {
		return nil, err
	}
	rq.Host.Readings().Put(kept, v.c, v.c.bytes())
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
// sees what it stored, and nothing where it stored nothing. A subdir whose every index the upstream refuses is empty where the other one is
// read (discover.Folders, Q-CONDA-69390); else the refusal is the member's failure.
func (f *Format) readHeld(ctx context.Context, m *vmember, subdir string) error {
	subs := []string{subdir}
	if subdir != noarch {
		subs = append(subs, noarch)
	}
	leave := func(err error) error {
		if ctx.Err() != nil || !errs.IsMemberFailure(err) {
			return err
		}
		m.failure, m.sub, m.arch = err, vheld{how: heldNone}, vheld{}
		return nil
	}
	var read discover.Folders
	for i, s := range subs {
		h, err := f.held(ctx, m.mrq, s)
		switch {
		case read.Hold(err):
			h = vheld{how: heldNone}
		case err != nil:
			return leave(err)
		}
		read.Read(h.current())
		if i == 0 {
			m.sub = h
		} else {
			m.arch = h
		}
	}
	if err := read.Err(); err != nil {
		return leave(err)
	}
	return nil
}

// current reports whether an index the member holds of the subdir is the upstream's within its period.
func (h vheld) current() bool { return h.index.doc.Current() || h.classic.Current() }

// held is what a remote holds of one subdir: its shard index, else its classic index, else nothing.
func (f *Format) held(ctx context.Context, mrq *formats.Request, subdir string) (vheld, error) {
	s, err := f.servedIndex(ctx, mrq, subdir)
	if err := noFill(err); err != nil {
		return vheld{}, err
	}
	if s.doc != nil && !s.doc.Status.Negative && s.body != nil {
		return vheld{how: heldShards, index: s}, nil
	}
	doc, zst, err := f.classicDoc(ctx, mrq, subdir, false)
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
func (v *vview) key(rq *formats.Request) [32]byte {
	h := sha256.New()
	put := func(ss ...string) {
		for _, s := range ss {
			_, _ = io.WriteString(h, s)
			_, _ = h.Write([]byte{0})
		}
	}
	put(strconv.FormatInt(rq.RepoRef().ID, 10), strconv.FormatInt(rq.Repo.Serving, 10), rq.Endpoint.Name, rq.Endpoint.ExposureFingerprint,
		v.subdir, strconv.Itoa(virtualRenderVersion))
	for _, m := range v.ms {
		put(strconv.FormatInt(m.pm.Member.ID, 10), strconv.Itoa(int(m.pm.Tier)), strconv.FormatBool(m.pm.MayFill),
			strconv.FormatInt(m.mrq.Repo.Serving, 10), m.set.Fingerprint(), strconv.FormatInt(m.rev.Revision, 10))
		for _, x := range []vheld{m.sub, m.arch} {
			put(strconv.Itoa(int(x.how)), x.index.key.Variant)
			if x.classic != nil {
				put(hex.EncodeToString(x.classic.Digest[:]), strconv.FormatBool(x.zst))
			}
		}
	}
	return [32]byte(h.Sum(nil))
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
func (f *Format) choose(ctx context.Context, rq *formats.Request, v *vview, key [32]byte) (*vchoice, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	return choice(ctx, st, v, key, f.maxNames, func(ctx context.Context, m *vmember, name string) (bool, error) {
		return searchguard.KeepsPackage(ctx, rq, m.pm.Member, name)
	})
}

// choice is the choice of the view's subdir with keeps as the claims, pin rules and patterns in effect (searchguard.KeepsPackage): the
// request's, and the build's (build.go) with the repository model's. It holds at most most names, all members together, and charges what
// it makes to the replica's memory guard until it is made (Q-CONDA-28090).
func choice(ctx context.Context, st Store, v *vview, key [32]byte, most int, keeps func(ctx context.Context, m *vmember, name string) (bool, error)) (*vchoice, error) {
	c := &vchoice{key: key, shards: true}
	work := workmem.NewMeter(ctx, classicChargeStep)
	defer work.Release()
	all := &choosing{subdir: v.subdir, names: map[string]bool{}, max: most, work: work}
	parts := make([]vpart, len(v.ms))
	for i, m := range v.ms {
		p, changed, shards, err := v.part(ctx, st, m, all)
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
		if err := work.Add(2 * decisionBytes); err != nil {
			return false, err
		}
		asked[k] = a
		c.decisions = append(c.decisions, decision{member: i, name: name, away: a})
		return a, nil
	}
	var err error
	if c.picks, err = pick(all.names, parts, away); err != nil {
		return nil, err
	}
	c.names = slices.AppendSeq(make([]string, 0, len(c.picks)), maps.Keys(c.picks))
	slices.Sort(c.names)
	c.digest = c.digestOf(nil)
	c.byHash = map[[32]byte]string{}
	for name, p := range c.picks {
		if p.inSub && p.hash != ([32]byte{}) {
			c.byHash[p.hash] = name
		}
	}
	if c.shards {
		if c.body, err = c.index(work, v.subdir, nil, c.changed); err != nil {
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

// pick is the per-name source rule of a virtual repository (Q-CONDA-14): every name of the parts (names), each from the first part in the
// resolution order that holds it in the subdir or in noarch and that the claims, pin rules and patterns do not keep it away from (away).
// A name no part may serve is chosen from none. away is asked only of a part that holds the name, and at most once per part.
func pick(names map[string]bool, parts []vpart, away func(member int, name string) (bool, error)) (map[string]vpick, error) {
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
// of its classic index, each name taken into all before the part holds it. changed is the newest time of its state; shards is false when a
// remote's index of either is a classic one.
func (v *vview) part(ctx context.Context, st Store, m *vmember, all *choosing) (p vpart, changed time.Time, shards bool, err error) {
	p.sub = map[string][32]byte{}
	sub := func(name string, sum [32]byte) error {
		if err := all.take(name); err != nil {
			return err
		}
		p.sub[name] = sum
		return nil
	}
	arch := func(name string, _ [32]byte) error {
		if err := all.take(name); err != nil {
			return err
		}
		p.arch[name] = true
		return nil
	}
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
		if err := st.ShardIndex(ctx, m.pm.Member.ID, v.subdir, begin, func(e rows.ShardEntry) error { return sub(e.Name, e.SHA256) }); err != nil {
			return vpart{}, time.Time{}, false, err
		}
		if p.arch != nil {
			if err := st.ShardIndex(ctx, m.pm.Member.ID, noarch, begin, func(e rows.ShardEntry) error { return arch(e.Name, e.SHA256) }); err != nil {
				return vpart{}, time.Time{}, false, err
			}
		}
		return p, changed, true, nil
	}
	shards = true
	read := func(x vheld, subdir string, add func(name string, sum [32]byte) error) error {
		switch x.how {
		case heldShards:
			work := workmem.NewMeter(ctx, classicChargeStep)
			defer work.Release()
			ix, err := readIndex(ctx, work, x.index.body)
			if err != nil {
				return err
			}
			if ix.Info.CreatedAt.After(changed) {
				changed = ix.Info.CreatedAt
			}
			for n, sum := range ix.Shards {
				if err := add(n, sum); err != nil {
					return err
				}
			}
		case heldClassic:
			shards = false
			return classicNames(ctx, x, subdir, m.set, func(n string) error { return add(n, [32]byte{}) })
		}
		return nil
	}
	if err := read(m.sub, v.subdir, sub); err != nil {
		return vpart{}, time.Time{}, false, err
	}
	if p.arch != nil {
		if err := read(m.arch, noarch, arch); err != nil {
			return vpart{}, time.Time{}, false, err
		}
	}
	return p, changed, shards, nil
}

// classicNames calls add once with each name a remote's stored classic index lists of the versions its rules deliver, by a streaming scan
// that add's error ends. The file names count, as in a merge: a record that does not read leaves its name with the member (Q-CONDA-36220).
func classicNames(ctx context.Context, x vheld, subdir string, set *rules.Set, add func(string) error) error {
	rc, err := openDoc(ctx, x.classic, x.zst)
	if err != nil || rc == nil {
		return err
	}
	defer rc.Close()
	r := repodata.NewReader(untrusted.WithContext(ctx, rc), untrusted.DefaultLimits())
	seen := map[string]bool{}
	for {
		e, err := r.NextAny()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return unreadIndex("classic index of "+subdir, err)
		}
		fn, err := condapkg.ParseFileName(e.File)
		if err != nil || seen[fn.Name] || (set != nil && !set.Decide(fn.Name, fn.Version).Delivered) {
			continue
		}
		if err := add(fn.Name); err != nil {
			return err
		}
		seen[fn.Name] = true
	}
}

// seen is the digest of what the choice gives a caller, which every validator and key of an answer made from the choice takes beside the
// choice's key (vview.source): each name show lets pass (nil: every name) with its member, whether the subdir lists it and its shard's
// hash, and the time of the members' states. The key does not say it: a claim moves a pick and no member's state. A name the caller is not
// shown is no part of it (Q-CONDA-60750).
func (c *vchoice) seen(show func(member int, name string) bool) [32]byte {
	if show == nil {
		return c.digest
	}
	return c.digestOf(show)
}

func (c *vchoice) digestOf(show func(member int, name string) bool) [32]byte {
	h := sha256.New()
	hashText(h, c.changed.UTC().Format(time.RFC3339Nano))
	for _, name := range c.names {
		p := c.picks[name]
		if show != nil && !show(p.member, name) {
			continue
		}
		hashText(h, name)
		hashText(h, strconv.Itoa(p.member)+" "+strconv.FormatBool(p.inSub))
		_, _ = h.Write(p.hash[:])
	}
	return [32]byte(h.Sum(nil))
}

// source names what an answer is made from: the kind of the answer, the choice's key, what the choice gives the caller (seen) and the
// digests of the documents read beside them.
func (v *vview) source(kind string, seen [32]byte, docs ...[32]byte) [32]byte {
	h := sha256.New()
	hashText(h, kind)
	for _, d := range append([][32]byte{v.c.key, seen}, docs...) {
		_, _ = h.Write(d[:])
	}
	return [32]byte(h.Sum(nil))
}

// hashText writes s to h with its length before it, so that no two lists of texts are one input: a name of an upstream's index may hold any
// character.
func hashText(h io.Writer, s string) {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(s)))
	_, _ = h.Write(n[:])
	_, _ = io.WriteString(h, s)
}

// index writes the subdir's shard index of the names a caller sees (R-CONDA-006, R-CONDA-017): each name its member lists in the subdir,
// with that member's shard's hash; show decides a member's names for a caller whose read depends on the package (nil: every name). created
// is its created_at, the zero time for none. What it holds is charged to work first.
func (c *vchoice) index(work *workmem.Meter, subdir string, show func(member int, name string) bool, created time.Time) ([]byte, error) {
	shards := map[string][32]byte{}
	for name, p := range c.picks {
		if !p.inSub || show != nil && !show(p.member, name) {
			continue
		}
		if err := work.Add(indexNameBytes); err != nil { // the name is the choice's
			return nil, err
		}
		shards[name] = p.hash
	}
	return packIndex(work, repodata.ShardIndex{Info: repodata.IndexInfo{Subdir: subdir, CreatedAt: created}, Shards: shards})
}

// listed reports whether the choice lists a name in the subdir that show lets pass (nil: every name): a platform subdir without one has no
// index (404).
func (c *vchoice) listed(show func(member int, name string) bool) bool {
	for name, p := range c.picks {
		if p.inSub && (show == nil || show(p.member, name)) {
			return true
		}
	}
	return false
}
