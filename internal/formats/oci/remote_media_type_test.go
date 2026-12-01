package oci

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// A push refuses a manifest whose own mediaType is not the Content-Type it is pushed as (manifest.Parse). A fill refuses the same: the
// engine stores and serves the item under the upstream's Content-Type while the rows, the screens and the scanner read the body, so an
// upstream that answers an image manifest as an index (or the reverse) would have the cache hand a client one type as the other. The
// answer is refused while it is read, before anything is stored, by tag and by digest; an answer that agrees passes, a document
// without the member is read by its fields.
func TestR_OCI_022_ARemoteFillRefusesAManifestServedAsAnotherType(t *testing.T) {
	img, digest := imageManifest("served-as-index", "l")
	bare := []byte(strings.Replace(string(img), `"mediaType":"application/vnd.oci.image.manifest.v1+json",`, "", 1))
	if bytes.Equal(bare, img) {
		t.Fatal("the fixture has no mediaType member to drop")
	}
	idx := imageIndex(indexEntry{digest: digest, platform: "linux/amd64"})
	cases := []struct {
		what   string
		body   []byte
		served string
		ok     bool
	}{
		{"an image manifest as an index", img, manifest.MediaTypeImageIndex, false},
		{"an index as an image manifest", idx, manifest.MediaTypeImageManifest, false},
		{"an OCI image manifest as a Docker manifest", img, manifest.MediaTypeDockerManifest, false},
		{"an image manifest without mediaType as an index", bare, manifest.MediaTypeImageIndex, false},
		{"a manifest as JSON", img, "application/json", false},
		{"a manifest without a Content-Type", img, "", false},
		{"an image manifest as itself", img, manifest.MediaTypeImageManifest + "; charset=utf-8", true},
		{"an image manifest without mediaType as an image manifest", bare, manifest.MediaTypeImageManifest, true},
		{"an index as itself", idx, manifest.MediaTypeImageIndex, true},
	}
	for _, tc := range cases {
		for _, p := range []formats.Path{{Path: TagPath("app", "1")}, {Path: ManifestPath("app", digest)}} {
			resp := &http.Response{
				StatusCode: http.StatusOK, ContentLength: int64(len(tc.body)), Header: http.Header{},
				Body: io.NopCloser(bytes.NewReader(tc.body)),
			}
			if tc.served != "" {
				resp.Header.Set("Content-Type", tc.served)
			}
			err := adapter().AcceptResponse(p, resp)
			if err == nil {
				_, err = io.ReadAll(resp.Body)
			}
			var e *errs.Error
			switch {
			case tc.ok && err != nil:
				t.Errorf("%s, %s: refused: %v", tc.what, p.Path, err)
			case !tc.ok && (!errors.As(err, &e) || e.Kind != errs.UpstreamFailed || !strings.Contains(e.Detail, "MANIFEST_INVALID")):
				t.Errorf("%s, %s: want a 502 with MANIFEST_INVALID, got %v", tc.what, p.Path, err)
			}
		}
	}
}
