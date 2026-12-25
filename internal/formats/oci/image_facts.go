package oci

import (
	"context"
	"encoding/json"
	"io"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Reading an image's, a chart's or a model's configuration (R-OCI-040, R-OCI-048, Q-OCI-271). The config blob is read where the registry
// holds it already, never fetched for it: at a push, the client uploaded it before the manifest, so the push reads it from the repository
// before the commit. Every other way a configuration comes to be stored (a remote's fill, whose client fetches the manifest before the
// config; a mirror's download and a download ahead, which no client fetches; a mount) passes the commit of the blob, which queues the data
// port's job oci-describe for the manifests that wait for it (OnCommit); a manifest stored while its config is stored already queues it in
// the manifest's commit. A config that cannot be opened leaves the row unread for the job; one that cannot be read is recorded as
// unreadable, with the reason, and is not read again. Nothing of a configuration is logged. The config of a build cache is read the same
// way and kept nowhere: it says only whether the manifest is an image to scan (Q-OCI-5740).
//
// A Helm chart's README and values (R-OCI-042, Q-OCI-348) are read the same way from its content layer: at a push from the repository,
// else by oci-describe once the layer is stored, and kept with the manifest's row, so that the chart's page never opens the layer.

// readStoredConfig reads the configuration of an image manifest that is about to be committed from the repository of the request. nil
// for a manifest that is no image, a config no reader reads, and a config the repository cannot open now.
func readStoredConfig(ctx context.Context, rq *formats.Request, name string, m *manifest.Manifest) []byte {
	if m.Type != manifest.TypeImage || m.Config == nil || manifest.ConfigKind(m.Config.MediaType) == "" {
		return nil
	}
	return readConfigItem(ctx, rq, rq.RepoRef(), BlobPath(name, m.Config.Digest), m.Config.MediaType)
}

// readConfigItem reads the config blob of the media type at the path of the repository: nil when it is not stored or cannot be opened,
// the facts otherwise (one that is too large is recorded as such without a byte of it read).
func readConfigItem(ctx context.Context, rq *formats.Request, repo formats.RepoRef, path, mediaType string) []byte {
	it, found, err := rq.Host.Items().Stat(ctx, repo, formats.Path{Path: path})
	if err != nil || !found || it.Folder {
		return nil
	}
	facts, err := manifest.ReadStoredConfig(mediaType, it.Size, func() (io.ReadCloser, error) { return rq.Host.Items().Open(ctx, it) })
	if err != nil {
		return nil
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return nil
	}
	return raw
}

// readStoredCacheConfig reads the config of a build cache that is about to be committed from the repository of the request, for a manifest
// whose config's bytes decide whether it is an image to scan (Q-OCI-5740). One the repository cannot open now, or the memory guard has no
// room for, stays unread: the row is an image's until the job oci-describe read it.
func readStoredCacheConfig(ctx context.Context, rq *formats.Request, name string, m *manifest.Manifest) manifest.CacheConfig {
	if !waitsForCacheConfig(m) {
		return manifest.CacheConfigUnread
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: BlobPath(name, m.Config.Digest)})
	if err != nil || !found || it.Folder {
		return manifest.CacheConfigUnread
	}
	release, err := workmem.Charge(ctx, manifest.CacheConfigCost(it.Size))
	if err != nil {
		return manifest.CacheConfigUnread
	}
	defer release()
	cache, err := manifest.ReadStoredCacheConfig(it.Size, func() (io.ReadCloser, error) { return rq.Host.Items().Open(ctx, it) })
	if err != nil {
		return manifest.CacheConfigUnread
	}
	return cache
}

// readStoredChart reads the README and values of a Helm chart's content layer that the push about to be committed names, from the
// repository of the request (Q-OCI-348). nil for a manifest that is no chart and for a layer the repository cannot open now; a layer whose
// content the reader refuses is a document that says why.
func readStoredChart(ctx context.Context, rq *formats.Request, name string, m *manifest.Manifest) []byte {
	d, ok := manifest.ChartLayer(m)
	if !ok {
		return nil
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: BlobPath(name, digestText(d))})
	if err != nil || !found || it.Folder {
		return nil
	}
	body, err := rq.Host.Items().Open(ctx, it)
	if err != nil {
		return nil
	}
	defer body.Close()
	docs, err := chartarchive.ReadDocs(ctx, body)
	if err != nil {
		return nil
	}
	return docs.JSON()
}
