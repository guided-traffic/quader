//go:build integration

package oci

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"

	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// storedLayers are the bytes of the stored layers, read by ranges alone.
type storedLayers map[[32]byte][]byte

func (storedLayers) Open(context.Context, [32]byte, int64) (io.ReadCloser, error) {
	return nil, errors.New("a whole layer was opened")
}

func (s storedLayers) OpenRange(_ context.Context, d [32]byte, size, off, n int64) (io.ReadCloser, error) {
	b, ok := s[d]
	if !ok || int64(len(b)) != size {
		return nil, errors.New("no such layer")
	}
	return io.NopCloser(bytes.NewReader(b[off : off+n])), nil
}

// TestR_SIG_063_TheJobReadsOnPastALayerTheRepositoryLacks: the job oci-describe of a manifest that waits for its layers, of which the
// repository lacks the first: with an archive behind it the manifest is an artifact and an image and waits no more, with a document
// behind it the manifest waits on. The end of the wait raises the package's revision (bastion.md R-BAS-105). Integration, two manifests written as rows, without a replica; under 1 s, bytes.
func TestR_SIG_063_TheJobReadsOnPastALayerTheRepositoryLacks(t *testing.T) {
	e := newEnv(t)
	archive, document := "\x1f\x8b a compressed stream", `{"critical":{}}`
	store, err := ocidata.New(ocidata.Options{DB: e.db, Recorder: nopRecorder{}, Blobs: storedLayers{sum(archive): []byte(archive), sum(document): []byte(document)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, second, want string
		raises             int64
	}{
		{"app/archive", archive, "attachment false, image true, waits false", 1},
		{"app/document", document, "attachment false, image true, waits true", 0},
	} {
		blobs, err := json.Marshal(rows.ImageBlobs{Layers: []rows.BlobDescriptor{{Digest: dg("lacking"), Size: 7}, {Digest: dg(c.second), Size: int64(len(c.second))}}})
		if err != nil {
			t.Fatal(err)
		}
		e.put(rows.ManifestInput{Manifest: rows.Manifest{
			Name: c.name, Digest: sum(c.name), MediaType: "application/vnd.oci.image.manifest.v1+json", Size: 1, Image: true, LayersUnread: true, Blobs: blobs,
		}})
		e.item(c.name+"/_blobs/"+dg(c.second), c.second)
		e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) VALUES ($1, $2, $2) ON CONFLICT DO NOTHING`, e.repoID, c.name)
		revision := func() int64 {
			return e.st.Number(`SELECT rev_seq FROM packages WHERE repo_id = $1 AND name = $2`, e.repoID, c.name)
		}
		before := revision()
		if err := store.Describe(t.Context(), e.repoID, c.name, sum(c.name)); err != nil {
			t.Fatal(err)
		}
		if got := e.st.Text(`SELECT 'attachment ' || attachment || ', image ' || image || ', waits ' || layers_unread FROM oci_manifests WHERE name = $1`, c.name); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
		if got := revision() - before; got != c.raises {
			t.Errorf("%s: the package's revision rose by %d, want %d", c.name, got, c.raises)
		}
	}
}
