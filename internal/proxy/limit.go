package proxy

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// The size limit of an item (repositories-and-proxy.md R-REPO-040, Q-REPO-742). A document's is the smallest of the repository's, the
// installation's and the format's, since the replica reads a document into its memory; an artifact's is the repository's, else the
// installation's, since it streams through the spool.

// limitSource is whose limit an item met.
type limitSource int

const (
	limitNone         limitSource = iota
	limitRepository               // limits.maxMetadataBytes or limits.maxArtifactBytes of the repository
	limitInstallation             // proxy.max_metadata_bytes or proxy.max_artifact_bytes
	limitFormat                   // the bound of the code that reads the document (Descriptor.MaxDocumentBytes, a Get's Max)
)

// sizeLimit is the limit of an item and whose it is; 0 bytes is none.
type sizeLimit struct {
	bytes int64
	of    limitSource
}

// tighten is the smaller of l and the limit v of the source of; a v of 0 or less is none, and at the same size l stays.
func (l sizeLimit) tighten(v int64, of limitSource) sizeLimit {
	if v > 0 && (l.bytes <= 0 || v < l.bytes) {
		return sizeLimit{bytes: v, of: of}
	}
	return l
}

// sizeLimit is the effective size limit of the fetch's item (R-REPO-040).
func (f *fetcher) sizeLimit() sizeLimit {
	c, own := f.e.o.Config, f.rq.Remote.Settings.Limits
	if f.rq.Kind == Artifact {
		if own.MaxArtifactBytes != nil {
			return sizeLimit{bytes: *own.MaxArtifactBytes, of: limitRepository}
		}
		return sizeLimit{bytes: int64(c.MaxArtifactBytes), of: limitInstallation}
	}
	l := sizeLimit{}.tighten(f.rq.MaxBytes, limitFormat).tighten(int64(c.MaxMetadataBytes), limitInstallation)
	if own.MaxMetadataBytes != nil {
		l = l.tighten(*own.MaxMetadataBytes, limitRepository)
	}
	return l
}

// limit is [fetcher.sizeLimit] in bytes.
func (f *fetcher) limit() int64 { return f.sizeLimit().bytes }

// tooLarge is the refusal of the fetch's item above its limit: 502 upstream_item_too_large, final. size is the length the answer
// announced, -1 for one whose bytes crossed the limit while they were read.
func (f *fetcher) tooLarge(size int64) error {
	x := Exchange{Step: remotecuration.StepBody, Address: addressOf(f.target0())}
	return withExchange(f.sizeLimit().refusal(f.rq.Remote, f.rq.Kind == Artifact, size), x)
}

// refusal is the error of an item of size bytes above l (-1: of unknown size). It names the limit that applied, its value and who raises
// it. A document's carries the bound's mark, which a screen words (remote-curation.md R-CUR-034); an artifact's carries
// none, since the screens word its code.
func (l sizeLimit) refusal(rem Remote, artifact bool, size int64) *errs.Error {
	head := "The upstream item is larger than the limit of " + rem.Repo.Name.String() + ": "
	value := strconv.FormatInt(l.bytes, 10) + " bytes"
	repoKey, sysKey := "limits.maxMetadataBytes", "proxy.max_metadata_bytes"
	if artifact {
		repoKey, sysKey = "limits.maxArtifactBytes", "proxy.max_artifact_bytes"
	}
	var why string
	key := errs.BoundUpstreamDocumentBytes
	switch l.of {
	case limitRepository:
		why, key = value+", its "+repoKey+", which a Maintainer or Owner of the repository raises.", errs.BoundRepositoryDocumentBytes
	case limitInstallation:
		why, key = value+", the installation's "+sysKey+", which an operator raises.", errs.BoundInstallationDocumentBytes
		if artifact {
			why = value + ", the installation's " + sysKey + ", which the repository's own " + repoKey + " overrides."
		}
	default:
		why = value + ", the most Quader reads of this document, which no setting raises."
	}
	if artifact {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, head+why)
	}
	if size <= l.bytes {
		size = l.bytes + 1 // the byte that crossed the limit; what the item has beyond it was not read
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, head+why, errs.WithBound(key, l.bytes, size))
}
