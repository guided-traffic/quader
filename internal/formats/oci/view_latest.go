package oci

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

// A build cache is never an image's latest (formats/oci.md R-OCI-053, Q-OCI-311). The order of the tags makes `buildcache` the latest of
// an image whose tags are no versions when it was pushed last (api-and-ui.md R-API-029: the newest tag no order ranks), and a cache is
// BuildKit's input, which no one pulls or runs. Where the order chose a cache, the format names the image's other tags instead, the
// preferred first; the core shows the first the caller may read and keeps the cache only where none is.

// maxLatestNamed bounds the tags named in place of a cache: the core takes the first of them the caller may read.
const maxLatestNamed = 20

var _ formats.ViewLatestNamer = (*Format)(nil)

// ViewLatest implements [formats.ViewLatestNamer]: for each version the order chose that is a build cache, the other tags of its image
// that are none, in the order a latest is picked. One read of the data port for every image of the page; a version that is no cache is
// absent, and the order's choice stands.
func (*Format) ViewLatest(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion) (map[formats.VersionID][]string, error) {
	if len(vs) == 0 {
		return nil, nil
	}
	st, err := viewPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(vs))
	for i, v := range vs {
		ids[i] = int64(v.ID)
	}
	named, err := st.BuildCacheLatest(ctx, ids, maxLatestNamed)
	if err != nil || len(named) == 0 {
		return nil, err
	}
	out := make(map[formats.VersionID][]string, len(named))
	for _, v := range vs {
		if tags := named[int64(v.ID)]; len(tags) > 0 {
			out[v.ID] = tags
		}
	}
	return out, nil
}
