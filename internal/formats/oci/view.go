package oci

import (
	"context"
	"encoding/hex"
	"maps"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/formats/oci/tagorder"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// The package screens of the format (R-OCI-031, R-API-029): an image name is a package and its tags are its versions, newest first by
// push time in a local repository and by fetch time in a remote one, whose tags the screens read from the cache entries (R-OCI-036).
// Per tag the screen shows the digest, the media type, the summed size and, for an index, its platforms with the digest and the size
// of each child, read from the rows of R-OCI-007; the version page adds the image's facts of R-OCI-039 and R-OCI-040 (view_facts.go).

// View returns the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

func viewPort(ports formats.DataPorts) (Store, error) {
	if ports != nil {
		if st, ok := ports.FormatData(ID).(Store); ok {
			return st, nil
		}
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "oci: the data port is not bound")
}

// Compare orders tags by the tag order of the format (Q-OCI-17): versions by their numbers, then the release before its variants
// before its pre-releases. A tag that is no version (`latest`, `main`, `sha-5ccfd1a`) is no version of the format, as a string that is no
// tag is not (Q-OCI-269): both sort before every version and among themselves by their bytes, as the contract asks; the lists order
// them by their time (api-and-ui.md R-API-029).
func (viewAdapter) Compare(a, b string) int {
	switch okA, okB := isVersion(a), isVersion(b); {
	case !okA && !okB:
		return strings.Compare(a, b)
	case !okA:
		return -1
	case !okB:
		return 1
	}
	return tagorder.Compare(a, b)
}

// isVersion reports whether a string is a tag the tag order ranks as a version.
func isVersion(tag string) bool {
	_, ok := tagorder.Parse(tag)
	return ok && ValidTag(tag)
}

// SortKey is the stored key of Compare's order (Q-API-429): a string that is no version first, then the key of the tag order. A remote
// repository's tags are cache entries whose key PostgreSQL derives from the tag (oci_tag_sort_key, migrations 00116 and 00123); both give
// the same bytes for every tag, which the listing test of R-OCI-036 checks.
func (viewAdapter) SortKey(tag string) []byte {
	return versionkey.Of(tagorder.Key(tag), isVersion(tag), tag)
}

// Prerelease is the tag order's pre-release (Q-OCI-270): a tag that is a version whose suffix starts with alpha, beta, rc, pre or dev and
// continues with digits and dots only (`2.0.0-rc.1`, `v3.1-beta2`), the rank below a release and its variants, and the same answer the
// mirror's tag selection excludes by default. A variant (`1.25-alpine`) and a tag that is no version (`latest`) are none. PostgreSQL
// answers the same for a remote repository's tags (oci_tag_prerelease, migration 00126), which the listing test of R-OCI-036 checks.
func (viewAdapter) Prerelease(tag string) bool {
	return isVersion(tag) && tagorder.Prerelease(tag)
}

// Stored lists the tags a local repository serves of an image name, newest push first, for the exposure check of an endpoint. A remote
// repository answers none here: its tag documents are metadata entries and own no version row (Q-OCI-34, Q-OCI-121); the package screens
// list them from the cache entries (R-OCI-036, Q-OCI-215) and the exposure check does not read the cache.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := viewPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	tags, err := st.StoredTags(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: tags}, err
}

// Withheld returns none: a manifest a backup's replay withholds lies in the trash can with its tags (R-OCI-033).
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the tags whose image description of the annotations (the tag's manifest's, else an index's first platform's, R-OCI-039)
// contains the text; the labels are never searched (Q-OCI-273), and an image has no keywords.
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	if f.Text == "" || len(f.Repos) == 0 {
		return nil, nil
	}
	st, err := viewPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewFind(ctx, f.Repos, f.Text, limit+1)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// Describe reads, for tags, the facts of the manifests they point at, in a few statements however many packages the page holds. The
// summary the package list asks for is the description of the image's annotations (R-OCI-039); the details ask for the metadata of a
// version:
//
//	digest, mediaType, size (the summed size of the config and the layers; of an index, of its children), artifactType (the
//	manifest's own, else its config's media type), kind (R-OCI-041) and, for an index, platforms: one object per child with platform,
//	digest, mediaType and size, of at most maxPlatforms children, with the number of the others (platformsMore).
//
// The version page asks for the facts as well (formats.ViewFacts): the image's facts of its annotations, every held manifest's blobs,
// and, as content of the config blobs, the configurations and the facts of the labels (describeFacts). A tag the repository holds no
// recorded manifest for is absent from the answer.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	if len(vs) == 0 || (!want.Has(formats.ViewDetails) && !want.Has(formats.ViewSummary)) {
		return map[formats.VersionID]formats.ViewData{}, nil
	}
	st, err := viewPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(vs))
	names := make(map[int64]string, len(vs))
	for i, v := range vs {
		ids[i] = int64(v.ID)
		names[int64(v.ID)] = v.Package
	}
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	if want.Has(formats.ViewDetails) {
		views, err := st.TagViews(ctx, ids, maxPlatforms)
		if err != nil {
			return nil, err
		}
		for _, tv := range views {
			out[formats.VersionID(tv.VersionID)] = formats.ViewData{Metadata: tagMetadata(tv)}
		}
		if want.Has(formats.ViewDetails | formats.ViewFacts) {
			if err := earlierImages(ctx, st, ids, out); err != nil {
				return nil, err
			}
		}
	}
	// The blobs and the configurations: for the version's page, and for the README of a Helm chart, read from its content layer.
	page := want.Has(formats.ViewDetails | formats.ViewFacts)
	full := page || want.Has(formats.ViewReadme)
	if !want.Has(formats.ViewSummary) && !full {
		return out, nil
	}
	children := 1 // the one that stands for the image
	if page {
		children = maxPlatforms
	}
	facts, err := st.TagFacts(ctx, ids, full, children)
	if err != nil {
		return nil, err
	}
	for _, tf := range facts {
		id := formats.VersionID(tf.VersionID)
		d, held := out[id]
		describeFacts(&d, names[tf.VersionID], tf, want)
		chartDocs(ctx, st, &d, names[tf.VersionID], tf, want)
		// A summary carries the description and the kind; a tag whose manifest is not recorded is no data.
		if held || d.Description != "" || d.Metadata != nil {
			out[id] = d
		}
	}
	return out, nil
}

var _ formats.DeprecationFinder = (*Format)(nil)

// DeprecatedVersions implements [formats.DeprecationFinder]: the tags of the repositories whose Helm chart's Chart.yaml says it is
// deprecated (R-API-085), which the filter `deprecated` of the package list reads. An image has no deprecation; a chart's is set by the
// chart that is pushed, never through the management operation, so the format has no [formats.Deprecator].
func (*Format) DeprecatedVersions(ctx context.Context, ports formats.DataPorts, repos []string, limit int) ([]formats.VersionID, error) {
	st, err := viewPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewDeprecated(ctx, repos, limit+1)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

var _ formats.ViewSizer = (*Format)(nil)

// ViewSizes implements [formats.ViewSizer]: the size of a tag, as the package screens show it for the version, is the size of its
// image, not of the tag's file, which is the manifest document (R-OCI-031, Q-OCI-130, Q-OCI-221). An image manifest names the size of
// its config and layers, so its size is known once the manifest is; an index's is the sum over the platforms the repository holds,
// partial while some are missing and not known while none is (imageSize). One read answers for all the tags asked for, and for no
// other id. A tag with no recorded manifest is absent.
func (*Format) ViewSizes(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion) (map[formats.VersionID]formats.ViewSize, error) {
	if len(vs) == 0 {
		return map[formats.VersionID]formats.ViewSize{}, nil
	}
	st, err := viewPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(vs))
	asked := make(map[int64]bool, len(vs))
	for i, v := range vs {
		ids[i] = int64(v.ID)
		asked[int64(v.ID)] = true
	}
	sizes, err := st.TagSizes(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[formats.VersionID]formats.ViewSize, len(sizes))
	for id, ts := range sizes {
		if asked[id] {
			out[formats.VersionID(id)] = imageSize(ts)
		}
	}
	return out, nil
}

// imageSize is the size of a tag's image as the screens show it (Q-OCI-221). An image manifest's is the config and the layers it
// names: the manifest states them and its digest fixes them, so the size is known whether the layers are stored or not. An index's is
// the sum over the images of its platforms that the repository holds: all of them in a local repository, those a client fetched in a
// remote one. While some are missing the sum is partial; while none is, the size is not known. Attestation manifests (the platform
// unknown/unknown) are left out of the count, because a pull of a platform never fetches them; an index that names nothing else is
// counted over all its children.
func imageSize(ts rows.TagSize) formats.ViewSize {
	if ts.Children == 0 {
		return formats.ViewSize{Bytes: max(ts.ContentSize, 0)}
	}
	total, stored, size := ts.Platforms, ts.PlatformsStored, ts.PlatformsSize
	if total == 0 {
		total, stored, size = ts.Children, ts.ChildrenStored, ts.ChildrenSize
	}
	switch {
	case stored == 0:
		return formats.ViewSize{Unknown: true}
	case stored < total:
		return formats.ViewSize{Bytes: max(size, 0), Partial: true}
	}
	return formats.ViewSize{Bytes: max(size, 0)}
}

func tagMetadata(tv rows.TagView) map[string]any {
	md := map[string]any{
		"digest":    "sha256:" + hex.EncodeToString(tv.Digest[:]),
		"mediaType": tv.MediaType,
	}
	// The size of the image follows the version's (imageSize): absent while it is not known, with sizePartial while it counts only
	// the platforms the repository holds.
	if size := imageSize(tv.Sizes); !size.Unknown {
		md["size"] = size.Bytes
		if size.Partial {
			md["sizePartial"] = true
		}
	}
	if tv.ArtifactType != "" {
		md["artifactType"] = tv.ArtifactType
	}
	setKind(md, tv.MediaType, tv.ArtifactType, tv.ConfigMediaType, tv.Image)
	if len(tv.Children) == 0 {
		return md
	}
	children := tv.Children // in platform order, as the statement read them
	platforms := make([]map[string]any, 0, len(children))
	var attestations []map[string]any
	for _, c := range children {
		p := map[string]any{"platform": c.Platform, "digest": "sha256:" + hex.EncodeToString(c.Digest[:]), "stored": c.Stored}
		if c.Stored {
			// A platform the repository does not hold has no media type or size it could state (Q-OCI-221).
			p["mediaType"], p["size"] = c.MediaType, c.ContentSize
		}
		if c.Platform == rows.AttestationPlatform {
			// BuildKit's attestation entries are no platform: they stand at the image with its attestations (signatures.md R-SIG-024).
			delete(p, "platform")
			attestations = append(attestations, p)
			continue
		}
		platforms = append(platforms, p)
	}
	md["platforms"] = platforms
	if len(attestations) > 0 {
		md["attestations"] = attestations
	}
	if more := tv.Sizes.Platforms - int64(len(platforms)); more > 0 {
		md["platformsMore"], md["platformsStored"] = more, tv.Sizes.PlatformsStored
	}
	if more := tv.Sizes.Children - tv.Sizes.Platforms - int64(len(attestations)); more > 0 {
		md["attestationsMore"] = more
	}
	return md
}

// maxPlatforms bounds the children of an index that the details and the version page read of one tag (Q-OCI-86080): the platforms in
// their order, then the attestation entries; platformsMore and attestationsMore count the others.
const maxPlatforms = 100

// maxEarlier bounds the earlier images of a tag its version page reads (R-OCI-058); earlierCount names them all.
const maxEarlier = 100

// earlierImages adds to the version page of each tag the manifests it named before and the repository still holds (R-OCI-058):
// `earlier`, newest first, at most maxEarlier, each with replacedAt, replacedBy (absent for no principal), digest, size (absent while
// not known), platforms (at most maxPlatforms, platformsMore counts the others) and keptUntil (absent while a tag names it), and
// `earlierCount`. A tag never moved, and a remote's tag, gets neither. A caller who is not told who uploaded reads the list without replacedBy: the replacement was the next image's push.
func earlierImages(ctx context.Context, st Store, ids []int64, out map[formats.VersionID]formats.ViewData) error {
	got, err := st.EarlierImages(ctx, ids, maxEarlier, maxPlatforms)
	if err != nil {
		return err
	}
	for id, e := range got {
		d, ok := out[formats.VersionID(id)]
		if !ok || len(e.Images) == 0 {
			continue
		}
		list, outside := make([]map[string]any, len(e.Images)), make([]map[string]any, len(e.Images))
		for i, im := range e.Images {
			m := map[string]any{
				"replacedAt": im.ReplacedAt.UTC().Format(time.RFC3339), "digest": "sha256:" + hex.EncodeToString(im.Digest[:]),
				"platforms": append([]string{}, im.Platforms...),
			}
			if size := imageSize(im.Size); !size.Unknown {
				m["size"] = size.Bytes
			}
			if im.MorePlatforms > 0 {
				m["platformsMore"] = im.MorePlatforms
			}
			if im.KeptUntil != nil {
				m["keptUntil"] = im.KeptUntil.UTC().Format(time.RFC3339)
			}
			outside[i] = maps.Clone(m)
			if im.ReplacedBy != "" {
				m["replacedBy"] = im.ReplacedBy
			}
			list[i] = m
		}
		d.Metadata["earlier"], d.Metadata["earlierCount"] = list, e.Total
		d.OutsideMetadata = map[string]any{"earlier": outside}
		out[formats.VersionID(id)] = d
	}
	return nil
}

const maxInt64 = int64(^uint64(0) >> 1)
