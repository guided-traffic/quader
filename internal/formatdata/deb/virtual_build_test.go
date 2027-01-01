package deb

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

// until is a parsed release with the Valid-Until, the zero time for none.
func until(at time.Time) *release.Release { return &release.Release{ValidUntil: at} }

// R-DEB-025: a member release past its Valid-Until is not merged; an unexpired one hands its Valid-Until on. A member that accepts releases
// past their Valid-Until is merged and hands none on, whether the date has passed or not (Q-DEB-23061).
func TestR_DEB_025_AdmitReleaseHoldsAMemberReleaseToItsValidUntil(t *testing.T) {
	now := *at("2026-11-09T12:00:00Z")
	m := VirtualMember{Key: "debian", Name: "debian"}
	rel := rows.Release{ReleaseDate: at("2026-11-09T10:00:00Z")}

	_, _, err := admitRelease(m, rel, until(*at("2026-11-09T11:00:00Z")), false, virtualInputs{}, now)
	var me *memberError
	if !errors.As(err, &me) || me.reason != ReasonMemberExpired || me.member != "debian" {
		t.Fatalf("an expired release: %v", err)
	}
	_, carried, err := admitRelease(m, rel, until(*at("2026-11-12T00:00:00Z")), false, virtualInputs{}, now)
	if err != nil || carried == nil || !carried.Equal(*at("2026-11-12T00:00:00Z")) {
		t.Fatalf("an unexpired release: %v %v", carried, err)
	}
	_, carried, err = admitRelease(m, rel, until(time.Time{}), false, virtualInputs{}, now)
	if err != nil || carried != nil {
		t.Fatalf("a release without Valid-Until: %v %v", carried, err)
	}
	for _, day := range []string{"2026-11-09T11:00:00Z", "2026-11-12T00:00:00Z"} {
		if rec, carried, err := admitRelease(m, rel, until(*at(day)), true, virtualInputs{}, now); err != nil || carried != nil || rec.Date == "" {
			t.Fatalf("accepted past its Valid-Until %s: %v %v %+v", day, carried, err, rec)
		}
	}
}

// R-DEB-025, Q-DEB-43: a release older than the Date the last build recorded for the address it was fetched from is a rollback; the record counts for
// that address only, and a member without a record (new, or one that left and came back) has no floor.
func TestAdmitReleaseRefusesARollbackOfTheRecordedDate(t *testing.T) {
	now := *at("2026-11-09T12:00:00Z")
	const address = "https://deb.example/debian/"
	m := VirtualMember{Key: "debian", Name: "debian"}
	older := rows.Release{Upstream: address, ReleaseDate: at("2026-11-09T08:00:00Z")}
	prev := virtualInputs{Members: map[string]memberRecord{"debian": {Identity: address, Date: "2026-11-09T09:00:00Z"}}}

	_, _, err := admitRelease(m, older, until(time.Time{}), false, prev, now)
	var me *memberError
	if !errors.As(err, &me) || me.reason != ReasonMemberRollback {
		t.Fatalf("an older Date: %v", err)
	}
	same := rows.Release{Upstream: address, ReleaseDate: at("2026-11-09T09:00:00Z")}
	if rec, _, err := admitRelease(m, same, until(time.Time{}), false, prev, now); err != nil || rec.Date != "2026-11-09T09:00:00Z" || rec.Identity != address {
		t.Fatalf("the same Date: %+v %v", rec, err)
	}
	// A release of another address, or of none, shares no floor with the record, and its own record holds the next one of its address.
	for _, other := range []string{"https://mirror.example/debian/", ""} {
		first := rows.Release{Upstream: other, ReleaseDate: older.ReleaseDate}
		rec, _, err := admitRelease(m, first, until(time.Time{}), false, prev, now)
		if err != nil || rec.Identity != other {
			t.Fatalf("a release of %q beside the record of %s: %+v %v", other, address, rec, err)
		}
		if _, _, err := admitRelease(m, same, until(time.Time{}), false, virtualInputs{Members: map[string]memberRecord{"debian": rec}}, now); err != nil {
			t.Fatalf("the address's release beside the record of %q: %v", other, err)
		}
	}
	// The address is the one the stored row names.
	if got := releaseOf(1, "dists/stable", q.DebRemoteReleasesRow{Upstream: address}).Upstream; got != address {
		t.Errorf("the stored release names the address %q, want %q", got, address)
	}
	if _, _, err := admitRelease(m, older, until(time.Time{}), false, virtualInputs{}, now); err != nil {
		t.Fatalf("no record, no floor: %v", err)
	}
}

// H-727, R-DEB-014: the index state reads, from the inputs a virtual suite's last build recorded, the Date of each remote member's merged
// release; a local member's record has none, and inputs that are absent or do not read give none.
func TestR_DEB_014_TheIndexStateReadsTheDateOfEachRemoteMembersMergedRelease(t *testing.T) {
	inputs := []byte(`{"fingerprint":"v1","members":{"debian":{"date":"2026-11-19T08:00:00Z","identity":"https://deb.example/debian/"},` +
		`"deb-local":{"generation":4},"broken":{"date":"yesterday"}}}`)
	got := mergedDates(inputs)
	if len(got) != 1 || !got["debian"].Equal(*at("2026-11-19T08:00:00Z")) {
		t.Fatalf("mergedDates = %v", got)
	}
	for _, none := range [][]byte{nil, []byte(`null`), []byte(`{`), []byte(`{"members":{"deb-local":{"generation":1}}}`)} {
		if got := mergedDates(none); got != nil {
			t.Errorf("mergedDates(%s) = %v, want none", none, got)
		}
	}
}

// H-727, R-DEB-014, R-DEB-025: a build records each member under its full name, so a remote of the own project and a repository of the
// project upstream of one key (debian, upstream/debian) keep a record each: the index state reads both release dates, and the next build
// holds each to its own Date, not to the other's.
func TestR_DEB_014_TwoMembersOfOneKeyKeepARecordEach(t *testing.T) {
	now := *at("2026-11-20T12:00:00Z")
	const address = "https://deb.example/debian/"
	own := VirtualMember{ID: 1, Key: "debian", Name: "debian", Class: "remote"}
	central := VirtualMember{ID: 2, Key: "debian", Name: "upstream/debian", Class: "remote"}
	var curr virtualInputs
	for _, c := range []struct {
		m    VirtualMember
		date string
		sum  byte
	}{{own, "2026-11-19T08:00:00Z", 1}, {central, "2026-11-05T08:00:00Z", 2}} {
		rec, _, err := admitRelease(c.m, rows.Release{Upstream: address, ReleaseDate: at(c.date), SHA256: [32]byte{c.sum}}, until(time.Time{}), false, virtualInputs{}, now)
		if err != nil {
			t.Fatal(err)
		}
		curr.put(c.m, rec)
	}
	raw, err := json.Marshal(curr)
	if err != nil {
		t.Fatal(err)
	}
	got := mergedDates(raw)
	if len(got) != 2 || !got["debian"].Equal(*at("2026-11-19T08:00:00Z")) || !got["upstream/debian"].Equal(*at("2026-11-05T08:00:00Z")) {
		t.Fatalf("mergedDates = %v, want debian and upstream/debian with their own dates", got)
	}

	var prev virtualInputs
	if err := json.Unmarshal(raw, &prev); err != nil {
		t.Fatal(err)
	}
	if _, _, err := admitRelease(central, rows.Release{Upstream: address, ReleaseDate: at("2026-11-06T08:00:00Z")}, until(time.Time{}), false, prev, now); err != nil {
		t.Errorf("upstream/debian's newer release is held to debian's Date: %v", err)
	}
	var me *memberError
	_, _, err = admitRelease(own, rows.Release{Upstream: address, ReleaseDate: at("2026-11-10T08:00:00Z")}, until(time.Time{}), false, prev, now)
	if !errors.As(err, &me) || me.reason != ReasonMemberRollback || me.member != "debian" {
		t.Errorf("debian's older release: %v, want a rollback of debian", err)
	}
	vr := VirtualRepo{Fingerprint: "v1", Members: []VirtualMember{own, central}}
	swapped := virtualInputs{Members: map[string]memberRecord{"debian": prev.Members["upstream/debian"], "upstream/debian": prev.Members["debian"]}}
	if fingerprintOf(vr, "stable", prev.Members, nil, nil) == fingerprintOf(vr, "stable", swapped.Members, nil, nil) {
		t.Error("the fingerprint does not tell which of the two members merged which release")
	}
}

// TestR_DEB_036_ARulesChangeChangesTheSuitesFingerprint: a remote member's delivery rules are an input of the merge, so a new revision of
// them rebuilds the suite, and a member without rules leaves the fingerprint as it was (R-DEB-036, R-CUR-003).
func TestR_DEB_036_ARulesChangeChangesTheSuitesFingerprint(t *testing.T) {
	set := func(rev int64) *rules.Set {
		s, err := rules.Compile(rc.AllExceptBlocked, rev, []rules.Rule{{Kind: rc.KindVersion, Name: "hello", Version: "2.0", Effect: rc.Block}}, nil, rules.Canon{})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	vr := func(s *rules.Set) VirtualRepo {
		return VirtualRepo{Fingerprint: "v1", Members: []VirtualMember{{Key: "debian", Name: "debian", Class: "remote", Delivery: s}}}
	}
	plain := fingerprintOf(vr(nil), "stable", nil, nil, nil)
	if plain != fingerprintOf(VirtualRepo{Fingerprint: "v1"}, "stable", nil, nil, nil) {
		t.Error("a member without rules changes the fingerprint")
	}
	one, two := fingerprintOf(vr(set(1)), "stable", nil, nil, nil), fingerprintOf(vr(set(2)), "stable", nil, nil, nil)
	if one == plain || one == two {
		t.Errorf("fingerprints without rules, revision 1 and revision 2: %s %s %s, want three different ones", plain, one, two)
	}
}

// TestR_DEB_025_AHeldFileThatLeavesTheCacheChangesTheSuitesFingerprint: the files a remote member holds after its upstream dropped them are
// an input of the merge, so one that leaves the cache rebuilds the suite and drops its paragraph (Q-REPO-494).
func TestR_DEB_025_AHeldFileThatLeavesTheCacheChangesTheSuitesFingerprint(t *testing.T) {
	vr := VirtualRepo{Fingerprint: "v1", Members: []VirtualMember{{Key: "debian", Name: "debian", Class: "remote"}}}
	of := func(held ...rows.HeldFile) string {
		rec := memberRecord{Identity: "https://deb.upstream.test", Release: "r1", Held: held}
		return fingerprintOf(vr, "stable", map[string]memberRecord{"debian": rec}, nil, nil)
	}
	a := rows.HeldFile{Path: "pool/main/h/hello/hello_1.0_amd64.deb", SHA256: "aa"}
	b := rows.HeldFile{Path: "pool/main/h/hello/hello_1.1_amd64.deb", SHA256: "bb"}
	if none, both, one := of(), of(a, b), of(a); none == both || both == one || one == none {
		t.Errorf("fingerprints holding none, both and one file: %s %s %s, want three different ones", none, both, one)
	}
	if got := sortedHeld([]rows.HeldFile{b, a, b}); len(got) != 2 || got[0] != a || got[1] != b {
		t.Errorf("sortedHeld = %+v, want a then b once each", got)
	}
}

// namedIndexes are the published index files of local members, "<key>/<path>", gzipped; every member serves every name.
type namedIndexes map[string]string

func (f namedIndexes) Open(_ context.Context, repo items.RepoRef, path string) (io.ReadCloser, bool, error) {
	doc, ok := f[repo.Name.Key+"/"+path]
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = io.WriteString(zw, doc)
	_ = zw.Close()
	return io.NopCloser(&b), ok, nil
}

func (namedIndexes) Virtual(context.Context, int64) (VirtualRepo, bool, error) {
	return VirtualRepo{}, false, nil
}

func (namedIndexes) Allowed(context.Context, int64, string) (map[string]bool, error) {
	return map[string]bool{"os/team-deb-local": true, "os/team-deb-extra": true}, nil
}

func (namedIndexes) CatchUp(context.Context) error { return nil }

// readOrder records what a build reads of the repository model; its second catch-up ends the build.
type readOrder struct {
	namedIndexes
	steps []string
}

var errCaughtUpTwice = errors.New("the second catch-up")

func (r *readOrder) CatchUp(context.Context) error {
	r.steps = append(r.steps, "catch up")
	if len(r.steps) > 1 {
		return errCaughtUpTwice
	}
	return nil
}

func (r *readOrder) Virtual(context.Context, int64) (VirtualRepo, bool, error) {
	r.steps = append(r.steps, "repository and digest")
	return VirtualRepo{Ref: items.RepoRef{ID: 9, Class: "virtual"}}, true, nil
}

// TestR_DEB_026_ABuildReadsTheRepositoryBetweenTwoCatchUps: the replica has applied every change stored before the build read the
// repository, and every one stored before it read the claims' digest when it decides the first name. Unit tier, no data, microseconds.
func TestR_DEB_026_ABuildReadsTheRepositoryBetweenTwoCatchUps(t *testing.T) {
	order := &readOrder{}
	err := (&Indexer{Virtual: order}).Build(t.Context(), 9, indexjob.Args{})
	if want := []string{"catch up", "repository and digest", "catch up"}; !errors.Is(err, errCaughtUpTwice) || !slices.Equal(order.steps, want) {
		t.Errorf("the build read %q and ended with %v, want %q and %v", order.steps, err, want, errCaughtUpTwice)
	}
}

// TestR_EP_018_TheMergedIndexOfAVirtualRepositoryNamesNoMember: the Filename of every paragraph of a merged index is
// members/<tag>/<the member's Filename>, the tag formats.MemberTag of the member's row ID, and no byte of the index is a member's key
// (R-DEB-025). Milliseconds; two members with one package each.
func TestR_EP_018_TheMergedIndexOfAVirtualRepositoryNamesNoMember(t *testing.T) {
	const base = "main/binary-amd64/Packages"
	files, sm := namedIndexes{}, &suiteMerge{suite: "stable", allowed: map[string]map[string]bool{}, held: map[string][]rows.HeldFile{}}
	want := map[string]bool{}
	for i, key := range []string{"team-deb-local", "team-deb-extra"} {
		id, pool := int64(i+2), fmt.Sprintf("pool/p/pkg%d/pkg%d_1.0_amd64.deb", i, i)
		files[key+"/dists/stable/"+base+".gz"] = fmt.Sprintf("Package: pkg%d\nVersion: 1.0\nArchitecture: amd64\nFilename: %s\nSize: 1\nSHA256: %s\n", i, pool, strings.Repeat("a", 64))
		ref := items.RepoRef{ID: id, Name: qname.Repo{Project: "os", Key: key}}
		sm.parts = append(sm.parts, memberInput{
			m:     VirtualMember{ID: id, Key: key, Name: "os/" + key, Class: "local", Ref: ref},
			local: &rows.LocalSuite{Files: map[string]string{base + ".gz": ""}},
		})
		want["members/"+membertag.Of(id)+"/"+pool] = true
	}
	sm.x = &Indexer{Virtual: files, Local: files}
	out := &index.Plain{}
	seen := index.NewSeen(0)
	for _, part := range sm.parts {
		if err := sm.mergeMember(context.Background(), part, []string{base}, out, seen, nil); err != nil {
			t.Fatal(err)
		}
	}
	doc := string(out.Bytes())
	for _, line := range strings.Split(doc, "\n") {
		if f, ok := strings.CutPrefix(line, "Filename: "); ok && !want[f] {
			t.Errorf("Filename %q, want one of %v", f, want)
		} else if ok {
			delete(want, f)
		}
	}
	if len(want) != 0 || strings.Contains(doc, "team-deb") {
		t.Errorf("the index lacks %v, or names a member:\n%s", want, doc)
	}
}

// openedUpstream is a member's upstream whose artifact is a stream that counts what is read of each open of it.
type openedUpstream struct {
	pathUpstream
	reads []int
}

var _ discover.Opening = (*openedUpstream)(nil)

func (u *openedUpstream) Open(context.Context, string) (discover.StoredArtifact, bool, error) {
	return discover.StoredArtifact{Size: int64(len(u.body)), Open: func(context.Context) (io.ReadCloser, error) {
		u.reads = append(u.reads, 0)
		return io.NopCloser(&countedReads{r: bytes.NewReader(u.body), n: &u.reads[len(u.reads)-1]}), nil
	}}, true, nil
}

type countedReads struct {
	r io.Reader
	n *int
}

func (c *countedReads) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	*c.n += n
	return n, err
}

// TestR_DEB_025_AMembersIndexIsStreamedIntoTheMerge (Q-DEB-181): the index of a remote member is checked against its release's digest by a
// read of its own and then read as the merge asks for it; an index of another digest makes the member unavailable. Unit tier, microseconds;
// an index of 20 KiB.
func TestR_DEB_025_AMembersIndexIsStreamedIntoTheMerge(t *testing.T) {
	const base = "main/binary-amd64/Packages"
	body := bytes.Repeat([]byte("Package: hello\n"), 1_400)
	part := func(sum [32]byte) (*openedUpstream, memberInput) {
		up := &openedUpstream{pathUpstream: pathUpstream{body: body}}
		return up, memberInput{
			m: VirtualMember{Name: "os/debian"}, rel: rows.Release{ByHash: true}, dir: "dists/stable", up: up,
			refs: map[string]rows.IndexRef{base: {Path: base, File: base, SHA256: sum}},
		}
	}
	x := &Indexer{Remote: &RemoteJobs{}}
	up, in := part(sha256.Sum256(body))
	r, ok, err := x.openMemberIndex(t.Context(), in, "stable", base)
	if err != nil || !ok || len(up.reads) != 2 || up.reads[0] != len(body) || up.reads[1] != 0 {
		t.Fatalf("the index is open: %v %v, read %v of %d bytes", ok, err, up.reads, len(body))
	}
	got, err := io.ReadAll(r)
	if err = errors.Join(err, r.Close()); err != nil || !bytes.Equal(got, body) {
		t.Errorf("the merge reads %d of %d bytes: %v", len(got), len(body), err)
	}
	_, in = part([32]byte{1})
	var me *memberError
	if _, _, err := x.openMemberIndex(t.Context(), in, "stable", base); !errors.As(err, &me) || me.reason != ReasonMemberUnavailable {
		t.Errorf("an index of another digest: %v", err)
	}
}

// endingIndexes are the members' indexes of a merge that ends when the first package is decided.
type endingIndexes struct {
	namedIndexes
	end context.CancelFunc
}

func (f endingIndexes) Allowed(ctx context.Context, repoID int64, name string) (map[string]bool, error) {
	f.end()
	return f.namedIndexes.Allowed(ctx, repoID, name)
}

// TestR_ARCH_028_AMembersIndexIsReadAsLongAsTheMergeLasts: a merge that ended reads no member's index to its end.
func TestR_ARCH_028_AMembersIndexIsReadAsLongAsTheMergeLasts(t *testing.T) {
	const base = "main/binary-amd64/Packages"
	long := " " + strings.Repeat("x", 99) + "\n"
	files := namedIndexes{"team-deb-local/dists/stable/" + base + ".gz": string(packagesIndex(1, 0)) + "Package: p2\nDescription: d\n" + strings.Repeat(long, 4000) + "broken\n"}
	ref := items.RepoRef{ID: 2, Name: qname.Repo{Project: "os", Key: "team-deb-local"}}
	part := memberInput{
		m:     VirtualMember{ID: 2, Key: "team-deb-local", Name: "os/team-deb-local", Class: "local", Ref: ref},
		local: &rows.LocalSuite{Files: map[string]string{base + ".gz": ""}},
	}
	merge := func(ctx context.Context, virtual endingIndexes) error {
		sm := &suiteMerge{
			x: &Indexer{Virtual: virtual, Local: files}, suite: "stable", parts: []memberInput{part},
			allowed: map[string]map[string]bool{}, held: map[string][]rows.HeldFile{},
		}
		return sm.mergeMember(ctx, part, []string{base}, &index.Plain{}, index.NewSeen(0), nil)
	}
	if err := merge(t.Context(), endingIndexes{files, func() {}}); err == nil {
		t.Fatal("an index that does not read at its end was merged")
	}
	ctx, end := context.WithCancel(t.Context())
	defer end()
	if err := merge(ctx, endingIndexes{files, end}); !errors.Is(err, context.Canceled) {
		t.Fatalf("a merge that ended: %v", err)
	}
}

// rawIndexes are the published index files of local members, "<key>/<path>", as the store answers them: the bytes, then the error.
type rawIndexes struct {
	namedIndexes
	body []byte
	err  error
}

func (f rawIndexes) Open(context.Context, items.RepoRef, string) (io.ReadCloser, bool, error) {
	var r io.Reader = bytes.NewReader(f.body)
	if f.err != nil {
		r = io.MultiReader(r, iotest.ErrReader(f.err))
	}
	return io.NopCloser(r), true, nil
}

// TestR_DEB_026_AMembersIndexThatDoesNotReadIsTheReasonWithItsName: a member's index that does not open, read or merge fails the suite with
// member_invalid and the member's name; a store that does not answer, a claim that cannot be read and a build that ended are no fault of
// the member's file. Unit tier, milliseconds, bytes.
func TestR_DEB_026_AMembersIndexThatDoesNotReadIsTheReasonWithItsName(t *testing.T) {
	const base = "main/binary-amd64/Packages"
	zipped := func(doc string) []byte {
		var b bytes.Buffer
		zw := gzip.NewWriter(&b)
		_, _ = io.WriteString(zw, doc)
		_ = zw.Close()
		return b.Bytes()
	}
	whole := zipped(string(packagesIndex(3, 0)))
	down := errors.New("the store does not answer")
	ended, end := context.WithCancel(t.Context())
	end()
	const invalid = "member_invalid: os/team-deb-local"
	local := memberInput{
		m:     VirtualMember{ID: 2, Key: "team-deb-local", Name: "os/team-deb-local", Class: "local", Ref: items.RepoRef{ID: 2, Name: qname.Repo{Project: "os", Key: "team-deb-local"}}},
		local: &rows.LocalSuite{Files: map[string]string{base + ".gz": ""}},
	}
	remote := func(file string, body []byte) memberInput {
		return memberInput{
			m: VirtualMember{ID: 3, Key: "debian", Name: "upstream/debian", Class: "remote"}, rel: rows.Release{ByHash: true}, dir: "dists/stable",
			up:   &openedUpstream{pathUpstream: pathUpstream{body: body}},
			refs: map[string]rows.IndexRef{base: {Path: base, File: file, SHA256: sha256.Sum256(body)}},
		}
	}
	for _, c := range []struct {
		name   string
		ctx    context.Context
		part   memberInput
		files  rawIndexes
		keeps  error
		reason string
	}{
		{"whole", t.Context(), local, rawIndexes{body: whole}, nil, ""},
		{"cut short", t.Context(), local, rawIndexes{body: whole[:len(whole)-12]}, nil, invalid},
		{"no gzip stream", t.Context(), local, rawIndexes{body: []byte("Package: hello\n")}, nil, invalid},
		{"no paragraphs", t.Context(), local, rawIndexes{body: zipped("hello\n")}, nil, invalid},
		{"a remote's that does not decompress", t.Context(), remote(base+".gz", []byte("Package: hello\n")), rawIndexes{}, nil, "member_invalid: upstream/debian"},
		{"a remote's that is cut short", t.Context(), remote(base+".gz", whole[:len(whole)-12]), rawIndexes{}, nil, "member_invalid: upstream/debian"},
		{"a store that fails before the index", t.Context(), local, rawIndexes{err: down}, nil, "build_error"},
		{"a store that fails within the index", t.Context(), local, rawIndexes{body: whole[:len(whole)-12], err: down}, nil, "build_error"},
		{"a decision that cannot be read", t.Context(), local, rawIndexes{body: whole[:len(whole)-12]}, errors.New("the database does not answer"), "build_error"},
		{"a build that ended", ended, local, rawIndexes{body: whole}, nil, "interrupted"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sm := &suiteMerge{
				x: &Indexer{Virtual: c.files, Local: c.files, Remote: &RemoteJobs{}}, suite: "stable",
				allowed: map[string]map[string]bool{}, held: map[string][]rows.HeldFile{}, err: c.keeps,
			}
			err := sm.mergeMember(c.ctx, c.part, []string{base}, &index.Plain{}, index.NewSeen(0), nil)
			got := ""
			if err != nil {
				got = reasonOf(err)
			}
			if got != c.reason {
				t.Errorf("reason %q, want %q: %v", got, c.reason, err)
			}
		})
	}
}

// TestR_DEB_025_ARemoteMemberIsMergedIntoTheSuitesOfTheSettingsAlone: of the suites a virtual repository serves, those of its settings and
// those of its local members, a build asks a remote member for the first alone, and they are the directories the shadowing check asks it
// about (R-DEB-023), so no remote package is served in a suite the check does not cover. Unit tier, milliseconds: a replica that builds no
// remote members answers for each suite it is asked for with an error.
func TestR_DEB_025_ARemoteMemberIsMergedIntoTheSuitesOfTheSettingsAlone(t *testing.T) {
	remote, local := VirtualMember{ID: 1, Name: "debian", Class: "remote"}, VirtualMember{ID: 2, Name: "deb-local", Class: "local"}
	for _, c := range []struct {
		name, settings string
		local, want    []string
	}{
		{"no settings", ``, []string{"stable", "testing"}, nil},
		{"no suite named", `{"suites":[]}`, []string{"stable"}, nil},
		{"one of the local member's", `{"suites":["stable"]}`, []string{"stable", "testing"}, []string{"stable"}},
		{"one no local member has", `{"suites":["bookworm"]}`, []string{"stable"}, []string{"bookworm"}},
		{"two, no local package", `{"suites":["stable","testing"]}`, nil, []string{"stable", "testing"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			set := debformat.SettingsOf([]byte(c.settings))
			vr, in := VirtualRepo{Key: "apt", Suites: set.Suites, Members: []VirtualMember{local, remote}}, rows.VirtualInputs{Locals: map[int64][]rows.LocalSuite{}}
			for _, s := range c.local {
				in.Locals[local.ID] = append(in.Locals[local.ID], rows.LocalSuite{Suite: s, Generation: 1})
			}
			var merged, asked []string
			for _, suite := range servedSuites(vr, in) {
				part, _, _, err := (&Indexer{}).memberInput(context.Background(), vr, in, remote, suite, virtualInputs{})
				var me *memberError
				switch {
				case errors.As(err, &me) && me.reason == ReasonMemberUnavailable:
					merged = append(merged, "dists/"+suite)
				case err != nil || part != nil:
					t.Fatalf("%s: %+v %v", suite, part, err)
				}
			}
			for _, s := range c.want {
				asked = append(asked, "dists/"+s)
			}
			if checked := scopeDirs(rows.NameScope{Suites: set.Suites}); !slices.Equal(merged, asked) || !slices.Equal(checked, asked) {
				t.Errorf("merged into %v, checked in %v, want both %v", merged, checked, asked)
			}
		})
	}
}
