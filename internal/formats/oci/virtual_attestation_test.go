package oci

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// AttestationReferrers answers the digests the test marked as Quader's attestation referrers.
func (t *twin) AttestationReferrers(_ context.Context, repoIDs []int64, digests [][32]byte) ([][32]byte, error) {
	t.note("AttestationReferrers")
	t.mu.Lock()
	defer t.mu.Unlock()
	var out [][32]byte
	for _, d := range digests {
		if t.attestations[d] && len(repoIDs) > 0 {
			out = append(out, d)
		}
	}
	return out, nil
}

// R-SIG-054, Q-SIG-66: through a virtual repository, Quader's attestation referrer is left out of the referrers when a member holds an
// older cosign signature tag of the subject, so cosign reads the publisher's tag; the publisher's own referrers stay, and without such a tag
// every referrer is listed. Data: two in-memory members, three descriptors; milliseconds.
func TestR_SIG_054_AVirtualRepositoryLeavesQuadersReferrerOutWhereAMemberHoldsAnOlderSignatureTag(t *testing.T) {
	ctx := context.Background()
	subject := sha256.Sum256([]byte("an image manifest"))
	ours, publishers := sha256.Sum256([]byte("quader's attestation referrer")), sha256.Sum256([]byte("the publisher's referrer"))
	union := func() []unionDesc {
		return []unionDesc{{digestText(ours), []byte(`{}`)}, {digestText(publishers), []byte(`{}`)}}
	}
	member := func(id string, tags ...string) (vmember, *fixture) {
		fx := newFixture(t, formattest.HostOptions{})
		for _, tag := range tags {
			fx.h.PutItem(TagPath("app", tag), ctImage, []byte(`{}`))
		}
		rq := &formats.Request{Host: fx.h, Repo: &repository.Repository{ID: id, Class: repository.Local, Format: string(ID)}}
		return vmember{rq: rq}, fx
	}
	local, fx := member("1")
	fx.twin.attestations = map[[32]byte]bool{ours: true}
	sig := "sha256-" + hex.EncodeToString(subject[:]) + ".sig"
	tagged, _ := member("2", sig)
	other, _ := member("3", "latest")

	got, err := withoutHidingAttestations(ctx, fx.twin, []vmember{local}, []vmember{local, tagged}, "app", subject, union())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].digest != digestText(publishers) {
		t.Fatalf("with an older signature tag in a member the union is %v, want the publisher's referrer alone", got)
	}
	calls := fx.twin.calls["AttestationReferrers"]
	got, err = withoutHidingAttestations(ctx, fx.twin, []vmember{local}, []vmember{local, other}, "app", subject, union())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || fx.twin.calls["AttestationReferrers"] != calls {
		t.Fatalf("without an older signature tag the union is %v and the store was asked again", got)
	}
}
