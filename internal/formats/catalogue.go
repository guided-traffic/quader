package formats

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// Catalogue is a remote adapter's view of its upstream for a person (remote-curation.md R-CUR-007, Q-CUR-12, Q-CUR-109): the browsing
// calls of the leaf ([discover.Catalogue]: CatalogueCaps, Search, Children, Package), which the catalogue's engine and the expansion of
// a bulk call without importing this package, and the call that names what a download of one version starts from. Every format with
// the class remote declares what its adapter answers in [Descriptor.Catalogue]; [CapabilitiesOf] finds the adapter's implementation as
// [RemoteCaps.Catalogue].
type Catalogue interface {
	discover.Catalogue
	VersionProber
}

// VersionProber is the call of the catalogue that the download queue's run makes (remote-curation.md R-CUR-011, Q-CUR-80): the five
// formats with a remote class implement it on their remote adapters ahead of the browsing calls, so that a download of one version runs
// before the catalogue is built; [CapabilitiesOf] finds it as [RemoteCaps.VersionProbe].
type VersionProber interface {
	// VersionProbe names what a download of one version starts from: the probe the queue's run hands to
	// [RemoteAdapter.ProbeContent] (R-CUR-011). It may read and store the version's documents through u, which in a run is the
	// worker's, never the catalogue's. ok is false when the upstream does not have the version.
	VersionProbe(ctx context.Context, u discover.Upstream, name, version string) (p Probe, ok bool, err error)
}

// IndexReader is an optional interface of a [RemoteAdapter] whose catalogue searches an index Quader holds of the upstream (Debian:
// formats/debian.md R-DEB-036, remote-curation.md Q-CUR-270): **Read the index** of a level the catalogue lists, the run of a queue row
// that names the level and no version. [CapabilitiesOf] finds it as [RemoteCaps.Index]; a format without it has no index to read.
type IndexReader interface {
	// IndexLevel checks a level's path for a read of its index and names the queue row's subject; ok is false for a path the format
	// reads no index of (a level too deep, a name its rule refuses).
	IndexLevel(path []string) (subject string, ok bool)
	// ReadIndex reads the index of the level a row's subject names through u, the run's upstream, whose fetches are the row's: the
	// documents the upstream's index holds are stored as a client's request would store them and read into what the catalogue
	// searches, so the row ends when the search finds them. files is how many index files the level has, parsed the number read anew,
	// bytes what their files weigh.
	ReadIndex(ctx context.Context, u discover.Upstream, subject string) (files, parsed int, bytes int64, err error)
}

// NameShapeError is the answer of a lookup whose name has no shape the format reads (remote-curation.md R-CUR-029, Q-CUR-276):
// 422 validation_failed on the field /name, whose detail names the shapes the lookup takes with an example of each. A well-formed name the
// upstream does not have stays a page that is not found (404 catalogue_not_found).
func NameShapeError(detail string) error {
	return errs.E(errs.Invalid, errs.CodeValidation, detail,
		errs.WithFields(errs.FieldError{Pointer: "/name", Code: errs.CodeValidation, Detail: detail}))
}

// CatalogueDeclaration is what a format with the class remote declares of its upstream catalogue (R-CUR-007), as it declares its
// probes: the calls its remote adapter answers and, for each it does not, one sentence why. The lookup by exact name (Package and
// VersionProbe) is the floor every such format declares; Register refuses a format with the class remote that declares no catalogue,
// declares a call and a reason for it, or neither. The screens read the declaration; a repository's own capabilities, which differ
// between the upstreams of one format, are [discover.CatalogueCaps].
type CatalogueDeclaration struct {
	// Lookup: the adapter answers Package and VersionProbe. Every format with the class remote declares it.
	Lookup bool
	// Search: the adapter answers Search for an upstream of the format, by the upstream or over an index Quader holds. NoSearch is
	// the reason it has none.
	Search   bool
	NoSearch string
	// Levels are the kinds of the levels above a package that Children lists, outermost first ("scope"; "suite", "component",
	// "architecture"). NoLevels is the reason the format has none.
	Levels   []string
	NoLevels string
}

// checkCatalogue holds a format with the class remote to a declaration of its upstream catalogue and of its version canon (R-CUR-006,
// R-CUR-007): the lookup, search and levels each declared or given a reason, never both, a canon, and a remote adapter that implements
// [Catalogue] (Q-CUR-109: the check lands with the five formats' catalogues). Whether each declared call answers is the kit's check 22.
// A format without the class declares neither, and so does one without package names: a lookup by exact name has nothing to look up
// (repositories-and-proxy.md Q-REPO-545, ADR-410).
func checkCatalogue(f Format, d Descriptor) error {
	c := d.Catalogue
	declared := c.Lookup || c.Search || len(c.Levels) > 0 || c.NoSearch != "" || c.NoLevels != ""
	switch {
	case !d.Supports(Remote):
		if declared {
			return fmt.Errorf("%q declares an upstream catalogue and has no class remote", d.ID)
		}
		return nil
	case !d.PackageNames:
		switch {
		case declared || d.VersionCanon != nil:
			return fmt.Errorf("%q has no package names and declares an upstream catalogue or a version canon: a lookup by exact name has nothing to look up (Q-REPO-545)", d.ID)
		case f.Remote() != nil && CapabilitiesOf(f).Remote.Catalogue != nil:
			return fmt.Errorf("%q has no package names and its remote adapter implements formats.Catalogue (Q-REPO-545)", d.ID)
		}
		return nil
	}
	switch {
	case !c.Lookup:
		return fmt.Errorf("%q has the class remote and declares no upstream catalogue: the lookup by exact name is the floor (R-CUR-007)", d.ID)
	case c.Search == (strings.TrimSpace(c.NoSearch) != ""):
		return fmt.Errorf("%q declares its catalogue's search and a reason it has none, or neither (R-CUR-007)", d.ID)
	case (len(c.Levels) > 0) == (strings.TrimSpace(c.NoLevels) != ""):
		return fmt.Errorf("%q declares its catalogue's levels and a reason it has none, or neither (R-CUR-007)", d.ID)
	case d.VersionCanon == nil:
		return fmt.Errorf("%q has the class remote and declares no version canon (R-CUR-006)", d.ID)
	case f.Remote() != nil && CapabilitiesOf(f).Remote.Catalogue == nil:
		return fmt.Errorf("%q has the class remote and its remote adapter does not implement formats.Catalogue (R-CUR-007, Q-CUR-109)", d.ID)
	}
	for _, l := range c.Levels {
		if strings.TrimSpace(l) == "" {
			return fmt.Errorf("%q declares a level of its catalogue without a name", d.ID)
		}
	}
	return nil
}

// ProbeFromPlan is the probe of one version from a mirror plan of its package (discover.Lister.MirrorPlan): the files of the items of
// that version, in the plan's order. ok is false when the plan has no item of the version. A format whose plan of a package reads
// one or two documents names a version's download with it (npm, NuGet, Debian; R-CUR-011).
func ProbeFromPlan(plan discover.Plan, version string) (Probe, bool) {
	p := Probe{Name: plan.Name, Version: version}
	for _, it := range plan.Items {
		if it.Version == version && len(p.Files) < ProbeFilesListed {
			p.Files = append(p.Files, Path{Path: it.Path})
		}
	}
	return p, len(p.Files) > 0
}

// UnreachedHost reports whether err is the lent upstream's refusal to send a request to target because the repository may not reach
// its address (remote-curation.md R-CUR-028): the host is neither the upstream's nor one of its extraHosts (foreign_host_denied), the
// address leaves an https upstream for cleartext (insecure_redirect), or the egress rules refuse it (egress_denied). Nothing was sent;
// host is the address's host, which the screen names.
//
// target is the address the format asked; nil for a document the engine addressed, whose refusal names the address in its cause.
func UnreachedHost(err error, target *url.URL) (host string, refused bool) {
	ee, ok := errs.As(err)
	if !ok {
		return "", false
	}
	switch ee.Code {
	case errs.CodeForeignHostDenied, errs.CodeInsecureRedirect, errs.CodeEgressDenied:
	default:
		return "", false
	}
	if target == nil {
		var named interface{ RefusedAddress() string }
		if errors.As(err, &named) {
			target, _ = url.Parse(named.RefusedAddress())
		}
	}
	if target == nil {
		return "", true
	}
	return strings.ToLower(target.Hostname()), true
}
