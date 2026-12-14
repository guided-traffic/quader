package terraform

import (
	"context"
	"crypto/sha256"
	"reflect"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_TF_016_TheUpstreamSignatureIsARegistrySignatureOfTheSHA256SUMS: a remote's stored SHA256SUMS names its signature file's first
// packet as a signature of the role registry whose subject it is, from the SHA256SUMS' side (Q-SIG-499); the same documents of a local
// repository are nothing the layer detects, since only a remote fetches below mirror/. Microseconds; a few hundred bytes.
func TestR_TF_016_TheUpstreamSignatureIsARegistrySignatureOfTheSHA256SUMS(t *testing.T) {
	rel := upstreamProviderAddr.Release(upstreamKept)
	sumsPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsName())
	sigPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsSigName())
	docs, _ := upstreamRelease(upstreamKept, true)
	sum := sha256.Sum256(docs[sumsPath])
	ev := formats.SignatureEvent{
		Repo: formats.RepoRef{ID: 7, Class: formats.Remote}, Path: formats.Path{Path: sumsPath}, MediaType: mediaSums,
		Digests: formats.Digests{SHA256: sum[:]}, Content: formattest.ContentOf(docs[sumsPath]),
	}
	got, err := signatures{}.Detect(context.Background(), ev)
	if err != nil {
		t.Fatal(err)
	}
	want := formats.SignatureCandidate{
		Object: formats.SignatureLocator{Path: sigPath}, Subject: sum, Role: formats.SignatureRoleRegistry,
		SchemeHint: formats.SignatureSchemeOpenPGP, Source: formats.SignatureSourceRelease, Location: sigPath,
	}
	if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("candidates of the remote's SHA256SUMS: %+v, want %+v", got, want)
	}
	ev.Repo.Class = formats.Local
	if got, err := (signatures{}).Detect(context.Background(), ev); err != nil || len(got) != 0 {
		t.Errorf("candidates of a SHA256SUMS below mirror/ of a local repository: %+v, %v, want none", got, err)
	}
}

// TestR_TF_016_ARemotesZipIsCoveredByTheUpstreamsSHA256SUMS: the details of a remote's zip list the upstream's SHA256SUMS of its version
// as the document that covers it, by its file name, with its digest (the subject of the upstream's signatures) and the key that verified
// it at the fill (Q-SIG-499); a version without a stored SHA256SUMS, a local repository's zip and another file name none.
// Microseconds; no payload.
func TestR_TF_016_ARemotesZipIsCoveredByTheUpstreamsSHA256SUMS(t *testing.T) {
	ctx := context.Background()
	st := newMem()
	rel := upstreamProviderAddr.Release(upstreamKept)
	sumsPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsName())
	zipPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.ZipName("linux", "amd64"))
	remote := formats.RepoRef{ID: 7, Class: formats.Remote}
	if err := st.RecordVerified(ctx, rows.Version{
		RepoID: remote.ID, Name: upstreamPkg, Version: upstreamKept, Kind: rows.KindProvider, SortKey: version.Key(upstreamKept),
		PublishedBy: nobody, PublishedAt: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), SignedBy: openpgptest.RSAFingerprint,
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := (Format{}).Covering(ctx, st, remote, zipPath, [32]byte{}); err != nil || len(got) != 0 {
		t.Fatalf("covering before the SHA256SUMS is stored: %+v, %v, want none", got, err)
	}
	digest := sha256.Sum256([]byte("sums"))
	st.sums[sumsPath] = digest
	got, err := Format{}.Covering(ctx, st, remote, zipPath, [32]byte{})
	want := formats.CoveringDocument{Path: sumsPath, SHA256: digest, Name: rel.SumsName(), Verifier: openpgptest.RSAFingerprint}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("covering of the remote's zip: %+v, %v, want %+v", got, err, want)
	}
	for _, c := range []struct {
		repo formats.RepoRef
		path string
	}{{formats.RepoRef{ID: 7, Class: formats.Local}, zipPath}, {remote, sumsPath}, {remote, MirrorDownloadPath(upstreamPkg, upstreamKept, "linux", "amd64")}} {
		if got, err := (Format{}).Covering(ctx, st, c.repo, c.path, [32]byte{}); err != nil || len(got) != 0 {
			t.Errorf("covering of %s in a %s repository: %+v, %v, want none", c.path, c.repo.Class, got, err)
		}
	}
}

// TestR_SIG_063_TheGateReadsARemotesZipWithTheUpstreamsSHA256SUMS: the gate judges a remote's zip as an artifact covered by the upstream's
// SHA256SUMS once the remote stored it, so that it reads the upstream's signature, which as one of the role registry passes nothing
// (R-SIG-062, Q-SIG-499); before the SHA256SUMS is stored the zip is an artifact covered by nothing. Microseconds; no payload.
func TestR_SIG_063_TheGateReadsARemotesZipWithTheUpstreamsSHA256SUMS(t *testing.T) {
	ctx := context.Background()
	st := newMem()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Remote, Data: st, Resolver: noShadow{}})
	rel := upstreamProviderAddr.Release(upstreamKept)
	zipPath := MirrorFilePath(upstreamPkg, upstreamKept, rel.ZipName("linux", "amd64"))
	if err := st.RecordVerified(ctx, rows.Version{
		RepoID: h.Ref().ID, Name: upstreamPkg, Version: upstreamKept, Kind: rows.KindProvider, SortKey: version.Key(upstreamKept),
		PublishedBy: nobody, PublishedAt: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), SignedBy: openpgptest.RSAFingerprint,
	}); err != nil {
		t.Fatal(err)
	}
	ask := func() formats.GateSubject {
		t.Helper()
		got, err := signatures{}.Gate(ctx, h, h.Ref(), []formats.GateItem{{Path: zipPath}})
		if err != nil || len(got) != 1 {
			t.Fatalf("Gate: %+v, %v", got, err)
		}
		return got[0]
	}
	if got := ask(); got.Kind != formats.GateArtifact || len(got.Covering) != 0 {
		t.Fatalf("the zip before the SHA256SUMS is stored: %+v, want an artifact covered by nothing", got)
	}
	digest := sha256.Sum256([]byte("sums"))
	st.sums[MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsName())] = digest
	if got := ask(); got.Kind != formats.GateArtifact || len(got.Covering) != 1 || got.Covering[0] != digest {
		t.Errorf("the zip with its SHA256SUMS stored: %+v, want an artifact covered by the SHA256SUMS' digest", got)
	}
}
