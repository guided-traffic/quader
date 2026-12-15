package maven

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

// Maven on an endpoint with exposure rules (R-MVN-024, R-EP-018, Q-MVN-21): the rules narrow packages `groupId:artifactId`, the paths of
// the layout and versions, the latter by globs and by a range of Maven's syntax read by the version leaf in Maven's order. The decision
// point decides a file, a base-version name and a snapshot version's document on its version with this range and the view adapter's
// pre-release (a qualifier below the release, every snapshot version); the documents keep only what the request's view exposes
// (readableFiles and plugins of documents.go, readableVersions and remotePlugins for the classes remote and virtual).

// groupAlone reports whether the refused read of a document is answered with its group's level alone (R-MVN-024, Q-MVN-53). The folder
// `<g>/<a>` is both the artifact `g:a` and the group `g.a`, and its document is decided as the artifact (Q-MVN-42). On an endpoint whose
// exposure hides that artifact the decision refuses it whatever the grants say; the document then lists the group's plugins the endpoint
// exposes and the caller may read, each decided on its own coordinate, and answers 404 when there is none. A snapshot version's folder has
// no group to fall back to.
func groupAlone(rq *formats.Request, d layout.Document, err error) bool {
	if errs.KindOf(err) != errs.NotFound || d.Group == "" || d.Snapshot.ArtifactID != "" || d.Artifact.ArtifactID == "" || !rq.Endpoint.Rules {
		return false
	}
	ev := rq.Endpoint.Exposure
	return ev == nil || !ev.Package(d.Artifact.GroupID+":"+d.Artifact.ArtifactID)
}

// authorizeDocument decides the read of a document on target (Q-MVN-42) and returns the levels the answer lists: d, or d without its
// artifact's level where the endpoint hides the artifact and the group's level answers alone (groupAlone).
func authorizeDocument(ctx context.Context, rq *formats.Request, d layout.Document, target formats.Target) (layout.Document, error) {
	err := rq.Host.Authorize(ctx, rq, target)
	if err != nil && groupAlone(rq, d, err) {
		d.Artifact, err = layout.Coordinates{}, nil
	}
	return d, err
}

// maxRangeBytes is the longest range a rule holds (R-EP-012).
const maxRangeBytes = 256

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes of a few bounds, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-MVN-024): Maven repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: packages and versions; Maven has no tags (R-MVN-024).
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true}
}

// ValidateRange checks the range of a rule: one range of Maven's syntax or several joined by commas, a union, as a dependency's version
// writes them (`[2.0,4.0)`, `(,1.5]`, `[1.2]`, `[1.0,2.0),[3.0,)`), each bound a Maven version, at most 256 bytes (Q-MVN-41).
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a version lies in a validated range by Maven's order, as a dependency's range holds it (RangeHolds); a range
// that does not parse admits nothing.
func (exposure) InRange(v, expr string) bool {
	if _, err := parseRange(expr); err != nil {
		return false
	}
	return (*Format)(nil).RangeHolds(expr, v) == formats.RangeHolds
}

// parseRange reads a rule's range: version.ParseConstraint, held to ranges alone with bounds that are versions. A plain version is
// refused: to Maven it is no range but the one version a dependency names, so a rule writes `[1.2]` for it or `[1.2,)` for a minimum.
func parseRange(expr string) (version.Constraint, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not a Maven version range: %s; write ranges as [2.0,4.0), (,1.5] or [1.2], several joined by commas, "+
			"at most %d bytes", expr, why, maxRangeBytes)
	}
	if len(expr) > maxRangeBytes {
		return version.Constraint{}, fail("it is too long")
	}
	c, err := version.ParseConstraint(expr)
	switch {
	case err != nil:
		return version.Constraint{}, fail(err.Error())
	case !c.IsRange():
		return version.Constraint{}, fail("a plain version is no range")
	}
	for _, r := range c.Ranges {
		for _, b := range []*version.Bound{r.Lower, r.Upper} {
			if b != nil && version.Check(b.Version) != nil {
				return version.Constraint{}, fail(fmt.Sprintf("the bound %q is no Maven version", b.Version))
			}
		}
	}
	return c, nil
}
