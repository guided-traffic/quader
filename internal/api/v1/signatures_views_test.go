package v1

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures"
)

// Unit tests of the reads of what an artifact carries (R-SIG-034, R-SIG-004, Q-SIG-26): the version's answer per repository, a
// virtual repository naming its members, the scope of the trust rows, the member signatures and the origin.

func sigTopology() view.Topology {
	r := sigRepos()
	return view.NewTopology([]repository.Repository{r.repos["npm-local"], r.repos["npmjs"], r.repos["npm-all"]})
}

// sigFixture is a version ui@1.0.0 held by web/npm-local and upstream/npmjs (the same tarball), shown through web/npm-all; the
// tarball carries a provenance bundle attached in npm-local, a publisher signature attached in npmjs, an attestation and the
// registry signature of npmjs.
func sigFixture() (*fakeSigStore, sigVersion, [32]byte) {
	tgz := [32]byte{0xaa}
	st := newFakeSigStore()
	internal := &signatures.Trust{State: signatures.TrustInternal, Anchors: []signatures.AnchorRef{{ID: 4, Title: "Team key", Scope: "project"}}, ComputedAt: sigT0()}
	public := &signatures.Trust{State: signatures.TrustPublic, Anchors: []signatures.AnchorRef{{ID: 1, Title: "Public Sigstore", Scope: "shipped"}}, ComputedAt: sigT0(), Stale: true}
	att := sigViewFor(3, tgz, signatures.RoleAttestation, signatures.StateValid, nil, 1)
	att.Signature.PredicateType = "https://spdx.dev/Document"
	reg := sigViewFor(4, [32]byte{0xbb}, signatures.RoleRegistry, signatures.StateValid, nil, 2)
	reg.Signature.SubjectName = "ui@1.0.0"
	st.views = []signatures.View{
		sigViewFor(1, tgz, signatures.RoleProvenance, signatures.StateValid, internal, 1),
		sigViewFor(2, tgz, signatures.RolePublisher, signatures.StateValid, public, 2),
		att, reg,
	}
	in := sigVersion{
		detail: view.VersionDetail{
			PackageID: view.ID("npm", "ui"), Format: "npm", Name: "ui", Version: "1.0.0", Repo: qname.Repo{Project: "web", Key: "npm-local"},
			Repositories: []view.RepositoryEntry{
				{Repo: qname.Repo{Project: "web", Key: "npm-local"}, Class: "local"},
				{Repo: qname.Repo{Project: "upstream", Key: "npmjs"}, Class: "remote"},
				{Repo: qname.Repo{Project: "web", Key: "npm-all"}, Class: "virtual"},
			},
			Files: []view.File{{Path: "ui/-/ui-1.0.0.tgz", SHA256: hex.EncodeToString(tgz[:]), Repo: qname.Repo{Project: "web", Key: "npm-local"}}},
		},
		topo: sigTopology(),
	}
	return st, in, tgz
}

func TestR_SIG_034_VersionSignatures(t *testing.T) {
	sv := func(st *fakeSigStore) SignatureServices {
		return SignatureServices{Store: st, Enabled: true, Repos: sigRepos()}
	}
	t.Run("R-SIG-034 each repository that holds the version answers its own attachments, judged in its project's scope", func(t *testing.T) {
		st, in, _ := sigFixture()
		out, err := (&Server{}).versionSignatureReport(context.Background(), sv(st), in, nil, sigReads{})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Repositories) != 3 {
			t.Fatalf("%+v", out)
		}
		local, remote, virtual := out.Repositories[0], out.Repositories[1], out.Repositories[2]
		if local.Repository != "web/npm-local" || local.State != "verified_internal" || local.Stale || len(local.Signatures) != 1 || len(local.Attestations) != 1 {
			t.Fatalf("local %+v", local)
		}
		if local.Attestations[0].Type != "https://spdx.dev/Document" || local.Signatures[0].Path == nil || *local.Signatures[0].Path != "ui/-/ui-1.0.0.tgz" {
			t.Fatalf("local %+v", local.Attestations[0])
		}
		if remote.State != "verified_public" || !remote.Stale || len(remote.Signatures) != 2 || remote.Signatures[1].Role != "registry" {
			t.Fatalf("remote %+v", remote)
		}
		if q := st.viewQueries[0]; q.ProjectID != "p-web" || len(q.RepoIDs) != 1 || q.RepoIDs[0] != 1 || len(q.SubjectNames) != 1 || q.SubjectNames[0] != "ui@1.0.0" {
			t.Fatalf("local query %+v", q)
		}
		if q := st.viewQueries[1]; q.ProjectID != "" || q.RepoIDs[0] != 2 {
			t.Fatalf("a repository of upstream addressed directly is judged in the installation's scope: %+v", q)
		}
		if virtual.Class != "virtual" || len(virtual.Members) != 2 || virtual.Members[0] != "web/npm-local" || virtual.Members[1] != "upstream/npmjs" {
			t.Fatalf("virtual %+v", virtual)
		}
		if q := st.viewQueries[2]; q.ProjectID != "p-web" || len(q.RepoIDs) != 2 {
			t.Fatalf("through a virtual repository its project's scope judges every member's content (Q-SIG-26): %+v", q)
		}
		named := map[string]string{}
		for _, e := range virtual.Signatures {
			named[string(e.Role)] = e.Repository
		}
		if named["provenance"] != "web/npm-local" || named["publisher"] != "upstream/npmjs" || virtual.State != "verified_internal" {
			t.Fatalf("each signature names the member that holds it: %v %+v", named, virtual)
		}
	})
	t.Run("R-SIG-034 repository= answers only that repository, 404 for one that does not hold the version", func(t *testing.T) {
		st, in, _ := sigFixture()
		only := qname.Repo{Project: "web", Key: "npm-all"}
		out, err := (&Server{}).versionSignatureReport(context.Background(), sv(st), in, &only, sigReads{})
		if err != nil || len(out.Repositories) != 1 || out.Repositories[0].Repository != "web/npm-all" {
			t.Fatalf("%v %+v", err, out)
		}
		other := qname.Repo{Project: "api", Key: "npm-local"}
		if _, err := (&Server{}).versionSignatureReport(context.Background(), sv(st), in, &other, sigReads{}); err == nil {
			t.Fatal("a repository that does not hold the version was answered")
		}
	})
	t.Run("R-SIG-004 a holder whose file has other bytes is asked for its own subject, and its origin is its item's", func(t *testing.T) {
		st, in, tgz := sigFixture()
		other := [32]byte{0xcc}
		st.origins[71] = signatures.StoredOrigin{
			PrincipalKind: "ci", PrincipalName: "web-release", UploadedAt: sigT0(),
			CI: json.RawMessage(`{"issuer":"gitlab","repository_path":"web/ui","run_id":8812,"ref":"main","ref_protected":"true","user_email":"x@example.com"}`),
		}
		lookup := func(_ context.Context, repo qname.Repo, path string) (items.Item, bool, error) {
			if repo.Key == "npmjs" {
				return items.Item{ID: 72, Kind: items.KindFile, Digest: other, Path: path, UpstreamURL: "https://registry.npmjs.org/ui/-/ui-1.0.0.tgz", CreatedAt: sigT0()}, true, nil
			}
			return items.Item{ID: 71, Kind: items.KindFile, Digest: tgz, Path: path}, true, nil
		}
		out, err := (&Server{}).versionSignatureReport(internalContext(), sv(st), in, nil, sigReads{item: lookup})
		if err != nil {
			t.Fatal(err)
		}
		if q := st.viewQueries[1]; len(q.Subjects) != 1 || q.Subjects[0] != other {
			t.Fatalf("%+v", q)
		}
		if out.Repositories[1].State != "none" || out.Repositories[1].Origin == nil || out.Repositories[1].Origin.Kind != "fetched" {
			t.Fatalf("%+v", out.Repositories[1])
		}
		o := out.Repositories[0].Origin
		if o == nil || o.Kind != "uploaded" || *o.PrincipalKind != "ci" || o.Ci == nil || *o.Ci.RepositoryPath != "web/ui" || *o.Ci.RunId != "8812" ||
			o.Ci.RefProtected == nil || !*o.Ci.RefProtected {
			t.Fatalf("%+v %+v", o, o.Ci)
		}
		b, _ := json.Marshal(o)
		if strings.Contains(string(b), "x@example.com") {
			t.Fatalf("an e-mail address left the snapshot: %s", b)
		}
	})
	t.Run("R-SIG-024 an OCI tag asks for its manifest and each platform's manifest", func(t *testing.T) {
		st := newFakeSigStore()
		idx, amd := [32]byte{1}, [32]byte{2}
		in := sigVersion{
			detail: view.VersionDetail{
				Format: "oci", Name: "app", Version: "1.0",
				Repositories: []view.RepositoryEntry{{Repo: qname.Repo{Project: "web", Key: "npm-local"}, Class: "local"}},
				Metadata:     map[string]any{"digest": "sha256:" + hex.EncodeToString(idx[:]), "platforms": []map[string]any{{"platform": "linux/amd64", "digest": "sha256:" + hex.EncodeToString(amd[:])}}},
			},
			topo: sigTopology(),
		}
		st.views = []signatures.View{sigViewFor(1, amd, signatures.RolePublisher, signatures.StateInvalid, nil, 1)}
		out, err := (&Server{}).versionSignatureReport(context.Background(), sv(st), in, nil, sigReads{})
		if err != nil {
			t.Fatal(err)
		}
		e := out.Repositories[0]
		if e.State != "invalid" || len(e.Signatures) != 1 || e.Signatures[0].Platform == nil || *e.Signatures[0].Platform != "linux/amd64" || len(st.viewQueries[0].Subjects) != 2 {
			t.Fatalf("%+v %+v", e, st.viewQueries)
		}
	})
	t.Run("R-SIG-055 Quader's own registry signature is issued, names its identity and never decides the badge", func(t *testing.T) {
		st, in, _ := sigFixture()
		own := sigViewFor(9, [32]byte{0xdd}, signatures.RoleRegistry, signatures.StateValid, nil, 1)
		own.Signature.SubjectName, own.Signature.KeyIDs, own.Signature.Signer = "ui@1.0.0", []string{"SHA256:quader"}, nil
		own.Scheme, own.Attachments[0].Source = signatures.SchemeNPMRegistry, "issued"
		own.IssuedBy = &signatures.IssuedBy{Identity: 3, Subject: "CN=Quader signing", Fingerprint: strings.Repeat("ab", 32), State: "current"}
		st.views = append(st.views, own)
		out, err := (&Server{}).versionSignatureReport(context.Background(), sv(st), in, nil, sigReads{})
		if err != nil {
			t.Fatal(err)
		}
		local := out.Repositories[0]
		var e *gen.SignatureEntry
		for i := range local.Signatures {
			if local.Signatures[i].Id == 9 {
				e = &local.Signatures[i]
			}
		}
		if e == nil || e.IssuedBy == nil || e.IssuedBy.Identity != 3 || e.IssuedBy.State != "current" || e.Source != "issued" ||
			e.KeyId == nil || *e.KeyId != "SHA256:quader" || e.Trust != nil {
			t.Fatalf("%+v", e)
		}
		if local.State != "verified_internal" {
			t.Fatalf("Quader's signature changed the badge: %s", local.State)
		}
		for _, x := range local.Signatures {
			if x.Id != 9 && x.IssuedBy != nil {
				t.Errorf("a signature Quader did not make names an identity: %+v", x)
			}
		}
	})
	t.Run("R-SIG-024 a remote holds its tag as a document: its entry asks for the manifest the document names", func(t *testing.T) {
		// The measurement's defect 4 (Q-SIG-219): the version was read from web/npm-local, whose tag is a file; upstream/npmjs is a
		// remote, whose tag is a document (R-OCI-036) and no file, and showed no signature while its manifest's file view showed them.
		idx, amd, moved := [32]byte{1}, [32]byte{2}, [32]byte{3}
		version := func() sigVersion {
			return sigVersion{
				detail: view.VersionDetail{
					Format: "oci", Name: "app", Version: "1.0", Repo: qname.Repo{Project: "web", Key: "npm-local"},
					Repositories: []view.RepositoryEntry{
						{Repo: qname.Repo{Project: "web", Key: "npm-local"}, Class: "local"},
						{Repo: qname.Repo{Project: "upstream", Key: "npmjs"}, Class: "remote"},
						{Repo: qname.Repo{Project: "web", Key: "npm-all"}, Class: "virtual"},
					},
					Files:    []view.File{{Path: "app/_tags/1.0", SHA256: hex.EncodeToString(idx[:])}},
					Metadata: map[string]any{"digest": "sha256:" + hex.EncodeToString(idx[:]), "platforms": []map[string]any{{"platform": "linux/amd64", "digest": "sha256:" + hex.EncodeToString(amd[:])}}},
				},
				name: "app", topo: sigTopology(),
			}
		}
		lookup := func(_ context.Context, repo qname.Repo, path string) (items.Item, bool, error) {
			if repo.Key == "npmjs" {
				return items.Item{}, false, nil // a remote's tag is a document, not an item
			}
			return items.Item{ID: 81, Kind: items.KindFile, Digest: idx, Path: path}, true, nil
		}
		t.Run("the same manifest as the local tag", func(t *testing.T) {
			st := newFakeSigStore()
			st.versionBlobs = []signatures.VersionBlob{{Version: "1.0", RepoID: 2, Blob: idx, Document: true}}
			st.views = []signatures.View{sigViewFor(1, idx, signatures.RolePublisher, signatures.StateValid, nil, 2)}
			out, err := (&Server{}).versionSignatureReport(context.Background(), sv(st), version(), nil, sigReads{item: lookup})
			if err != nil {
				t.Fatal(err)
			}
			remote, virtual := out.Repositories[1], out.Repositories[2]
			if remote.Repository != "upstream/npmjs" || remote.State != "untrusted" || len(remote.Signatures) != 1 || len(st.viewQueries) != 3 ||
				len(st.viewQueries[1].Subjects) != 2 || st.viewQueries[1].RepoIDs[0] != 2 {
				t.Fatalf("remote %+v, queries %+v", remote, st.viewQueries)
			}
			if virtual.State != "untrusted" || len(virtual.Signatures) != 1 || virtual.Signatures[0].Repository != "upstream/npmjs" {
				t.Fatalf("a virtual repository shows its remote member's signatures: %+v", virtual)
			}
			if st.versionBlobCalls != 1 {
				t.Fatalf("%d reads of the holders' documents, want one for the version", st.versionBlobCalls)
			}
		})
		t.Run("a remote's tag that names another manifest asks for that one", func(t *testing.T) {
			st := newFakeSigStore()
			st.versionBlobs = []signatures.VersionBlob{{Version: "1.0", RepoID: 2, Blob: moved, Document: true}}
			if _, err := (&Server{}).versionSignatureReport(context.Background(), sv(st), version(), nil, sigReads{item: lookup}); err != nil {
				t.Fatal(err)
			}
			if q := st.viewQueries[1]; len(q.Subjects) != 1 || q.Subjects[0] != moved {
				t.Fatalf("the remote asks for %v, want only the manifest its own tag names", q.Subjects)
			}
		})
	})
	t.Run("R-SIG-034 a signature's texts are returned as they were read, without markup or escaping", func(t *testing.T) {
		st, in, _ := sigFixture()
		out, _ := (&Server{}).versionSignatureReport(context.Background(), sv(st), in, nil, sigReads{})
		e := out.Repositories[0].Signatures[0]
		if e.Signer == nil || *e.Signer != "CN=<b>Release</b>" || e.Ci == nil || len(e.Log) != 1 || e.TimeProof == nil || e.Original == "" || e.Trust == nil || e.Trust.Anchors[0].Title != "Team key" {
			t.Fatalf("%+v", e)
		}
	})
}

// TestR_SIG_027_AVirtualEntryReadsEveryMemberTheCallerReadsTheVersionThrough (Q-SIG-500): an image only the remote upstream/npmjs holds,
// as its tag's document, and a signature of its manifest that web/npm-local holds without the image, as `cosign sign` through web/npm-all
// leaves it. The virtual repository's entry asks the files service about its members that do not hold the version, at the version's
// paths, and reads the attachments of those the caller reads them through; the members it names stay the holders. Without the question
// (no files service) the entry reads the holders alone. Unit, milliseconds, no document.
func TestR_SIG_027_AVirtualEntryReadsEveryMemberTheCallerReadsTheVersionThrough(t *testing.T) {
	idx := [32]byte{1}
	manifest := "app/_manifests/sha256:" + hex.EncodeToString(idx[:])
	version := sigVersion{
		detail: view.VersionDetail{
			Format: "oci", Name: "app", Version: "1.0", Repo: qname.Repo{Project: "upstream", Key: "npmjs"},
			Repositories: []view.RepositoryEntry{
				{Repo: qname.Repo{Project: "upstream", Key: "npmjs"}, Class: "remote"},
				{Repo: qname.Repo{Project: "web", Key: "npm-all"}, Class: "virtual"},
			},
			Metadata: map[string]any{"digest": "sha256:" + hex.EncodeToString(idx[:])},
		},
		name: "app", topo: sigTopology(),
	}
	lookup := func(context.Context, qname.Repo, string) (items.Item, bool, error) { return items.Item{}, false, nil }
	type asked struct {
		virtual string
		members []string
		paths   []string
	}
	run := func(t *testing.T, reads bool, question bool) (gen.SignatureRepositoryReport, []asked) {
		t.Helper()
		st := newFakeSigStore()
		st.versionBlobs = []signatures.VersionBlob{{Version: "1.0", RepoID: 2, Blob: idx, Document: true}}
		trusted := &signatures.Trust{State: signatures.TrustInternal, ComputedAt: sigT0()}
		st.views = []signatures.View{sigViewFor(1, idx, signatures.RolePublisher, signatures.StateValid, trusted, 1)}
		var got []asked
		rd := sigReads{item: lookup}
		if question {
			rd.members = func(_ context.Context, v repository.Repository, members []repository.Repository, paths []string) ([]int64, error) {
				a := asked{virtual: v.Name.String(), paths: paths}
				var out []int64
				for _, m := range members {
					a.members = append(a.members, m.Name.String())
					if reads {
						out = append(out, m.NumericID())
					}
				}
				got = append(got, a)
				return out, nil
			}
		}
		out, err := (&Server{}).versionSignatureReport(context.Background(), SignatureServices{Store: st, Enabled: true, Repos: sigRepos()}, version, nil, rd)
		if err != nil || len(out.Repositories) != 2 {
			t.Fatalf("%v %+v", err, out)
		}
		return out.Repositories[1], got
	}
	t.Run("a caller who reads the member through the virtual repository sees its signature", func(t *testing.T) {
		v, got := run(t, true, true)
		if len(got) != 1 || got[0].virtual != "web/npm-all" || len(got[0].members) != 1 || got[0].members[0] != "web/npm-local" ||
			len(got[0].paths) != 1 || got[0].paths[0] != manifest {
			t.Fatalf("the files service was asked %+v, want web/npm-local through web/npm-all at %s", got, manifest)
		}
		if len(v.Members) != 1 || v.Members[0] != "upstream/npmjs" || len(v.Signatures) != 1 || v.Signatures[0].Repository != "web/npm-local" ||
			v.State != "verified_internal" {
			t.Fatalf("the entry: %+v", v)
		}
	})
	t.Run("a caller who does not read it sees none", func(t *testing.T) {
		if v, _ := run(t, false, true); len(v.Signatures) != 0 || v.State != "none" {
			t.Fatalf("the entry: %+v", v)
		}
	})
	t.Run("without the question the entry reads the holders alone", func(t *testing.T) {
		if v, _ := run(t, true, false); len(v.Signatures) != 0 || v.State != "none" {
			t.Fatalf("the entry: %+v", v)
		}
	})
}

// internalContext is the context of a signed-in internal user's request at the main installation's own door.
func internalContext() context.Context {
	return httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{Kind: httpcaller.KindUser, ID: "u-1", Name: "alice"})
}

func TestR_SIG_034_TheMemberSignatures(t *testing.T) {
	st, in, tgz := sigFixture()
	on := &Server{o: Options{Signatures: SignatureServices{Store: st, Enabled: true, Repos: sigRepos()}}}
	local := qname.Repo{Project: "web", Key: "npm-local"}
	t.Run("R-SIG-034 a stored file carries the badge of its attachments in its repository", func(t *testing.T) {
		m, err := on.signatureMember(context.Background(), local, items.Item{Kind: items.KindFile, Digest: tgz})
		if err != nil || m == nil || m.State != "verified_internal" || m.Stale {
			t.Fatalf("%v %+v", err, m)
		}
	})
	t.Run("R-SIG-034 a folder carries no member, nor any file while signatures are off or the store is missing", func(t *testing.T) {
		if m, _ := on.signatureMember(context.Background(), local, items.Item{Kind: items.KindFolder}); m != nil {
			t.Fatalf("%+v", m)
		}
		off := &Server{o: Options{Signatures: SignatureServices{Store: st, Enabled: false, Repos: sigRepos()}}}
		if m, _ := off.signatureMember(context.Background(), local, items.Item{Kind: items.KindFile, Digest: tgz}); m != nil {
			t.Fatalf("%+v", m)
		}
		none := &Server{}
		if m, _ := none.signatureMember(context.Background(), local, items.Item{Kind: items.KindFile, Digest: tgz}); m != nil {
			t.Fatalf("%+v", m)
		}
	})
	t.Run("R-SIG-034 a version and each of its files carry the badge, read in one call", func(t *testing.T) {
		before := len(st.viewQueries)
		out := versionOf(oneBase("https://quader.example.com"), in.detail)
		if err := on.addSignatureStatus(context.Background(), in.detail, &out); err != nil {
			t.Fatal(err)
		}
		if out.Signatures == nil || out.Signatures.State != "verified_internal" || out.Files[0].Signatures == nil || out.Files[0].Signatures.State != "verified_internal" {
			t.Fatalf("%+v %+v", out.Signatures, out.Files)
		}
		if len(st.viewQueries) != before+1 {
			t.Fatalf("%d calls", len(st.viewQueries)-before)
		}
		b, _ := json.Marshal(out)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		if s, ok := m["signatures"].(map[string]any); !ok || s["state"] != "verified_internal" || s["stale"] != false {
			t.Fatalf("%s", b)
		}
	})
	t.Run("R-SIG-034 the file's answer reads the file's subject and the registry signature of its npm version", func(t *testing.T) {
		out, err := on.fileSignatureReport(internalContext(), on.o.Signatures, local, items.Item{ID: 71, Repository: local, Kind: items.KindFile, Digest: tgz, Path: "ui/-/ui-1.0.0.tgz", CreatedBy: "user:alice", CreatedAt: sigT0()})
		if err != nil {
			t.Fatal(err)
		}
		if out.State != "verified_internal" || out.Sha256 != hex.EncodeToString(tgz[:]) || len(out.Signatures) != 1 || len(out.Attestations) != 1 {
			t.Fatalf("%+v", out)
		}
		if o := out.Origin; o == nil || o.Kind != "uploaded" || *o.PrincipalKind != "user" || *o.PrincipalName != "alice" || o.Ci != nil {
			t.Fatalf("%+v", o)
		}
	})
}

// TestR_SIG_034_EveryAnswerWithTheBadgesStateSaysWhyItIsUntrusted: a stored file's member, a version's and its file's, a row of the
// version list, the two reports and a covering document carry untrustedReason beside untrusted and leave it out beside any other state
// (Q-SIG-8370). The rule itself is internal/signatures' table. Unit, milliseconds.
func TestR_SIG_034_EveryAnswerWithTheBadgesStateSaysWhyItIsUntrusted(t *testing.T) {
	for trust, want := range map[string]string{
		signatures.TrustUntrusted: `"signer_unknown"`, signatures.TrustBlocked: `"signer_blocked"`, signatures.TrustExpired: `"expired"`, signatures.TrustPublic: "",
	} {
		st, in, tgz := sigFixture()
		st.views = []signatures.View{sigViewFor(1, tgz, signatures.RolePublisher, signatures.StateValid, &signatures.Trust{State: trust, ComputedAt: sigT0()}, 1)}
		st.versionBlobs = []signatures.VersionBlob{{Version: "1.0.0", RepoID: 1, Blob: tgz}}
		sv := SignatureServices{Store: st, Enabled: true, Repos: sigRepos(), Coverage: func(context.Context, int64, qname.Repo, string, string, string, [32]byte) ([]SignatureCoveringDocument, error) {
			return []SignatureCoveringDocument{{Path: "dists/bookworm/InRelease", SHA256: tgz, Name: "bookworm"}}, nil
		}}
		s, ctx := &Server{o: Options{Signatures: sv}}, context.Background()
		local := qname.Repo{Project: "web", Key: "npm-local"}
		file := items.Item{ID: 71, Repository: local, Kind: items.KindFile, Digest: tgz, Path: "ui/-/ui-1.0.0.tgz", CreatedAt: sigT0()}

		member, err := s.signatureMember(ctx, local, file)
		version := versionOf(oneBase("https://quader.example.com"), in.detail)
		rows, err2 := s.versionListSignatures(ctx, "ui", []view.VersionSummary{{Version: "1.0.0", Repositories: []qname.Repo{local}}})
		report, err3 := s.versionSignatureReport(ctx, sv, in, &local, sigReads{})
		fileReport, err4 := s.fileSignatureReport(ctx, sv, local, file)
		if err := errors.Join(err, s.addSignatureStatus(ctx, in.detail, &version), err2, err3, err4); err != nil {
			t.Fatal(err)
		}
		if len(report.Repositories) != 1 || len(report.Repositories[0].Covering) != 1 || len(fileReport.Covering) != 1 {
			t.Fatalf("the fixture: %+v", report)
		}
		for name, v := range map[string]any{
			"the file's member": member, "the version": version.Signatures, "the version's file": version.Files[0].Signatures, "the version list": rows["1.0.0"],
			"the version's report": report.Repositories[0], "its covering document": report.Repositories[0].Covering[0], "the file's report": fileReport,
		} {
			var got struct {
				State           string
				UntrustedReason json.RawMessage
			}
			b, _ := json.Marshal(v)
			if err := json.Unmarshal(b, &got); err != nil || (got.State == signatures.BadgeUntrusted) != (want != "") || string(got.UntrustedReason) != want {
				t.Errorf("%s, trust %s: state %s, reason %s, want %s", name, trust, got.State, got.UntrustedReason, want)
			}
		}
	}
}

// TestR_SIG_080_AnEntryShowsThePublisherStatementItsCheckHeldItTo: the signer's statement is the entry's publisher as the format keeps
// it; a signature without one has none. Unit, milliseconds.
func TestR_SIG_080_AnEntryShowsThePublisherStatementItsCheckHeldItTo(t *testing.T) {
	const identity = "https://github.com/acme/tools/.github/workflows/release.yml@refs/heads/main"
	v := sigViewFor(1, [32]byte{0xaa}, signatures.RolePublisher, signatures.StateValid, nil, 1)
	v.Scheme = signatures.SchemePEP740
	v.Signature.Signer = mustJSON(signatures.Signer{
		Identity:  identity,
		Publisher: json.RawMessage(`{"kind":"GitHub","repository":"acme/tools","workflow":"release.yml","environment":null}`),
	})
	e := sigEntry(v, sigSubject{}, func(int64) string { return "" }, true)
	if e.Scheme != gen.SignatureSchemePep740 || e.Publisher == nil || (*e.Publisher)["kind"] != "GitHub" || (*e.Publisher)["repository"] != "acme/tools" {
		t.Fatalf("scheme %s, publisher %v", e.Scheme, e.Publisher)
	}
	v.Signature.Signer = mustJSON(signatures.Signer{Identity: identity})
	if e := sigEntry(v, sigSubject{}, func(int64) string { return "" }, true); e.Publisher != nil {
		t.Fatalf("a signature without a statement shows %v", *e.Publisher)
	}
}
