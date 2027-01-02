package rpm

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The build of a virtual repository's metadata (R-RPM-019 to R-RPM-021): each root's members' metadata are merged in the members' order
// into one primary, filelists and other and one advisory, group and module file, signed with the virtual repository's own key and
// published as a local repository's are. A root's inputs (the configuration, the members' delivery rules, the claims, the keys and each
// member's repomd.xml) are recorded with its generation; a build whose inputs did not change publishes nothing.
//
//	local member  ─▶ its published <root>/repodata/repomd.xml and the files it names, through the item store
//	remote member ─▶ the root's snapshot (rpm.paths only), read as a request reads it; the files it names through the remote's engine,
//	                 held to their checksums; an upstream without the root contributes nothing (Q-RPM-70)
//	merge         ─▶ primary in the members' order: delivery rules, patterns, pins and claims, then the first member's <NEVRA>
//	                 (Q-RPM-25), its location rewritten to members/<member tag>/<href> below the root (Q-RPM-66); filelists and other
//	                 follow primary's choice by pkgid; updateinfo, group and modules merged by their ids (R-RPM-020)

// maxVirtualRoots bounds the roots of a virtual repository (R-RPM-019).
const maxVirtualRoots = 256

// maxRepoMDBytes bounds a member's repomd.xml as the merge reads it: rpm's document bound (R-RPM-016).
const maxRepoMDBytes = 16 << 20

// mergeForm is the number of the form the merge writes, an input of every root: a change of it builds each root once more, so that no
// stored primary names a path the handler does not take; a change of the bounds the members share needs one too, or a root refused under
// the old ones stays so. Form 2 names a member by its tag, form 3
// no path longer than a request's.
const mergeForm = "form:3"

// DefaultVirtualInterval is rpm.virtual_index_interval's default, used when Indexer.VirtualInterval is zero.
const DefaultVirtualInterval = time.Minute

// The reasons of a virtual repository's root whose build failed for one member (R-RPM-021).
const (
	// ReasonMemberUnavailable is a remote member that could not be asked and has no stored copy of the root.
	ReasonMemberUnavailable = "member_unavailable"
	// ReasonMemberInvalid is a member whose metadata do not read or do not hold to their checksums.
	ReasonMemberInvalid = "member_invalid"
)

// memberError is a root's build that a member failed: the previous generation stays (Q-DEB-21's rule).
type memberError struct {
	reason, member string
	// detail is what the root's state says behind the reason; "" says the reason alone.
	detail string
	// refused is the fingerprint of the inputs the merge refused (rpm_roots.refused_inputs), which an automatic build merges no second time;
	// "" for a fault that can pass while the inputs stay.
	refused string
	err     error
}

// memberFault is a root's build that the one member named failed, which the root's state names behind the reason.
func memberFault(reason, member string, err error) error {
	return &memberError{reason: reason, member: member, detail: member, err: err}
}

func (e *memberError) Error() string { return e.reason + ": " + e.member + ": " + e.err.Error() }
func (e *memberError) Unwrap() error { return e.err }

// VirtualMember is a member of a virtual repository as the build walks it, in the order of R-REPO-019 step 5.
type VirtualMember struct {
	ID  int64
	Key string
	// Name is the member as the member list writes it (repository.MemberRef), the name Allowed answers with.
	Name  string
	Class string
	Ref   items.RepoRef
	// Delivery is a remote member's compiled delivery rules (remote-curation.md R-CUR-001): the merge leaves out the packages they
	// refuse. Nil delivers everything.
	Delivery *rules.Set
}

// VirtualRepo is a virtual rpm repository as a build reads it from the repository model: its roots of rpm.paths, its members in order
// and a fingerprint of the configuration that decides the merge (its version, its nested repositories' and its members', and the members' delivery rules).
type VirtualRepo struct {
	Ref         items.RepoRef
	Paths       []string
	Members     []VirtualMember
	Fingerprint string
}

// VirtualRepos looks a virtual repository up and answers which members serve a package name on stored configuration only: the patterns,
// the pin rules, the claims (R-REPO-019 steps 2, 3 and 5), never a caller. Allowed names the members by VirtualMember.Name. CatchUp returns
// once both answer from every change stored before the call.
type VirtualRepos interface {
	indexbuild.Catcher
	Virtual(ctx context.Context, id int64) (VirtualRepo, bool, error)
	Allowed(ctx context.Context, id int64, name string) (map[string]bool, error)
}

// MemberFiles reads a generated item of a local member: the files of its published generation.
type MemberFiles interface {
	Open(ctx context.Context, repo items.RepoRef, path string) (rc io.ReadCloser, found bool, err error)
}

// memberInput is one member's metadata of a root: its repomd.xml and where its files are read.
type memberInput struct {
	m     VirtualMember
	index int
	md    *repodata.UpstreamRepoMD
	up    discover.Upstream
}

func (in memberInput) local() bool { return in.up == nil }

// readVirtual reads a virtual repository for its build and the digest of the claims its roots are named after, as they are stored when the
// build runs (indexbuild.ReadCurrent, Q-RPM-98720); ok is false for an id that names none.
func (x *Indexer) readVirtual(ctx context.Context, repoID int64) (vr VirtualRepo, claims string, ok bool, err error) {
	err = indexbuild.ReadCurrent(ctx, x.Virtual, func(ctx context.Context) (bool, error) {
		if vr, ok, err = x.Virtual.Virtual(ctx, repoID); err != nil || !ok {
			return false, err
		}
		claims, err = x.Store.claimsFingerprint(ctx)
		return true, err
	})
	return vr, claims, ok, err
}

// buildVirtual builds the roots of a virtual repository (R-RPM-019): its local members' published roots and its rpm.paths. A root no
// longer served is retired as a root that left a local repository's depth (Q-RPM-46).
func (x *Indexer) buildVirtual(ctx context.Context, repo buildRepo, args indexjob.Args) error {
	if x.Virtual == nil {
		return errors.New("rpm: this process builds no virtual repository")
	}
	vr, claims, ok, err := x.readVirtual(ctx, repo.ref.ID)
	if err != nil || !ok {
		return err
	}
	// The generations are read before the members' metadata: a member that publishes meanwhile is recorded as older than what was merged,
	// which withholds a root too many after a restore and never one too few (Q-RPM-204).
	var members map[int64]map[string]string
	if err := x.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		members, err = memberGenerations(ctx, qs, repo.ref.ID)
		return err
	}); err != nil {
		return err
	}
	published, wanted, err := x.virtualRoots(ctx, vr)
	if err != nil {
		return err
	}
	if err := x.Store.ensureRoots(ctx, repo.ref.ID, wanted); err != nil {
		return err
	}
	var all []q.RpmDueRootsRow
	var nowUs int64
	if err := x.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		if all, err = qs.RpmDueRoots(ctx, q.RpmDueRootsParams{RepoID: repo.ref.ID, Every: true}); err != nil {
			return err
		}
		nowUs, err = qs.RpmDatabaseNow(ctx)
		return err
	}); err != nil {
		return err
	}
	var todo, retire []q.RpmDueRootsRow
	for _, d := range all {
		if slices.Contains(wanted, d.Root) {
			todo = append(todo, d)
		} else {
			retire = append(retire, d)
		}
	}
	next, first := x.retireRoots(ctx, repo, retire, time.UnixMicro(nowUs).UTC())
	if len(todo) == 0 {
		return x.enqueueRetired(ctx, repo, next, first)
	}
	vb := &virtualBuild{
		x: x, vr: vr, published: published, members: members[repo.ref.ID], allowed: map[string]map[string]bool{}, ups: map[int64]discover.Upstream{},
		lim:  x.limits(),
		base: mergeForm + "|" + vr.Fingerprint + "|claims:" + claims,
	}
	room := indexjob.NewRoom(x.Log, x.sleep)
	for _, d := range todo {
		started := time.Now()
		outcome, err := room.Build(ctx, func() (string, error) { return vb.root(ctx, repo, d, args.Full) })
		if errors.Is(err, errNoSigningKey) {
			first = indexjob.FirstFailure(first, x.withoutKey(ctx, repo, []q.RpmDueRootsRow{d}))
			continue
		}
		indexjob.Built(x.Observe, repo.ref.Class, outcome, started)
		if err == nil {
			continue
		}
		x.log().Error("the build of a root of a virtual repository failed", "repository", repo.name, "root", d.Root, "error", err)
		var me *memberError
		refused := ""
		if errors.As(err, &me) {
			refused = me.refused
		}
		if ferr := x.Store.failRoot(ctx, repo.ref.ID, d.Root, indexjob.FailedSeq(d.ChangeSeq, d.BuiltSeq), reasonOf(err), refused); ferr != nil {
			err = errors.Join(err, ferr)
		}
		if me == nil || me.reason == ReasonMemberUnavailable {
			// A member whose metadata do not read or are withheld, and members too large together, are a state a member's next build or a
			// setting changes; an upstream that could not be asked is retried.
			first = indexjob.FirstFailure(first, err)
		}
	}
	return x.enqueueRetired(ctx, repo, next, first)
}

// virtualRoots are the roots a virtual repository serves (R-RPM-019): its local members' published roots and its rpm.paths, sorted, at
// most maxVirtualRoots; published names the roots of each local member.
func (x *Indexer) virtualRoots(ctx context.Context, vr VirtualRepo) (map[int64][]string, []string, error) {
	var locals []int64
	for _, m := range vr.Members {
		if m.Class == "local" {
			locals = append(locals, m.ID)
		}
	}
	published, err := x.Store.publishedRoots(ctx, locals)
	if err != nil {
		return nil, nil, err
	}
	wanted := slices.Clone(vr.Paths)
	for _, roots := range published {
		wanted = append(wanted, roots...)
	}
	slices.Sort(wanted)
	wanted = slices.Compact(wanted)
	if len(wanted) > maxVirtualRoots {
		x.log().Warn("a virtual repository serves more roots than it may; the first are built", "repository", vr.Ref.Name.String(),
			"roots", len(wanted), "max", maxVirtualRoots)
		wanted = wanted[:maxVirtualRoots]
	}
	return published, wanted, nil
}

func fingerprints(keys []*openpgp.Key) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k.Fingerprint)
	}
	return out
}

// virtualBuild is one build of a virtual repository: what every root shares.
type virtualBuild struct {
	x         *Indexer
	vr        VirtualRepo
	published map[int64][]string
	// members is, per root, the digest of the generations its local members published before the build read them.
	members map[string]string
	base    string
	// allowed caches the members that may serve a name (VirtualRepos.Allowed); ups the remote members' background upstreams.
	allowed map[string]map[string]bool
	ups     map[int64]discover.Upstream
	// lim bounds the reads of the members' files and, for the members of a root together, the packages the merge takes (lim.KeptBytes) and
	// each merged list (lim.MergedBytes; Q-RPM-209, Q-RPM-114530).
	lim repodata.Limits
}

// maxDropped bounds the packages a merge drops before primary chose them. One beyond it fails the root when it is chosen next.
const maxDropped = 10_000

// entryOf names an entry of a member's list: the member's place and the package's pkgid.
type entryOf struct {
	member int
	pkgid  string
}

// unreadEntries are what the merge of a root left out of its members' files because it does not read (Q-RPM-9710).
type unreadEntries struct {
	// files counts them per member's file, "<member> <file>", for the log.
	files map[string]*repodata.Unread
	// paths counts, per member, the packages whose path below members/ no request can name.
	paths map[string]*repodata.Unread
	// dropped are the packages whose entry of filelists or other does not read: no list of the merge names them.
	dropped map[entryOf]bool
}

// add counts an entry of a member's file left out for why.
func (u *unreadEntries) add(member, file string, why error) {
	count(&u.files, member+" "+file, why)
}

func count(of *map[string]*repodata.Unread, key string, why error) {
	if *of == nil {
		*of = map[string]*repodata.Unread{}
	}
	if (*of)[key] == nil {
		(*of)[key] = &repodata.Unread{}
	}
	(*of)[key].Add(nil, why)
}

// log names the files that lost entries and the members that lost packages, which no screen does.
func (u *unreadEntries) log(l *slog.Logger, repository, root string) {
	for _, k := range slices.Sorted(maps.Keys(u.files)) {
		member, file, _ := strings.Cut(k, " ")
		l.Warn("a member's metadata have entries Quader does not read: a virtual repository leaves them out and lists the others",
			"repository", repository, "root", root, "member", member, "file", file, "entries", u.files[k].Count, "first", u.files[k].First.Error())
	}
	for _, member := range slices.Sorted(maps.Keys(u.paths)) {
		l.Warn("a member's packages lie too deep or too long for a path below the virtual repository's: it leaves them out and lists the others",
			"repository", repository, "root", root, "member", member, "packages", u.paths[member].Count, "first", u.paths[member].First.Error())
	}
}

// root builds one root: it reads the members' repomd.xml, and merges, signs and publishes them when they or the configuration changed
// since the root's last generation; otherwise it records the check, also of a root whose members are too large together and have not changed
// since (Q-RPM-114530). The inputs are compared with the keys of its start; the keys are opened
// once the members are merged, as a local build does (buildRoot): a key withdrawn meanwhile signs nothing (errNoSigningKey), and the record
// names the keys that signed.
func (vb *virtualBuild) root(ctx context.Context, repo buildRepo, d q.RpmDueRootsRow, full bool) (string, error) {
	x := vb.x
	signers, err := x.checkKey(ctx, repo.ref.ID)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	in, err := x.reader()(ctx, repo.ref.ID, d.Root, nil)
	if err != nil || !in.found {
		return indexbuild.OutcomeUnchanged, err
	}
	inputs, merges, err := vb.inputs(ctx, d.Root)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	fp := vb.recorded(d.Root, merges, signers)
	if in.hold.Token == "" && inputsUnchanged(in.row, fp, full) {
		return indexbuild.OutcomeUnchanged, x.Store.recordInputs(ctx, nil, repo.ref.ID, d.Root, fp)
	}
	if in.hold.Token == "" && stillRefused(in.row, fp, full) {
		return indexbuild.OutcomeUnchanged, x.Store.recordCheck(ctx, repo.ref.ID, d.Root)
	}
	readSeq := in.row.ChangeSeq
	if readSeq <= in.row.BuiltSeq {
		if readSeq, err = x.Store.markRoot(ctx, repo.ref.ID, d.Root); err != nil {
			return indexbuild.OutcomeFailed, err
		}
	}
	pub, err := x.publisher()
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	spools := indexjob.NewSpools(pub, x.Log)
	defer spools.Close()
	merged, attached, err := vb.merge(ctx, d.Root, inputs, spools)
	if err != nil {
		var me *memberError
		if errors.As(err, &me) && me.reason == ReasonMembersTooLarge {
			me.refused = fp
		}
		return indexbuild.OutcomeFailed, err
	}
	keys, date, err := x.signersAndDate(ctx, repo.ref.ID, in)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	fp = vb.recorded(d.Root, merges, fingerprints(keys))
	return x.publishRoot(ctx, pub, repo, d.Root, in, readSeq, assemble(merged, attached, date), date, keys, full, func(ctx context.Context, tx meta.Tx) error {
		return x.Store.recordInputs(ctx, tx, repo.ref.ID, d.Root, fp)
	})
}

// inputsUnchanged reports whether a virtual root's build only records its check (Q-RPM-68): its last build published, nothing changed since
// and the fingerprint of what the merge would read is the one recorded with it. A full build (a restore's fix-up, a reindex,
// R-REPO-016) merges and publishes again whatever its inputs are.
func inputsUnchanged(row q.RpmRootRow, inputs string, full bool) bool {
	return !full && row.Generation > 0 && row.State != indexjob.StateFailed && mergedFingerprint(row.Inputs) == mergedFingerprint(inputs) && row.ChangeSeq <= row.BuiltSeq
}

// stillRefused reports whether the merge of a virtual root was refused for the size of its members together and would be again: what it
// would read is what it read then (Q-RPM-114530). A full build merges whatever its inputs are.
func stillRefused(row q.RpmRootRow, inputs string, full bool) bool {
	return !full && row.State == indexjob.StateFailed && row.RefusedInputs != "" && mergedFingerprint(row.RefusedInputs) == mergedFingerprint(inputs)
}

// inputsPart is the length of each half of rpm_roots.inputs (Q-RPM-204): 128 bits of the fingerprint of what the merge read, in hexadecimal,
// then the digest of the local members' generations (memberGenerations), empty when no local member publishes the root.
const inputsPart = 32

func mergedFingerprint(inputs string) string { return inputs[:min(len(inputs), inputsPart)] }
func mergedMembers(inputs string) string     { return inputs[min(len(inputs), inputsPart):] }

// recorded is rpm_roots.inputs of a root: the fingerprint of what the merge reads and of the keys that sign it, then the members'
// generations.
func (vb *virtualBuild) recorded(root, merges string, signers []string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s|keys:%v", merges, signers))
	return mergedFingerprint(hex.EncodeToString(sum[:])) + vb.members[root]
}

// inputs reads each member's repomd.xml of a root, in the members' order, and a digest of them and of the configuration.
func (vb *virtualBuild) inputs(ctx context.Context, root string) ([]memberInput, string, error) {
	h := sha256.New()
	h.Write([]byte(vb.base))
	var out []memberInput
	for i, m := range vb.vr.Members {
		md, up, ok, err := vb.repoMD(ctx, m, root)
		if err != nil {
			return nil, "", err
		}
		if !ok {
			continue
		}
		parsed, err := repodata.ReadRepoMD(md, untrusted.Limits{})
		if err != nil {
			return nil, "", memberFault(ReasonMemberInvalid, m.Name, err)
		}
		sum := sha256.Sum256(md)
		fmt.Fprintf(h, "|%s:%x", m.Name, sum)
		out = append(out, memberInput{m: m, index: i, md: parsed, up: up})
	}
	workmem.Last(ctx).Release()
	return out, hex.EncodeToString(h.Sum(nil)), nil
}

// repoMD reads a member's repomd.xml of a root: a local member's published one, a remote member's snapshot of a root of rpm.paths. ok is
// false for a member that has no such root; a remote member's upstream that does not serve it is recorded (Q-RPM-70).
func (vb *virtualBuild) repoMD(ctx context.Context, m VirtualMember, root string) ([]byte, discover.Upstream, bool, error) {
	x := vb.x
	switch m.Class {
	case "local":
		if !slices.Contains(vb.published[m.ID], root) {
			return nil, nil, false, nil
		}
		// A member's metadata a restore's replay withholds name a file that is gone: they are merged once the member's next build published,
		// which queues this build again (Q-ARCH-1534).
		if held, _, err := x.Store.IndexHold(ctx, m.ID, root); err != nil || held {
			if held {
				err = memberFault(indexjob.ReasonMemberWithheld, m.Name, errors.New("its metadata are built again after a restore"))
			}
			return nil, nil, false, err
		}
		b, found, err := vb.readLocal(ctx, m, build.Under(root, build.RepoMD), maxRepoMDBytes)
		return b, nil, found, err
	case "remote":
		if !slices.Contains(vb.vr.Paths, root) || x.Remote == nil || x.Snapshot == nil {
			return nil, nil, false, nil
		}
		up, err := vb.upstream(ctx, m)
		if err != nil {
			return nil, nil, false, memberFault(ReasonMemberUnavailable, m.Name, err)
		}
		md, err := x.Snapshot(ctx, up, m.ID, root)
		switch {
		case err == nil:
			return md, up, true, nil
		case errs.IsUpstreamNotFound(err):
			return nil, nil, false, x.Store.MarkRemoteRootAbsent(ctx, m.ID, up.Base().String(), root, errs.AskedAt(err))
		case errs.KindOf(err) == errs.NotFound:
			return nil, nil, false, nil // an offline remote that stores no snapshot of the root contributes nothing (Q-RPM-202)
		case errors.Is(err, repodata.ErrInvalid):
			return nil, nil, false, memberFault(ReasonMemberInvalid, m.Name, err)
		}
		return nil, nil, false, memberFault(ReasonMemberUnavailable, m.Name, err)
	}
	return nil, nil, false, nil
}

func (vb *virtualBuild) upstream(ctx context.Context, m VirtualMember) (discover.Upstream, error) {
	if up, ok := vb.ups[m.ID]; ok {
		return up, nil
	}
	up, err := vb.x.Remote.Background.Upstream(ctx, m.ID, "virtual-"+vb.vr.Ref.Name.Key)
	if err != nil {
		return nil, err
	}
	vb.ups[m.ID] = up
	return up, nil
}

// readLocal reads a generated file of a local member, at most max bytes, charged as what an upstream hands the build is (Q-ARCH-192350).
func (vb *virtualBuild) readLocal(ctx context.Context, m VirtualMember, path string, max int64) ([]byte, bool, error) {
	if vb.x.Members == nil {
		return nil, false, errors.New("rpm: the build reads no local member's files")
	}
	var b []byte
	found := false
	err := workmem.Take(ctx, func(ctx context.Context) error {
		rc, ok, err := vb.x.Members.Open(ctx, m.Ref, path)
		if err != nil || !ok {
			return err
		}
		defer func() { _ = rc.Close() }()
		b, err = workmem.NewMeter(ctx, 1).ReadAll(untrusted.Limit(rc, max), -1)
		found = err == nil
		return err
	})
	return b, found, err
}

// data reads a file a member's repomd.xml names, decompressed: a local member's from its published generation, a remote member's through
// its engine, held to the checksum repomd.xml names (R-RPM-021).
func (vb *virtualBuild) data(ctx context.Context, root string, in memberInput, d repodata.UpstreamData) (io.Reader, error) {
	bad := func(err error) error { return memberFault(ReasonMemberInvalid, in.m.Name, err) }
	path := build.Under(root, d.Location)
	var body []byte
	if in.local() {
		b, found, err := vb.readLocal(ctx, in.m, path, vb.lim.FileBytes)
		if untrusted.IsTooLarge(err) {
			return nil, bad(fmt.Errorf("its %s is larger than %d bytes", path, vb.lim.FileBytes))
		}
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, bad(fmt.Errorf("its %s is gone", path))
		}
		body = b
	} else {
		b, found, err := vb.x.Remote.Read(ctx, in.up, path, vb.lim.FileBytes)
		switch {
		case errors.Is(err, repodata.ErrInvalid):
			return nil, bad(err) // the remote refused the file (Q-RPM-212): asking again ends the same
		case err != nil:
			return nil, memberFault(ReasonMemberUnavailable, in.m.Name, err)
		case !found:
			return nil, bad(fmt.Errorf("the upstream has no %s, which its repomd.xml names", path))
		case b == nil:
			return nil, bad(fmt.Errorf("the upstream's %s is larger than %d bytes", path, vb.lim.FileBytes))
		case !matches(b, d.ChecksumType, d.Checksum):
			return nil, bad(fmt.Errorf("the upstream's %s is not the file its repomd.xml names", path))
		}
		body = b
	}
	r, err := repodata.Decompress(ctx, bytes.NewReader(body), d.Location, vb.lim.Bytes)
	if err != nil {
		return nil, readFault(ctx, in.m, err)
	}
	return untrusted.WithContext(ctx, r), nil
}

// readFault is why the read of a member's list ended early: the end of the build, the memory guard's refusal, or a fault of the member's
// file.
func readFault(ctx context.Context, m VirtualMember, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if untrusted.NoRoom(err) {
		return err
	}
	return memberFault(ReasonMemberInvalid, m.Name, err)
}

// keeps decides a member's package: a remote member's delivery rules first, then the virtual repository's patterns, pin rules and
// claims (R-RPM-019).
func (vb *virtualBuild) keeps(ctx context.Context, m VirtualMember, name, version string) (bool, error) {
	if m.Delivery != nil && !m.Delivery.Decide(name, version).Delivered {
		return false, nil
	}
	allowed, ok := vb.allowed[name]
	if !ok {
		var err error
		if allowed, err = vb.x.Virtual.Allowed(ctx, vb.vr.Ref.ID, name); err != nil {
			return false, err
		}
		vb.allowed[name] = allowed
	}
	return allowed[m.Name], nil
}

// merge merges the members' metadata of a root (R-RPM-019, R-RPM-020). A package is listed when each of its three entries reads: primary is
// chosen first, so where filelists or other then lacks a chosen package for an entry that does not read, the lists are merged once more
// without it, and the next member that has the package may give it (Q-RPM-9710). The merged lists are in spools, which holds nothing else.
func (vb *virtualBuild) merge(ctx context.Context, root string, inputs []memberInput, spools *indexjob.Spools) (spooledLists, []build.Attached, error) {
	var merged spooledLists
	var unread *unreadEntries
	dropped := map[entryOf]bool{}
	for again := false; ; again = true {
		unread = &unreadEntries{dropped: dropped}
		spools.Close() // the files of the first merge
		m, missing, err := vb.lists(ctx, root, inputs, unread, spools)
		if err != nil {
			return spooledLists{}, nil, err
		}
		if missing == nil {
			merged = m
			break
		}
		if again {
			return spooledLists{}, nil, missing
		}
	}
	attached, err := vb.attached(ctx, root, inputs, unread)
	if err == nil {
		unread.log(vb.x.log(), vb.vr.Ref.Name.String(), rootName(root))
	}
	return merged, attached, err
}

// lists merges primary, then filelists and other after its choice, without the packages unread dropped before. missing is the fault of a
// merge whose filelists or other lacks chosen packages because their entries do not read; they are then in unread.dropped.
//
// The head of a list states the number of its packages, which the end of primary's merge gives: filelists and other go into the spool as
// they are merged, primary's frames wait there in a file of their own and are copied behind its head last.
func (vb *virtualBuild) lists(
	ctx context.Context, root string, inputs []memberInput, unread *unreadEntries, spools *indexjob.Spools,
) (out spooledLists, missing, err error) {
	var merged [len(out.data)]repodata.Chunker
	var files [len(out.data)]listFile
	staged := spools.File(ctx)
	merged[repodata.Primary].To = func(frame []byte, _ int) error {
		_, err := staged.Write(frame)
		return err
	}
	choice, err := vb.primary(ctx, root, inputs, unread, &merged[repodata.Primary])
	if err != nil {
		return out, nil, err
	}
	for _, k := range []repodata.Kind{repodata.Filelists, repodata.Other} {
		if files[k], err = newListFile(ctx, spools, k, choice.Count()); err != nil {
			return out, nil, err
		}
		merged[k].To = files[k].AddChunk
		lacks, err := vb.follow(ctx, root, inputs, choice, k, unread, &merged[k])
		if err != nil {
			return out, nil, err
		}
		missing = cmp.Or(missing, lacks)
	}
	if missing != nil {
		return out, missing, nil
	}
	for k := range merged {
		if err := merged[k].Flush(); err != nil {
			return out, nil, err
		}
	}
	if files[repodata.Primary], err = stagedPrimary(ctx, spools, staged, choice.Count()); err != nil {
		return out, nil, err
	}
	for k := range files {
		if err := out.finish(repodata.Kind(k), files[k]); err != nil {
			return out, nil, err
		}
	}
	return out, nil, nil
}

// stagedPrimary copies the frames of primary's merge, which hold count packages, behind the head that states count, and gives their room
// of the spool back.
func stagedPrimary(ctx context.Context, spools *indexjob.Spools, staged *indexjob.SpoolFile, count int) (listFile, error) {
	frames, err := staged.Finish()
	if err != nil {
		return listFile{}, err
	}
	f, err := newListFile(ctx, spools, repodata.Primary, count)
	if err != nil {
		return f, err
	}
	if err := f.AddChunks(frames.Reader(), count); err != nil {
		return f, err
	}
	return f, frames.Close()
}

// primary chooses the packages of the merge and writes their entries of primary to out. A package whose path below members/ passes the
// bounds of a path is left out, and a member without a primary Quader reads fails the root (R-RPM-019). What counts against the bounds the
// members share is what the merge takes, as the merged list names it; the members after the one that passes a bound are not read
// (Q-RPM-114530).
func (vb *virtualBuild) primary(ctx context.Context, root string, inputs []memberInput, unread *unreadEntries, out *repodata.Chunker) (*repodata.Merge, error) {
	choice := repodata.NewMerge(nil)
	size := &folderSize{what: repodata.ExcessRows, limit: vb.lim.KeptBytes}
	list := &folderSize{what: repodata.Primary.Type(), limit: vb.lim.MergedBytes()}
	for _, in := range inputs {
		lists := in.md.Lists(repodata.Primary)
		if len(lists) == 0 {
			return nil, memberFault(ReasonMemberInvalid, in.m.Name, fmt.Errorf("its repomd.xml of %s names no primary Quader reads", rootName(root)))
		}
		r, err := vb.data(ctx, root, in, lists[0])
		if err != nil {
			return nil, err
		}
		var left func([]string, error)
		if !in.local() {
			left = func(_ []string, why error) { unread.add(in.m.Name, repodata.Primary.Type(), why) }
		}
		size.member(in.m.Name)
		list.member(in.m.Name)
		before := out.Bytes
		var own error // a fault of the build's, not of the member's file
		_, err = repodata.ReadPrimary(r, vb.lim, left, func(p repodata.PackageRow) error {
			if unread.dropped[entryOf{in.index, p.Checksum}] {
				return nil
			}
			keep, err := vb.keeps(ctx, in.m, p.Name, p.EVR.String())
			if err != nil {
				own = err
				return err
			}
			c := repodata.Candidate{Name: p.Name, Arch: p.Arch, EVR: p.EVR, PkgID: p.Checksum}
			if !keep || !choice.Offers(c) {
				return nil
			}
			p.Location = "members/" + membertag.Of(in.m.ID) + "/" + p.Location
			if !rows.PathFits(build.Under(root, p.Location)) {
				count(&unread.paths, in.m.Name, errors.New(p.Name))
				return nil
			}
			if size.add(p.KeptBytes()); size.past() {
				return nil // nothing more is kept; the read goes on, so that the refusal says what this member adds
			}
			choice.Take(in.index, c)
			own = out.Add(repodata.Relocate(p.Raw, p.LocationSpan, p.Location))
			return own
		})
		workmem.Last(ctx).Release() // the file is merged; what follows holds none of it
		if own != nil {
			return nil, own
		}
		if err != nil {
			return nil, readFault(ctx, in.m, err)
		}
		if size.past() {
			return nil, vb.tooLarge(root, size)
		}
		if list.add(out.Bytes - before); list.past() {
			return nil, vb.tooLarge(root, list)
		}
	}
	return choice, nil
}

// follow copies the filelists or other entries of the packages primary chose, by pkgid (Q-RPM-25): a member whose file lacks one of its
// chosen packages fails the root. Where the file has at least as many entries that do not read, those are the packages it lacks: they go
// into unread.dropped, and lacks is the fault to report should the next merge lack one too. The members after the one that passes the
// bound of a merged list are not read.
func (vb *virtualBuild) follow(
	ctx context.Context, root string, inputs []memberInput, choice *repodata.Merge, k repodata.Kind, unread *unreadEntries, out *repodata.Chunker,
) (lacks, err error) {
	seen, explained := map[string]bool{}, 0
	list := &folderSize{what: k.Type(), limit: vb.lim.MergedBytes()}
	for _, in := range inputs {
		lists := in.md.Lists(k)
		if len(lists) == 0 {
			continue
		}
		r, err := vb.data(ctx, root, in, lists[0])
		if err != nil {
			return nil, err
		}
		var left func(string, error)
		n := 0
		if !in.local() {
			left = func(id string, why error) {
				unread.add(in.m.Name, k.Type(), why)
				if n++; id != "" && len(unread.dropped) < maxDropped { // also of a package the merge would choose next
					unread.dropped[entryOf{in.index, id}] = true
				}
			}
		}
		list.member(in.m.Name)
		before := out.Bytes
		var own error // a fault of the build's, not of the member's file
		_, err = repodata.ReadPackageIDs(r, k, vb.lim, left, func(id string, raw []byte) error {
			if choice.Chosen(in.index, id) && !seen[id] {
				seen[id] = true
				own = out.Add(raw)
			}
			return own
		})
		workmem.Last(ctx).Release()
		if own != nil {
			return nil, own
		}
		if err != nil {
			return nil, readFault(ctx, in.m, err)
		}
		if list.add(out.Bytes - before); list.past() {
			return nil, vb.tooLarge(root, list)
		}
		if missing := choice.Missing(in.index, seen); len(missing) <= n {
			explained += len(missing)
			for _, id := range missing {
				unread.dropped[entryOf{in.index, id}] = true
			}
		}
	}
	if len(seen) == choice.Count() {
		return nil, nil
	}
	lacks = vb.together(fmt.Errorf("the %s of the members of %s lists %d of the %d packages their primary chose", k.Type(), rootName(root), len(seen), choice.Count()))
	if len(seen)+explained == choice.Count() {
		return lacks, nil
	}
	return nil, lacks
}

// together is a fault of a root's members taken together, which no one of them has alone: it names the virtual repository.
func (vb *virtualBuild) together(err error) error {
	return &memberError{reason: ReasonMemberInvalid, member: vb.vr.Ref.Name.String(), err: err}
}

// attachedTypes are the types of repomd.xml an attached document of the merge is read from, by preference: the group file plain or
// compressed in any of the compressions createrepo_c writes.
func attachedTypes(name string) []string {
	switch name {
	case repodata.NameUpdateinfo:
		return []string{"updateinfo"}
	case repodata.NameComps:
		return []string{"group", "group_zst", "group_xz", "group_gz"}
	case repodata.NameModules:
		return []string{"modules"}
	}
	return nil
}

// findAttached is the file a member's repomd.xml names for an attached document.
func findAttached(md *repodata.UpstreamRepoMD, name string) (repodata.UpstreamData, bool) {
	for _, typ := range attachedTypes(name) {
		if d, ok := md.Find(typ); ok {
			return d, true
		}
	}
	return repodata.UpstreamData{}, false
}

// attached merges the members' advisories, groups and modules of a root (R-RPM-020); a kind no member has is left out. The merge opens one
// member's file after the other, so one is held at a time. An advisory or a group that does not read is left out, whichever the member's
// class: a person wrote the document (Q-RPM-9710).
func (vb *virtualBuild) attached(ctx context.Context, root string, inputs []memberInput, unread *unreadEntries) ([]build.Attached, error) {
	var out []build.Attached
	for _, kind := range repodata.AttachedKinds() {
		var parts []repodata.Document
		var reading string // the member whose file the merge reads
		var openErr error
		for _, in := range inputs {
			d, ok := findAttached(in.md, kind.Name)
			if !ok {
				continue
			}
			parts = append(parts, func() (io.Reader, error) {
				reading = in.m.Name
				var r io.Reader
				if r, openErr = vb.data(ctx, root, in, d); openErr != nil {
					return nil, openErr
				}
				return untrusted.Limit(r, repodata.MaxMergedBytes), nil
			})
		}
		if len(parts) == 0 {
			continue
		}
		body, err := vb.mergeAttached(ctx, kind.Name, parts, func(why error) { unread.add(reading, kind.Name, why) })
		workmem.Last(ctx).Release()
		var re *repodata.Error
		switch {
		case err == nil:
			out = append(out, build.Attached{Name: kind.Name, Body: body})
		case openErr != nil, ctx.Err() != nil:
			return nil, err
		case errors.As(err, &re) && re.Together:
			return nil, vb.together(err)
		default:
			return nil, memberFault(ReasonMemberInvalid, reading, err)
		}
	}
	return out, nil
}

func (vb *virtualBuild) mergeAttached(ctx context.Context, name string, parts []repodata.Document, left func(error)) ([]byte, error) {
	switch name {
	case repodata.NameUpdateinfo:
		return repodata.MergeUpdateinfo(parts, vb.lim, left)
	case repodata.NameComps:
		return repodata.MergeComps(parts, vb.lim, left)
	}
	return repodata.MergeModules(ctx, parts, vb.lim)
}
