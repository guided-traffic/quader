package oci

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
)

// The description of a stored manifest (formats/oci.md R-OCI-040, R-OCI-042, Q-OCI-271, Q-OCI-348): the job oci-describe reads a
// configuration that is not read yet and whose blob the repository holds, and a Helm chart's content layer whose README and values are
// not read yet and which the repository holds, and records what the readers read with the manifest's row. Of a build cache's config that is
// not read yet it records only whether it is a cache's, which decides whether the manifest is an image to scan (Q-OCI-5740), and of the
// layers a manifest waits for only whether one begins as an archive, which decides whether it is an attachment (signatures.md R-SIG-063). It
// reads only what the repository holds, never an upstream: a remote's manifest is stored before its blobs, and a mirror's download and a download ahead store
// them without a client's fetch.
//
// The commit of a blob queues it for the manifests that wait for it (QueueBlobReads), the commit of a manifest whose blobs are stored
// already queues it (PutManifest), a copy of an unread row queues it in the target (CopyManifests), and the task describe queues it for
// every manifest left (QueueUndescribed). The job holds no transaction while it reads a blob, and logs nothing of what it reads.

// DescribeJobKind is the job that describes one stored manifest (queue index, coalesce, key "oci-describe:<repository id>:<name>:<hex>",
// see [DescribeKey]).
const DescribeJobKind = "oci-describe"

// The bounds of one run: the attempts and the time of one attempt.
const (
	describeAttempts = 5
	describeTimeout  = 2 * time.Minute
)

// Jobs is the job queue the data port enqueues oci-describe into; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// DescribeArgs are the arguments of the job oci-describe.
type DescribeArgs struct {
	RepoID int64  `json:"repoId"`
	Name   string `json:"name"`
	// Manifest is the hex of the manifest's SHA-256.
	Manifest string `json:"manifest"`
}

// DescribeKey is the dedup key of the job of a manifest of an image name of a repository.
func DescribeKey(repoID int64, name string, manifest [32]byte) string {
	return "oci-describe:" + strconv.FormatInt(repoID, 10) + ":" + name + ":" + hex.EncodeToString(manifest[:])
}

// RegisterDescribeJob registers the kind oci-describe in the registry the composition root freezes; a nil handler answers the permanent
// failure of a job this replica cannot run.
func RegisterDescribeJob(r *jobs.Registry, describe jobs.Handler) {
	if describe == nil {
		describe = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("oci-describe: this replica has no OCI data port"))
		}
	}
	r.Register(describeKind, describe)
}

// describeKind declares DescribeJobKind: a format's data port enqueues it, also over the queue of a restore's replay, which writes only
// declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var describeKind = jobs.DeclareKind(DescribeJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: describeAttempts, Timeout: describeTimeout})

// DescribeHandler is the handler of oci-describe over the data port.
func DescribeHandler(s *Store) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a DescribeArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("oci-describe: the arguments do not read: %w", err))
		}
		raw, err := hex.DecodeString(a.Manifest)
		d, ok := digestOf(raw)
		if err != nil || !ok {
			return jobs.Permanent(errors.New("oci-describe: the manifest is no SHA-256"))
		}
		return s.Describe(ctx, a.RepoID, a.Name, d)
	}
}

// queueDescribe queues oci-describe of a manifest in the transaction tx; it reports whether a job was created (one that waits already
// is not queued again).
func (s *Store) queueDescribe(ctx context.Context, tx meta.Tx, repoID int64, name string, digest [32]byte, priority int) (bool, error) {
	r, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: DescribeJobKind, Args: DescribeArgs{RepoID: repoID, Name: name, Manifest: hex.EncodeToString(digest[:])},
		DedupKey: DescribeKey(repoID, name, digest), Priority: priority,
	})
	return r.Created, err
}

// blobPath is the item path of a blob under an image name (the format's BlobPath): a configuration, a chart's content layer.
func blobPath(name string, blob [32]byte) string {
	return name + "/_blobs/sha256:" + hex.EncodeToString(blob[:])
}

// readsConfig says whether the job reads the configuration a manifest's row names: one that a reader reads, not read yet and held by the
// repository. Anything else is done: an index, a manifest that is gone, a configuration the repository does not hold (read when a client
// pulls it through the repository).
func readsConfig(t q.OCIDescribeTargetRow) bool {
	return len(t.ConfigDigest) == 32 && t.FactsUnread && t.ConfigSize >= 0 && manifest.ConfigKind(t.ConfigMediaType) != ""
}

// Describe describes one stored manifest of an image name (R-OCI-040, R-OCI-042): its configuration and a chart's README and values, read
// from the repository's own items, each while its row lacks it, and the build cache's config or the layers the row waits for. A blob store
// that fails is an error, and the job tries again; content
// the reader refuses is recorded as such and not read again.
func (s *Store) Describe(ctx context.Context, repoID int64, name string, digest [32]byte) error {
	if s.o.Blobs == nil {
		return jobs.Permanent(errors.New("oci-describe: this replica reads no blob"))
	}
	var t q.OCIDescribeTargetRow
	var found bool
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.OCIDescribeTarget(ctx, q.OCIDescribeTargetParams{RepoID: repoID, Name: name, Digest: digest[:]})
		if len(rs) > 0 {
			t, found = rs[0], true
		}
		return err
	})
	if err != nil || !found {
		return err
	}
	if readsConfig(t) {
		if err := s.describeConfig(ctx, repoID, name, t); err != nil {
			return describeErr(err)
		}
	}
	if readsChart(t) {
		if err := s.describeChart(ctx, repoID, name, t); err != nil {
			return describeErr(err)
		}
	}
	if readsCacheConfig(t) {
		if err := s.describeCacheConfig(ctx, repoID, name, t); err != nil {
			return describeErr(err)
		}
	}
	if t.LayersUnread {
		if err := s.describeLayers(ctx, repoID, name, digest); err != nil {
			return describeErr(err)
		}
	}
	return nil
}

// describeLayers reads the heads of the layers a manifest waits for and ends its wait: an attachment when none begins as an archive, an
// artifact and an image when one does or is empty (R-SIG-063). It reads on past a layer the repository lacks; while it lacks one and no
// stored one is an archive, the manifest waits on.
func (s *Store) describeLayers(ctx context.Context, repoID int64, name string, digest [32]byte) error {
	var layers []q.OCIWaitingLayersRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		layers, err = qs.OCIWaitingLayers(ctx, q.OCIWaitingLayersParams{RepoID: repoID, Name: name, Digest: digest[:]})
		return err
	}); err != nil || len(layers) == 0 {
		return err
	}
	var failed error
	read := manifest.ReadLayers(len(layers), func(i int) ([]byte, bool) {
		b, held, err := s.layerHead(ctx, layers[i])
		if failed == nil {
			failed = err
		}
		return b, held && err == nil
	})
	if read == manifest.LayersUnread {
		return failed
	}
	return s.SettleLayers(ctx, repoID, name, digest, read == manifest.LayersDocuments)
}

// layerHead reads the first bytes of a layer, and no more of it from the store; held is false for one the repository does not hold.
func (s *Store) layerHead(ctx context.Context, l q.OCIWaitingLayersRow) (b []byte, held bool, err error) {
	d, ok := manifest.ParseDigest(l.Digest)
	if !ok || l.Size < 0 {
		return nil, false, nil
	}
	if l.Size == 0 {
		return nil, true, nil
	}
	r, err := s.o.Blobs.OpenRange(ctx, d, l.Size, 0, min(l.Size, manifest.LayerHeadBytes))
	if err != nil {
		return nil, true, err
	}
	b, err = manifest.ReadLayerHead(r)
	return b, true, err
}

// readsCacheConfig says whether the job reads a build cache's config: one the manifest waits for and the repository holds.
func readsCacheConfig(t q.OCIDescribeTargetRow) bool {
	return len(t.CacheConfigUnread) == 32 && t.CacheConfigSize >= 0
}

// describeCacheConfig reads the stored config of a build cache and ends the wait of every manifest of the name that waits for it: they are
// no image to scan when it is a cache's, and stay images when it is anything else (Q-OCI-5740).
func (s *Store) describeCacheConfig(ctx context.Context, repoID int64, name string, t q.OCIDescribeTargetRow) error {
	config, _ := digestOf(t.CacheConfigUnread)
	cache, err := manifest.ReadStoredCacheConfig(t.CacheConfigSize, func() (io.ReadCloser, error) {
		return s.o.Blobs.Open(ctx, config, t.CacheConfigSize)
	})
	if err != nil {
		return err
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return packages.Describe(ctx, tx, s.o.Raised, repoID, name, func() (bool, error) {
			n, err := qs.OCIPutCacheConfigRead(ctx, q.OCIPutCacheConfigReadParams{
				IsCache: cache == manifest.CacheConfigCache, RepoID: repoID, Name: name, CacheConfig: config[:],
			})
			return n > 0, err
		})
	})
}

// readsChart says whether the job reads the README and values of a chart's content layer: a chart's, not read yet and held by the
// repository (a remote's layer is read once a client pulls it through the repository).
func readsChart(t q.OCIDescribeTargetRow) bool {
	return len(t.ChartLayer) == 32 && t.ChartUnread && t.ChartSize >= 0
}

// describeChart reads the stored content layer of a chart and records its README and values in every chart of the name that names it and
// has none yet (Q-OCI-348).
func (s *Store) describeChart(ctx context.Context, repoID int64, name string, t q.OCIDescribeTargetRow) error {
	layer, _ := digestOf(t.ChartLayer)
	body, err := s.o.Blobs.Open(ctx, layer, t.ChartSize)
	if err != nil {
		return err
	}
	docs, err := chartarchive.ReadDocs(ctx, body)
	_ = body.Close()
	if err != nil {
		return err
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return packages.Describe(ctx, tx, s.o.Raised, repoID, name, func() (bool, error) {
			n, err := qs.OCIPutChartFiles(ctx, q.OCIPutChartFilesParams{RepoID: repoID, Name: name, ChartLayer: layer[:], ChartFiles: docs.JSON()})
			return n > 0, err
		})
	})
}

// describeConfig reads the stored configuration and records what the reader read of it in every manifest of the name that names it
// and has none yet.
func (s *Store) describeConfig(ctx context.Context, repoID int64, name string, t q.OCIDescribeTargetRow) error {
	config, _ := digestOf(t.ConfigDigest)
	facts, err := manifest.ReadStoredConfig(t.ConfigMediaType, t.ConfigSize, func() (io.ReadCloser, error) {
		return s.o.Blobs.Open(ctx, config, t.ConfigSize)
	})
	if err != nil {
		return err
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return err
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		// The package row first, as every push of the name takes it: a tag given to a chart meanwhile either reads these facts or is read
		// below (R-API-086).
		return packages.Describe(ctx, tx, s.o.Raised, repoID, name, func() (bool, error) {
			n, err := qs.OCIPutConfigFacts(ctx, q.OCIPutConfigFactsParams{RepoID: repoID, Name: name, ConfigDigest: config[:], ConfigFacts: raw})
			if err != nil || s.o.Registry == nil || facts.Chart == nil {
				return n > 0, err
			}
			return n > 0, s.putDependencies(ctx, qs, q.OCIVersionsToDependParams{RepoID: repoID, Name: name, ConfigDigest: config[:]})
		})
	})
}

// describeErr classifies an error of a read: a stored object that is lost or refused is permanent (a second read does not change it);
// a blob store that is unavailable and an error nobody classified are returned as they came, and the job tries again.
func describeErr(err error) error {
	if e, ok := errs.As(err); ok && e.Kind != errs.Unavailable {
		return jobs.Permanent(fmt.Errorf("oci-describe: %w", err))
	}
	return err
}

// QueueUndescribed queues oci-describe for at most limit stored manifests after the cursor (the id of the manifest's item) that are left
// to describe, at the priority given, in one transaction (the task describe). It returns the cursor of the last manifest read, how
// many it queued, and done when it read fewer than limit.
func (s *Store) QueueUndescribed(ctx context.Context, after int64, limit, priority int) (next int64, queued int, done bool, err error) {
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		next, queued, done = after, 0, false
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		list, err := qs.OCIUndescribedManifests(ctx, q.OCIUndescribedManifestsParams{After: after, RowLimit: int32(min(limit, 1<<20))}) //nolint:gosec // bounded above
		if err != nil {
			return err
		}
		done = len(list) < limit
		for _, m := range list {
			d, ok := digestOf(m.Digest)
			if ok && s.o.Jobs != nil {
				created, err := s.queueDescribe(ctx, tx, m.RepoID, m.Name, d, priority)
				if err != nil {
					return err
				}
				if created {
					queued++
				}
			}
			next = m.ID
		}
		return nil
	})
	return next, queued, done, err
}

// HasUndescribed reports whether a stored manifest is left to describe (the start of the task describe).
func (s *Store) HasUndescribed(ctx context.Context) (bool, error) {
	var left bool
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.OCIUndescribedManifests(ctx, q.OCIUndescribedManifestsParams{After: 0, RowLimit: 1})
		left = len(list) > 0
		return err
	})
	return left, err
}
