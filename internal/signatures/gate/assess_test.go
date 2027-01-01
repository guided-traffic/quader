package gate

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/signatures"
)

var (
	blobC = [32]byte{0xc}
	blobD = [32]byte{0xd}
	blobE = [32]byte{0xe}
	// filesOther is a second gated repository that holds the same bytes.
	filesOther = Repo{
		ID: 8, Name: qname.Repo{Project: "web", Key: "files-other"}, Class: "local", Format: "generic", ProjectID: "p1",
		Setting: Setting{OnlyVerified: true},
	}
)

// classifyByPath names an item by its path, as a format would: "*.asc" a signature file, "layer" no artifact, "platform" an artifact
// covered by blobD (an index), everything else an artifact.
func classifyByPath(_ context.Context, _ Repo, items []Item) ([]Subject, error) {
	out := make([]Subject, len(items))
	for i, it := range items {
		switch it.Path {
		case "tools/a.bin.asc":
			out[i] = Subject{Kind: KindSignatureFile}
		case "layer":
			out[i] = Subject{Kind: KindNone}
		case "platform":
			out[i] = Subject{Kind: KindArtifact, Covering: [][32]byte{blobD}}
		default:
			out[i] = Subject{Kind: KindArtifact}
		}
	}
	return out, nil
}

// TestR_SIG_070_AReleasePassesInItsRepositoryAlone: a release of the gate's repository passes an unsigned artifact at the download and in
// the API's judgement, whatever its signatures say (a blocked signer's too); the same bytes stay refused in another gated repository; a
// released index passes its platform manifest; a download whose signatures pass reads no release. Unit, milliseconds, rows built by the
// test.
func TestR_SIG_070_AReleasePassesInItsRepositoryAlone(t *testing.T) {
	st := &fakeStore{released: map[int64]map[[32]byte]bool{7: {blobA: true, blobD: true}}}
	g := newGate(st, &recorder{}, Options{Classify: classifyByPath})
	ctx := context.Background()
	decide := func(r Repo, path string, blob [32]byte) *Verdict {
		t.Helper()
		d := dl(r)
		d.Path, d.Blob = path, blob
		v, err := g.Decide(ctx, d)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := decide(filesInternal, "tools/a.bin", blobA); v.Outcome != Pass || !v.Released {
		t.Errorf("released in its repository: %+v", v)
	}
	if v := decide(filesOther, "tools/a.bin", blobA); v.Outcome != Refused || v.Reason != ReasonMissing {
		t.Errorf("the same bytes in another gated repository: %+v", v)
	}
	if v := decide(filesInternal, "platform", blobC); v.Outcome != Pass || !v.Released {
		t.Errorf("a platform manifest of a released index: %+v", v)
	}
	st.set(valid(blobA, TrustBlocked))
	if v := decide(filesInternal, "tools/a.bin", blobA); v.Outcome != Pass || !v.Released {
		t.Errorf("a released artifact of a blocked signer: %+v", v)
	}
	signed := valid(blobB, TrustInternal, 3)
	signed.ID = 42
	st.set(signed)
	st.released = nil
	if v := decide(filesInternal, "tools/b.bin", blobB); v.Outcome != Pass || v.Released || v.Signature != 42 {
		t.Errorf("a signed artifact: %+v", v)
	}
	got, err := g.Assess(ctx, Assessment{Repo: filesInternal, Items: []AssessItem{
		{Holder: filesInternal, Path: "tools/b.bin", Blob: blobB},
		{Holder: filesInternal, Path: "layer", Blob: blobC},
		{Holder: filesInternal, Path: "tools/c.bin", Blob: blobC},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !got[0].Artifact || got[0].Outcome != Pass || got[0].Signature != 42 || got[1].Artifact || got[2].Outcome != Refused {
		t.Errorf("Assess = %+v", got)
	}
}

// TestR_SIG_072_ThePreviewJudgesTheStoredItemsInBatches: four files read in batches of two, one signed by the release key (internal), one
// by the configuration's anchor, one unsigned and a signature file the verifier read: with any anchor two pass and one is missing,
// with only the release key's anchor chosen one passes, one is not_chosen and one is missing; the newest refused artifact comes first;
// a limit below the items answers complete false with lower counts; a virtual repository previews its members' items over their
// attachments, and for a caller who reads a member in part only the items it reads, each over the members it reads its path in; a local
// repository read in part counts only the items the caller reads, and one read not at all answers the empty preview;
// an item its holder keeps from the caller is not counted. Unit, milliseconds.
func TestR_SIG_072_ThePreviewJudgesTheStoredItemsInBatches(t *testing.T) {
	st := &fakeStore{
		files: map[[32]byte]FileState{blobD: FileRead},
		items: []StoredItem{
			{ID: 1, RepoID: 7, Path: "tools/a.bin", Blob: blobA},
			{ID: 4, RepoID: 7, Path: "tools/a.bin.asc", Blob: blobD},
			{ID: 2, RepoID: 7, Path: "tools/b.bin", Blob: blobB},
			{ID: 3, RepoID: 7, Path: "tools/c.bin", Blob: blobC},
		},
	}
	st.set(valid(blobA, TrustInternal, 3), valid(blobB, TrustInternal, 2))
	g := newGate(st, &recorder{}, Options{Classify: classifyByPath})
	ctx := context.Background()
	anyAnchor, err := g.Preview(ctx, PreviewRequest{Repo: filesInternal, Limit: 100, Batch: 2})
	if err != nil {
		t.Fatal(err)
	}
	if anyAnchor.Examined != 4 || anyAnchor.Artifacts != 3 || anyAnchor.Pass != 2 || anyAnchor.Refused[ReasonMissing] != 1 || !anyAnchor.Complete {
		t.Errorf("any anchor: %+v", anyAnchor)
	}
	chosen := filesInternal
	chosen.Setting.Anchors = []string{"installation/release-key"}
	only, err := g.Preview(ctx, PreviewRequest{Repo: chosen, Limit: 100, Batch: 2})
	if err != nil {
		t.Fatal(err)
	}
	if only.Pass != 1 || only.Refused[ReasonNotChosen] != 1 || only.Refused[ReasonMissing] != 1 {
		t.Errorf("only the release key: %+v", only)
	}
	if len(only.Examples) != 2 || only.Examples[0].Path != "tools/c.bin" || only.Examples[1].Reason != ReasonNotChosen {
		t.Errorf("examples: %+v", only.Examples)
	}
	cut, err := g.Preview(ctx, PreviewRequest{Repo: filesInternal, Limit: 2, Batch: 2})
	if err != nil {
		t.Fatal(err)
	}
	if cut.Complete || cut.Examined != 2 {
		t.Errorf("at the limit: %+v", cut)
	}
	// A virtual repository previews the items of the members it is given, and its gate reads their attachments.
	st.items = append(st.items, StoredItem{ID: 5, RepoID: 8, Path: "tools/e.bin", Blob: blobC})
	virtual := Repo{
		ID: 9, Name: qname.Repo{Project: "web", Key: "files-all"}, Class: "virtual", Format: "generic", ProjectID: "p1",
		Setting: Setting{OnlyVerified: true},
	}
	all, err := g.Preview(ctx, PreviewRequest{Repo: virtual, Members: []Repo{filesInternal, filesOther}, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	last := st.rowRepos[len(st.rowRepos)-1]
	if all.Examined != 5 || all.Refused[ReasonMissing] != 2 || len(last) != 2 || last[0] != 7 || last[1] != 8 || all.Examples[0].Holder.ID != 8 {
		t.Errorf("a virtual repository: %+v, rows read in %v", all, last)
	}
	// For a caller who reads b.bin and c.bin only in files-other (a path grant of files-internal), the two items of files-internal are left
	// out, and e.bin of files-other is judged over files-other alone, as the download's gate reads the members (Q-SIG-502).
	through := func(_ context.Context, path string) ([]Repo, error) {
		if path == "tools/a.bin" || path == "tools/a.bin.asc" {
			return []Repo{filesInternal, filesOther}, nil
		}
		return []Repo{filesOther}, nil
	}
	st.rowRepos = nil
	part, err := g.Preview(ctx, PreviewRequest{Repo: virtual, Members: []Repo{filesInternal, filesOther}, Limit: 100, Through: through})
	if err != nil {
		t.Fatal(err)
	}
	if part.Examined != 3 || part.Artifacts != 2 || part.Pass != 1 || part.Refused[ReasonMissing] != 1 || len(part.Examples) != 1 ||
		part.Examples[0].Path != "tools/e.bin" || len(st.rowRepos) != 2 || !slices.Equal(st.rowRepos[0], []int64{7, 8}) || !slices.Equal(st.rowRepos[1], []int64{8}) {
		t.Errorf("a virtual repository read in part: %+v, rows read in %v", part, st.rowRepos)
	}
	// An item its holder keeps from the caller is left out, and the other member's items are judged over both members still
	// (remote-curation.md Q-CUR-283).
	st.rowRepos = nil
	kept, err := g.Preview(ctx, PreviewRequest{
		Repo: virtual, Members: []Repo{filesInternal, filesOther}, Limit: 100,
		Through: func(context.Context, string) ([]Repo, error) { return []Repo{filesInternal, filesOther}, nil },
		Kept:    func(_ context.Context, holder int64, _ string) (bool, error) { return holder == 7, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if kept.Examined != 1 || len(kept.Examples) != 1 || kept.Examples[0].Path != "tools/e.bin" || len(st.rowRepos) != 1 || !slices.Equal(st.rowRepos[0], []int64{7, 8}) {
		t.Errorf("a virtual repository whose member keeps its items: %+v, rows read in %v", kept, st.rowRepos)
	}
	// A local repository read in part counts and names only the items whose path the caller reads in it, and one read not at all
	// answers the empty preview (Q-SIG-504).
	local := func(paths ...string) func(context.Context, string) ([]Repo, error) {
		return func(_ context.Context, path string) ([]Repo, error) {
			if slices.Contains(paths, path) {
				return []Repo{filesInternal}, nil
			}
			return nil, nil
		}
	}
	own, err := g.Preview(ctx, PreviewRequest{Repo: filesInternal, Limit: 100, Batch: 2, Through: local("tools/a.bin", "tools/a.bin.asc", "tools/b.bin")})
	if err != nil {
		t.Fatal(err)
	}
	if own.Examined != 3 || own.Artifacts != 2 || own.Pass != 2 || len(own.Examples) != 0 {
		t.Errorf("a local repository read in part: %+v", own)
	}
	none, err := g.Preview(ctx, PreviewRequest{Repo: filesInternal, Limit: 100, Through: local()})
	if err != nil {
		t.Fatal(err)
	}
	if none.Examined != 0 || none.Artifacts != 0 || len(none.Examples) != 0 || !none.Complete {
		t.Errorf("a local repository read not at all: %+v", none)
	}
}

// TestR_SIG_071_TheImpactCountsWhatStopsPassing: removing the release key's anchor makes the artifact it alone knows stop passing in both
// gated repositories that hold it; one also verified by another anchor is not counted, and one released in its repository is listed apart
// as released instead of counted (Q-SIG-424); a block of the key's fingerprint counts every artifact of the signer, the one another anchor
// knows too, asks for the key's spellings and lists both releases of the signer's artifacts, the one released while its signer was
// unknown too (H-1223); a change of material is an upper bound; switching project anchors off counts what only a project anchor knew; an
// unknown anchor counts nothing. The end of a timestamping authority counts what passes by a time it proved, as an upper bound: the new
// judgement may pass it again. Unit, milliseconds.
func TestR_SIG_071_TheImpactCountsWhatStopsPassing(t *testing.T) {
	alone, both, released := valid(blobA, TrustInternal, 3), valid(blobB, TrustInternal, 3, 2), valid(blobC, TrustInternal, 3)
	unknown := valid(blobE, TrustUntrusted)
	team := valid(blobD, TrustInternal, 4)
	team.KeyIDs = []string{"TEAMKEY"}
	st := &fakeStore{
		released: map[int64]map[[32]byte]bool{7: {blobC: true}, 8: {blobE: true}},
		candidates: []Candidate{
			{RepoID: 7, Subject: blobA},
			{RepoID: 7, Subject: blobB},
			{RepoID: 7, Subject: blobC},
			{RepoID: 8, Subject: blobA},
			{RepoID: 7, Subject: blobD},
			{RepoID: 8, Subject: blobE},
		},
	}
	st.set(alone, both, released, team, unknown)
	g := newGate(st, &recorder{}, Options{})
	ctx := context.Background()
	gated := []Gated{{Repo: filesInternal}, {Repo: filesOther}}
	count := func(ch Change) Impact {
		t.Helper()
		imp, err := g.Impact(ctx, ch, gated, 100)
		if err != nil {
			t.Fatal(err)
		}
		return imp
	}
	isReleased := func(imp Impact, want ...Released) {
		t.Helper()
		if imp.ReleasedCount != len(want) || len(imp.Released) != len(want) {
			t.Fatalf("released: %+v, want %+v", imp.Released, want)
		}
		for i, w := range want {
			if imp.Released[i] != w {
				t.Errorf("released[%d]: %+v, want %+v", i, imp.Released[i], w)
			}
		}
	}
	remove := count(Change{Anchor: 3, AnchorChange: AnchorRemove})
	if remove.Artifacts != 2 || remove.Repositories != 2 || remove.Upper || !remove.Complete {
		t.Errorf("remove the release key: %+v", remove)
	}
	isReleased(remove, Released{RepoID: 7, Name: filesInternal.Name, Subject: blobC})
	block := count(Change{Block: &Block{Kind: signatures.BlockFingerprint, Value: "abcdef0123456789"}})
	if block.Artifacts != 3 {
		t.Errorf("block the key: %+v", block)
	}
	isReleased(block, Released{RepoID: 7, Name: filesInternal.Name, Subject: blobC}, Released{RepoID: 8, Name: filesOther.Name, Subject: blobE})
	if q := st.impactQueries[len(st.impactQueries)-1]; len(q.KeyIDs) != 2 {
		t.Errorf("the key's spellings: %v", q.KeyIDs)
	}
	if imp := count(Change{Anchor: 3, AnchorChange: AnchorNarrow}); !imp.Upper || imp.Artifacts != 2 {
		t.Errorf("narrow the release key: %+v", imp)
	}
	if imp := count(Change{ProjectAnchorsOff: true}); imp.Artifacts != 1 || imp.ByRepository[0].Name != filesInternal.Name {
		t.Errorf("project anchors off: %+v", imp)
	}
	if imp := count(Change{Anchor: 99, AnchorChange: AnchorRemove}); imp.Artifacts != 0 {
		t.Errorf("an unknown anchor: %+v", imp)
	}
	if imp, _ := g.Impact(ctx, Change{Anchor: 3, AnchorChange: AnchorRemove}, gated, 2); imp.Complete {
		t.Errorf("beyond the limit: %+v", imp)
	}
	stamped := valid(blobA, TrustInternal, 2)
	stamped.TrustTimeAnchors = []int64{3}
	st.set(stamped, both)
	for _, change := range []string{AnchorRemove, AnchorDisable, AnchorNarrow} {
		if imp := count(Change{Anchor: 3, AnchorChange: change}); !imp.Upper || imp.Artifacts != 2 || imp.Repositories != 2 {
			t.Errorf("%s the authority of a time: %+v", change, imp)
		}
	}
	if imp := count(Change{Anchor: 2, AnchorChange: AnchorRemove}); imp.Upper || imp.Artifacts != 2 {
		t.Errorf("remove the anchor that knows the signer: %+v", imp)
	}
}

// TestR_SIG_064_AWriterReadsToSignAndTheAnswersNameTheArtifactAsItsClient: where the serve point says the caller may write (OCI, whose
// signing tools read the manifest first), a download the gate would refuse or hold passes, and the right is asked only then, never on the
// pass path; a caller without the right is refused (Q-SIG-211). The answers name the artifact in its client's words, else its path, and say
// what is missing: a signature of its publisher or its build (Q-SIG-212, Q-SIG-213). Unit, milliseconds.
func TestR_SIG_064_AWriterReadsToSignAndTheAnswersNameTheArtifactAsItsClient(t *testing.T) {
	st := &fakeStore{}
	g := newGate(st, &recorder{}, Options{})
	ctx := context.Background()
	asked := 0
	may := func(answer bool) func(context.Context) (bool, error) {
		return func(context.Context) (bool, error) { asked++; return answer, nil }
	}
	d := dl(filesInternal)
	d.Path, d.Name, d.MayWrite = "unsigned/_tags/1.0", "unsigned:1.0", may(true)
	v, err := g.Decide(ctx, d)
	if err != nil || v.Outcome != Pass || !v.Writer || asked != 1 {
		t.Fatalf("a writer's read: %+v %v, asked %d", v, err, asked)
	}
	d.MayWrite = may(false)
	err = g.Check(ctx, d)
	if e := problem(t, err); !strings.Contains(e.Detail, "Quader refused unsigned:1.0 of web/files-internal: it has no signature of its publisher or its build") {
		t.Fatalf("a reader's refusal: %q", e.Detail)
	}
	signed := valid(fileBlob, TrustInternal, 3)
	st.set(signed)
	asked = 0
	d.Blob, d.MayWrite = fileBlob, may(true)
	if v, err := g.Decide(ctx, d); err != nil || v.Outcome != Pass || v.Writer || asked != 0 {
		t.Fatalf("a signed artifact asked the right: %+v %v, asked %d", v, err, asked)
	}
	if got := PendingText(nameOf(Download{Path: "a/b.bin"})); got != "Quader is checking the signatures of a/b.bin. Try again in a minute." {
		t.Errorf("the path when no name is known: %q", got)
	}
}
