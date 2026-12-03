package oci

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// sharedPort is the data port of the link of a shared blob: the manifests of each name that name a digest, and the path of the item
// another name holds of it.
type sharedPort struct {
	Store
	refs   map[string][][32]byte // name → the digests its recorded manifests name
	holder string
	asked  int
}

func (p *sharedPort) ReferencedBy(_ context.Context, _ formats.Tx, _ int64, name string, target [32]byte) ([][32]byte, error) {
	for _, d := range p.refs[name] {
		if d == target {
			return [][32]byte{{1}}, nil
		}
	}
	return nil, nil
}

func (p *sharedPort) SharedBlob(context.Context, int64, string, [32]byte) (string, bool, error) {
	p.asked++
	return p.holder, p.holder != "", nil
}

// R-OCI-023, Q-OCI-280: a remote links a blob of a name to another name's stored item only when a manifest recorded for the name names
// the digest; a digest alone, a manifest path and a digest no other name holds are fetched. Unit tier, an in-memory port, no bytes.
func TestR_OCI_023_ABlobIsLinkedOnlyWhenAManifestOfItsOwnNameNamesIt(t *testing.T) {
	const digest = "sha256:ab00000000000000000000000000000000000000000000000000000000000000"
	sum, ok := manifest.ParseDigest(digest)
	if !ok {
		t.Fatal("the test's digest does not parse")
	}
	repo := formats.RepoRef{ID: 7}
	held := "library/app/_blobs/" + digest
	ask := func(p *sharedPort, path string) (string, bool) {
		t.Helper()
		src, found, err := adapter().SharedSource(context.Background(), p, repo, formats.Path{Path: path})
		if err != nil {
			t.Fatal(err)
		}
		return src.Path, found
	}

	owns := &sharedPort{refs: map[string][][32]byte{"app": {sum}}, holder: held}
	if src, found := ask(owns, BlobPath("app", digest)); !found || src != held {
		t.Errorf("a blob its own manifest names: %q %v, want the other name's item", src, found)
	}
	stranger := &sharedPort{refs: map[string][][32]byte{"library/app": {sum}}, holder: held}
	if src, found := ask(stranger, BlobPath("acme/tool", digest)); found || stranger.asked != 0 {
		t.Errorf("a digest no manifest of the name names was linked to %q (holders asked %d times)", src, stranger.asked)
	}
	if _, found := ask(owns, ManifestPath("app", digest)); found {
		t.Error("a manifest was linked: only blobs share content")
	}
	if _, found := ask(&sharedPort{refs: map[string][][32]byte{"app": {sum}}}, BlobPath("app", digest)); found {
		t.Error("a blob no other name holds was linked")
	}
}
