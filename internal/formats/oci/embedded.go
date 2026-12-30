package oci

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// refuseEmbedded decides the GET of a tag whose manifest may carry the content of what it names (the image specification's data member) for
// a caller who may not read the manifest by its digest, as one who reads metadata alone may not (R-OCI-009, Q-OCI-47190): the refusal is the
// one the GET of the first embedded target answers. read gives the manifest's bytes and media type, and nothing is read for any other caller
// or for a HEAD. A manifest that cannot be read here is refused as its digest is.
func (f *Format) refuseEmbedded(ctx context.Context, rq *formats.Request, name, digest string, read func() ([]byte, string, error)) error {
	if rq.Method != http.MethodGet {
		return nil
	}
	byDigest := ManifestPath(name, digest)
	file := *rq
	file.Route = &formats.Route{Name: rq.Route.Name, Method: rq.Route.Method, Kind: formats.Download}
	may, err := rq.Host.PathsAllowed(ctx, &file, formats.ActionRead, []string{byDigest})
	if err != nil || len(may) == 1 && may[0] {
		return err
	}
	body, mediaType, err := read()
	if err != nil {
		return err
	}
	release, err := chargeParse(ctx, body)
	if err != nil {
		return err
	}
	defer release()
	paths := []string{byDigest}
	if m, err := manifest.Parse(body, mediaType, f.parseLimits()); err == nil {
		paths = paths[:0]
		for _, r := range m.Embedded() {
			if r.Kind == manifest.KindManifest {
				paths = append(paths, ManifestPath(name, r.Digest))
			} else {
				paths = append(paths, BlobPath(name, r.Digest))
			}
		}
	}
	for _, p := range paths {
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
			return err
		}
	}
	return nil
}

// withoutContent is a descriptor of an upstream's referrers answer without its data member: the list names a manifest by its digest, and a
// client fetches it by that (R-OCI-024, Q-OCI-47190); every other member stays. The member is found whatever the case of its letters.
func withoutContent(raw json.RawMessage) (json.RawMessage, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return nil, err
	}
	n := len(members)
	for k := range members {
		if strings.EqualFold(k, "data") {
			delete(members, k)
		}
	}
	if len(members) == n {
		return raw, nil
	}
	return json.Marshal(members)
}
