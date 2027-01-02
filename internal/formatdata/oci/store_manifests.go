package oci

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The statements of the manifests a push writes and of the checks and reads around them (internal/meta/postgres/queries/
// oci_manifests.sql). The rows carry no blob reference: the items hold the bytes (R-OCI-007).

var errForeignTx = errors.New("oci: the transaction is not one of internal/meta/postgres")

func txQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// read runs fn in the transaction when there is one and in a short one of its own otherwise.
func (s *Store) read(ctx context.Context, tx meta.Tx, fn func(qs *q.Queries) error) error {
	run := func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	}
	if tx != nil {
		return run(tx)
	}
	return s.o.DB.InTx(ctx, run)
}

// PutManifest records a manifest row and the references it names, in the transaction that writes the manifest's item. A manifest
// recorded already changes nothing; a target named twice is one edge, the first occurrence's.
func (s *Store) PutManifest(ctx context.Context, tx meta.Tx, in rows.ManifestInput) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	var subject []byte
	if in.Subject != nil {
		subject = in.Subject[:]
	}
	annotations := in.Annotations
	if len(annotations) == 0 {
		annotations = nil
	}
	var configDigest, chartLayer []byte
	if in.ConfigDigest != nil {
		configDigest = in.ConfigDigest[:]
	}
	if in.ChartLayer != nil {
		chartLayer = in.ChartLayer[:]
	}
	var cacheConfig []byte
	if in.CacheConfigUnread != nil {
		cacheConfig = in.CacheConfigUnread[:]
	}
	if err := qs.OCIPutManifest(ctx, q.OCIPutManifestParams{
		RepoID: in.RepoID, Name: in.Name, Digest: in.Digest[:], MediaType: in.MediaType, ArtifactType: in.ArtifactType,
		Subject: subject, Size: in.Size, ContentSize: in.ContentSize, Annotations: annotations, AnnotationsCut: in.AnnotationsCut,
		Attachment: in.Attachment, Receipt: in.Receipt, Image: in.Image, LayersUnread: in.LayersUnread, CacheConfigUnread: cacheConfig, ConfigDigest: configDigest, Blobs: nilIfEmpty(in.Blobs), ConfigFacts: nilIfEmpty(in.ConfigFacts),
		ChartLayer: chartLayer, ChartFiles: nilIfEmpty(in.ChartFiles),
	}); err != nil {
		return err
	}
	// A manifest whose configuration, or whose chart's content layer, the repository holds already and that was stored without reading it
	// (a remote's manifest a mirror stores after its blobs, a manifest whose config another of the name names), or that waits for layers the
	// repository holds, queues its read here (R-OCI-040, Q-OCI-271, Q-OCI-348, Q-OCI-5740, R-SIG-063). The job reads what the row still lacks.
	if err := s.queueStoredReads(ctx, tx, qs, in); err != nil {
		return err
	}
	if len(in.References) == 0 {
		return nil
	}
	type edge struct {
		Target   string `json:"target"`
		Kind     string `json:"kind"`
		Platform string `json:"platform"`
	}
	seen := make(map[[32]byte]bool, len(in.References))
	edges := make([]edge, 0, len(in.References))
	for _, r := range in.References {
		if seen[r.Target] {
			continue
		}
		seen[r.Target] = true
		if r.Kind != rows.KindManifest && r.Kind != rows.KindBlob {
			return errs.E(errs.Internal, errs.CodeInternal, "oci: a reference of kind "+r.Kind)
		}
		edges = append(edges, edge{Target: hex.EncodeToString(r.Target[:]), Kind: r.Kind, Platform: r.Platform})
	}
	raw, err := json.Marshal(edges)
	if err != nil {
		return err
	}
	if err := qs.OCIPutReferences(ctx, q.OCIPutReferencesParams{RepoID: in.RepoID, Name: in.Name, Manifest: in.Digest[:], Refs: raw}); err != nil {
		return err
	}
	for _, e := range edges {
		if e.Kind == rows.KindManifest {
			// An index: its content size is its own blob entries' and the sum of its children's, at any depth (Q-OCI-130, R-OCI-053).
			return qs.OCISetIndexContentSize(ctx, q.OCISetIndexContentSizeParams{
				OwnSize: in.ContentSize, RepoID: in.RepoID, Name: in.Name, Digest: in.Digest[:],
			})
		}
	}
	return nil
}

// queueStoredReads queues oci-describe of a manifest just recorded when a blob it waits for, its configuration, its chart's content layer,
// its build cache's config or a layer of its, is stored already.
func (s *Store) queueStoredReads(ctx context.Context, tx meta.Tx, qs *q.Queries, in rows.ManifestInput) error {
	if s.o.Jobs == nil {
		return nil
	}
	var paths []string
	if in.ConfigDigest != nil && len(in.ConfigFacts) == 0 {
		paths = append(paths, blobPath(in.Name, *in.ConfigDigest))
	}
	if in.ChartLayer != nil && len(in.ChartFiles) == 0 {
		paths = append(paths, blobPath(in.Name, *in.ChartLayer))
	}
	if in.CacheConfigUnread != nil {
		paths = append(paths, blobPath(in.Name, *in.CacheConfigUnread))
	}
	if in.LayersUnread {
		for _, r := range in.References {
			if r.Kind == rows.KindBlob {
				paths = append(paths, blobPath(in.Name, r.Target))
			}
		}
	}
	if len(paths) == 0 {
		return nil
	}
	have, err := qs.OCIExistingItems(ctx, q.OCIExistingItemsParams{RepoID: in.RepoID, Paths: paths})
	if err != nil || len(have) == 0 {
		return err
	}
	_, err = s.queueDescribe(ctx, tx, in.RepoID, in.Name, in.Digest, 0)
	return err
}

// CopyManifests records the rows and references of the manifests a copy linked under the target's repository and name (R-OCI-059).
func (s *Store) CopyManifests(ctx context.Context, tx meta.Tx, in rows.ManifestCopy) error {
	if len(in.Digests) == 0 {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	digests := make([][]byte, len(in.Digests))
	for i := range in.Digests {
		digests[i] = in.Digests[i][:]
	}
	if _, err := qs.OCICopyManifests(ctx, q.OCICopyManifestsParams{
		ToRepoID: in.ToRepoID, ToName: in.ToName, FromRepoID: in.FromRepoID, FromName: in.FromName, Digests: digests,
	}); err != nil {
		return err
	}
	if _, err := qs.OCICopyReferences(ctx, q.OCICopyReferencesParams{
		ToRepoID: in.ToRepoID, ToName: in.ToName, FromRepoID: in.FromRepoID, FromName: in.FromName, Digests: digests,
	}); err != nil {
		return err
	}
	return s.queueUnreadCopies(ctx, tx, qs, in.ToRepoID, in.ToName, digests)
}

// queueUnreadCopies queues oci-describe in the target of every copied manifest whose configuration, chart's README and values, build
// cache's config or layers the source had not read: the job reads them from the target's own items (Q-OCI-348). One whose blob the target does not hold is done at once.
func (s *Store) queueUnreadCopies(ctx context.Context, tx meta.Tx, qs *q.Queries, repoID int64, name string, digests [][]byte) error {
	if s.o.Jobs == nil {
		return nil
	}
	unread, err := qs.OCIUnreadAmong(ctx, q.OCIUnreadAmongParams{RepoID: repoID, Name: name, Digests: digests})
	if err != nil {
		return err
	}
	for _, raw := range unread {
		if d, ok := digestOf(raw); ok {
			if _, err := s.queueDescribe(ctx, tx, repoID, name, d, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

// TagSizes reads what the size of the image of each tag with the given version id is made of, in one statement; a version that is
// not a stored tag of a recorded manifest is absent.
func (s *Store) TagSizes(ctx context.Context, versionIDs []int64) (map[int64]rows.TagSize, error) {
	out := make(map[int64]rows.TagSize, len(versionIDs))
	if len(versionIDs) == 0 {
		return out, nil
	}
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		clear(out)
		rs, err := qs.OCITagSizes(ctx, versionIDs)
		for _, r := range rs {
			out[r.VersionID] = rows.TagSize{
				ContentSize: r.ContentSize,
				Children:    r.Children, ChildrenStored: r.ChildrenStored, ChildrenSize: r.ChildrenSize,
				Platforms: r.Platforms, PlatformsStored: r.PlatformsStored, PlatformsSize: r.PlatformsSize,
			}
		}
		return err
	})
	return out, err
}

// ViewDeprecated lists the tags of the repositories, stored ones and a remote's, whose Helm chart's Chart.yaml says it is deprecated
// (R-API-085).
func (s *Store) ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error) {
	var out []int64
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.OCIViewDeprecated(ctx, q.OCIViewDeprecatedParams{Repos: repos, MaxRows: int32(min(limit, 1<<20))}) //nolint:gosec // bounded above
		return err
	})
	return out, err
}

// ViewFind lists the tags of the repositories, stored ones and a remote's, whose image description contains the text (R-OCI-039).
func (s *Store) ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error) {
	var out []int64
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.OCIFindVersions(ctx, q.OCIFindVersionsParams{Repos: repos, Needle: textfold.Pattern(text), MaxRows: int32(min(limit, 1<<20))}) //nolint:gosec // bounded above
		return err
	})
	return out, err
}

func manifestRow(m q.OCIGetManifestRow) rows.Manifest {
	out := rows.Manifest{
		RepoID: m.RepoID, Name: m.Name, MediaType: m.MediaType, ArtifactType: m.ArtifactType.String, Size: m.Size,
		ContentSize: m.ContentSize, Annotations: m.Annotations, AnnotationsCut: m.AnnotationsCut, CreatedAt: m.CreatedAt.Time,
		Attachment: m.Attachment, Receipt: m.Receipt, Image: m.Image, LayersUnread: m.LayersUnread,
	}
	copy(out.Digest[:], m.Digest)
	if len(m.Subject) == 32 {
		var s [32]byte
		copy(s[:], m.Subject)
		out.Subject = &s
	}
	return out
}

// Manifest reads the row of a manifest.
func (s *Store) Manifest(ctx context.Context, repoID int64, name string, digest [32]byte) (rows.Manifest, bool, error) {
	var out rows.Manifest
	found := false
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		out, found = rows.Manifest{}, false
		m, err := qs.OCIGetManifest(ctx, q.OCIGetManifestParams{RepoID: repoID, Name: name, Digest: digest[:]})
		if postgres.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		out, found = manifestRow(m), true
		return nil
	})
	return out, found, err
}

// ServeFacts reads the first layer a manifest's row records of one of the media types, whether the manifest waits for its layers, and whether
// its signatures were never asked for.
func (s *Store) ServeFacts(ctx context.Context, tx meta.Tx, repoID int64, name string, digest [32]byte, mediaTypes []string) (rows.ServeFacts, error) {
	var out rows.ServeFacts
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		out = rows.ServeFacts{}
		f, err := qs.OCIServeFacts(ctx, q.OCIServeFactsParams{RepoID: repoID, Name: name, Digest: digest[:], MediaTypes: mediaTypes})
		if postgres.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		out.LayersUnread, out.SignaturesUnasked = f.LayersUnread, f.SignaturesUnasked
		if f.Digest != "" {
			out.Layer = &rows.BlobDescriptor{Digest: f.Digest, MediaType: f.MediaType}
		}
		return nil
	})
	return out, err
}

// WaitingLayers reads the digests of the layers a manifest waits for, in its order; none for one that does not wait (R-SIG-063).
func (s *Store) WaitingLayers(ctx context.Context, repoID int64, name string, digest [32]byte) ([]string, error) {
	var out []string
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		out = out[:0]
		ls, err := qs.OCIWaitingLayers(ctx, q.OCIWaitingLayersParams{RepoID: repoID, Name: name, Digest: digest[:]})
		for _, l := range ls {
			out = append(out, l.Digest)
		}
		return err
	})
	return out, err
}

// SettleLayers records what the layers of a waiting manifest say: an attachment, or an artifact and an image (R-SIG-063). The end of the
// wait raises the package.
func (s *Store) SettleLayers(ctx context.Context, repoID int64, name string, digest [32]byte, attachment bool) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return packages.Describe(ctx, tx, s.o.Raised, repoID, name, func() (bool, error) {
			n, err := qs.OCISettleLayers(ctx, q.OCISettleLayersParams{RepoID: repoID, Name: name, Digest: digest[:], Attachment: attachment})
			return n > 0, err
		})
	})
}

// References lists what a manifest names.
func (s *Store) References(ctx context.Context, tx meta.Tx, repoID int64, name string, manifest [32]byte) ([]rows.Reference, error) {
	var out []rows.Reference
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		out = out[:0]
		rs, err := qs.OCIListReferences(ctx, q.OCIListReferencesParams{RepoID: repoID, Name: name, Manifest: manifest[:]})
		if err != nil {
			return err
		}
		for _, r := range rs {
			ref := rows.Reference{Kind: r.Kind, Platform: r.Platform}
			copy(ref.Target[:], r.Target)
			out = append(out, ref)
		}
		return nil
	})
	return out, err
}

// ExistingItems returns the paths among the given ones that are live files of the repository, with their sizes. In a transaction
// the rows are held against a concurrent removal until it ends.
func (s *Store) ExistingItems(ctx context.Context, tx meta.Tx, repoID int64, paths []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(paths) == 0 {
		return out, nil
	}
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		if tx != nil {
			rs, err := qs.OCILockExistingItems(ctx, q.OCILockExistingItemsParams{RepoID: repoID, Paths: paths})
			for _, r := range rs {
				out[r.Path] = r.Size.Int64
			}
			return err
		}
		rs, err := qs.OCIExistingItems(ctx, q.OCIExistingItemsParams{RepoID: repoID, Paths: paths})
		for _, r := range rs {
			out[r.Path] = r.Size.Int64
		}
		return err
	})
	return out, err
}

// TrashedOnly returns those of the paths whose file is in the trash can and that hold no live file, reading in the transaction when
// there is one.
func (s *Store) TrashedOnly(ctx context.Context, tx meta.Tx, repoID int64, paths []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(paths) == 0 {
		return out, nil
	}
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.PathsOnlyInTrash(ctx, q.PathsOnlyInTrashParams{RepoID: repoID, Paths: paths})
		for _, p := range rs {
			out[p] = true
		}
		return err
	})
	return out, err
}

// childCost is what one listed child of an index holds: its row, what the format makes of it and its part of the answer.
const childCost = 1 << 10

// TagViews reads the tags with the given version ids with the facts of their manifests and, for an index, its children, at most
// maxChildren of each tag and counted over all, in two statements however many packages the ids belong to, and one where no tag is an
// index. The children are charged to the request's memory by their count before they are read, outside a transaction.
func (s *Store) TagViews(ctx context.Context, versionIDs []int64, maxChildren int) ([]rows.TagView, error) {
	if len(versionIDs) == 0 {
		return nil, nil
	}
	var out []rows.TagView
	at := map[int64]int{}
	var counted int64
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		out, counted = out[:0], 0
		rs, err := qs.OCITagViews(ctx, versionIDs)
		if err != nil {
			return err
		}
		for _, r := range rs {
			v := rows.TagView{
				VersionID: r.VersionID, Tag: r.Tag, MediaType: r.MediaType, ArtifactType: r.ArtifactType, ConfigMediaType: r.ConfigMediaType,
				Image: r.Image, Size: r.Size,
				Sizes: rows.TagSize{
					ContentSize: r.ContentSize,
					Children:    r.Children, ChildrenStored: r.ChildrenStored, ChildrenSize: r.ChildrenSize,
					Platforms: r.Platforms, PlatformsStored: r.PlatformsStored, PlatformsSize: r.PlatformsSize,
				},
			}
			copy(v.Digest[:], r.Digest)
			at[v.VersionID] = len(out)
			counted += min(v.Sizes.Children, int64(maxChildren))
			out = append(out, v)
		}
		return nil
	})
	if err != nil || counted == 0 {
		return out, err
	}
	if err := workmem.Hold(ctx, childCost*counted); err != nil {
		return nil, err
	}
	read := int64(0)
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		for i := range out {
			out[i].Children = nil
		}
		children, err := qs.OCIChildPlatforms(ctx, q.OCIChildPlatformsParams{VersionIds: versionIDs, MaxChildren: rowLimit(maxChildren)})
		if err != nil {
			return err
		}
		for _, c := range children {
			i, ok := at[c.VersionID]
			if !ok {
				continue
			}
			child := rows.Child{Platform: c.Platform, Stored: c.Stored, MediaType: c.MediaType, Size: c.Size, ContentSize: c.ContentSize}
			copy(child.Digest[:], c.Digest)
			out[i].Children = append(out[i].Children, child)
		}
		read = int64(len(children))
		return nil
	})
	if err == nil {
		err = workmem.Hold(ctx, childCost*(read-counted)) // a tag moved to a larger index between the two reads
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// NamedLatest names, for each of the tags with the given version ids whose manifest is BuildKit's cache or that is a commit tag, the tags
// of its package row that are neither, the preferred first, at most limit each (OCINamedLatest): one statement for any number of tags.
func (s *Store) NamedLatest(ctx context.Context, versionIDs []int64, limit int) (map[int64][]string, error) {
	if len(versionIDs) == 0 || limit <= 0 {
		return nil, nil
	}
	out := map[int64][]string{}
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		clear(out)
		rs, err := qs.OCINamedLatest(ctx, q.OCINamedLatestParams{
			VersionIds: versionIDs, CacheType: manifest.MediaTypeBuildCacheConfig, PerPackage: int32(min(limit, 1000)), //nolint:gosec // bounded above
		})
		for _, r := range rs {
			out[r.VersionID] = append(out[r.VersionID], r.Version)
		}
		return err
	})
	return out, err
}

// StoredTags lists the tags a local repository serves of an image name, newest push first.
func (s *Store) StoredTags(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.OCIStoredTags(ctx, q.OCIStoredTagsParams{RepoID: repoID, Name: name, MaxRows: int32(min(max(limit, 0), math.MaxInt32))})
		return err
	})
	return out, err
}

func nilIfEmpty(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

// QueueBlobReads queues, in the transaction that commits a blob, the job oci-describe of every manifest of the name that names the blob
// as a configuration not read yet (R-OCI-040, Q-OCI-271), as a chart's content layer whose README and values are not read yet
// (R-OCI-042, Q-OCI-348), as a build cache's config not read yet (Q-OCI-5740) or as a layer it waits for (R-SIG-063). A data port without a queue queues nothing.
func (s *Store) QueueBlobReads(ctx context.Context, tx meta.Tx, repoID int64, name string, blob [32]byte) error {
	if s.o.Jobs == nil {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	waiting, err := qs.OCIConfigWaiting(ctx, q.OCIConfigWaitingParams{RepoID: repoID, Name: name, ConfigDigest: blob[:]})
	if err != nil {
		return err
	}
	charts, err := qs.OCIChartWaiting(ctx, q.OCIChartWaitingParams{RepoID: repoID, Name: name, ChartLayer: blob[:]})
	if err != nil {
		return err
	}
	caches, err := qs.OCICacheConfigWaiting(ctx, q.OCICacheConfigWaitingParams{RepoID: repoID, Name: name, CacheConfig: blob[:]})
	if err != nil {
		return err
	}
	layers, err := qs.OCILayersWaiting(ctx, q.OCILayersWaitingParams{RepoID: repoID, Name: name, Layer: blob[:]})
	if err != nil {
		return err
	}
	for _, d := range slices.Concat(waiting, charts, caches, layers) {
		if m, ok := digestOf(d); ok {
			if _, err := s.queueDescribe(ctx, tx, repoID, name, m, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

// rowLimit is a caller's bound as a statement's LIMIT.
func rowLimit(n int) int32 { return int32(min(max(n, 0), math.MaxInt32)) } //nolint:gosec // bounded here

// factsCost is what a full read of TagFacts holds for each byte of its JSON values: the row, what the format decodes of it and the
// answer.
const factsCost = 3

// TagFacts reads, for the tags with the given version ids, the facts of the manifests they point at and, of an index, of the first child
// in platform order that stands for the image (R-OCI-039, R-OCI-040), of their annotations the description alone; full adds the other
// annotations, the blobs and the configurations, reads what the repository holds of the first maxChildren children, which are the ones
// TagViews lists, and charges what it reads to the request's memory first, outside a transaction.
func (s *Store) TagFacts(ctx context.Context, versionIDs []int64, full bool, maxChildren int) ([]rows.TagFacts, error) {
	if len(versionIDs) == 0 {
		return nil, nil
	}
	var size int64
	if full {
		if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
			size, err = qs.OCITagFactsBytes(ctx, q.OCITagFactsBytesParams{VersionIds: versionIDs, MaxChildren: rowLimit(maxChildren)})
			return err
		}); err != nil {
			return nil, err
		}
		if err := workmem.Hold(ctx, factsCost*size); err != nil {
			return nil, err
		}
	}
	var out []rows.TagFacts
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		out = out[:0]
		rs, err := qs.OCITagFacts(ctx, q.OCITagFactsParams{VersionIds: versionIDs, WithFacts: full, MaxChildren: rowLimit(maxChildren)})
		if err != nil {
			return err
		}
		at := map[int64]int{}
		for _, r := range rs {
			f := rows.ManifestFacts{
				Platform: r.Platform, MediaType: r.MediaType, ArtifactType: r.ArtifactType, ConfigMediaType: r.ConfigMediaType,
				Image: r.Image, Annotations: r.Annotations,
				Blobs:       r.Blobs,
				ConfigFacts: r.ConfigFacts, ChartFiles: r.ChartFiles, ConfigStored: r.ConfigStored, ChartDeprecated: r.ChartDeprecated,
			}
			copy(f.Digest[:], r.Digest)
			if d, ok := digestOf(r.ConfigDigest); ok {
				f.ConfigDigest = &d
			}
			i, seen := at[r.VersionID]
			if !seen {
				i = len(out)
				at[r.VersionID] = i
				out = append(out, rows.TagFacts{VersionID: r.VersionID, RepoID: r.RepoID})
			}
			if r.Child {
				out[i].Children = append(out[i].Children, f)
			} else {
				out[i].Image = f
			}
		}
		return nil
	})
	if err == nil && full {
		err = workmem.Hold(ctx, factsCost*(factsBytes(out)-size)) // a tag moved to a larger manifest between the two reads
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// factsBytes are the bytes of the JSON values read of the tags' manifests.
func factsBytes(tags []rows.TagFacts) int64 {
	var n int
	for _, t := range tags {
		for _, m := range append(t.Children[:len(t.Children):len(t.Children)], t.Image) {
			n += len(m.Annotations) + len(m.Blobs) + len(m.ConfigFacts) + len(m.ChartFiles)
		}
	}
	return int64(n)
}
