package formattest

import (
	"github.com/guided-traffic/quader/internal/formats"
)

// CheckExposure is check 29 (endpoints.md R-EP-012, R-EP-018): a format whose exposure adapter narrows versions accepts every range of
// the fixture and refuses every refused text (ValidateRange), places each version of a range inside or outside it as the fixture says
// (InRange), admits nothing by a refused text, and every version a range admits is a version of the format to the catalog's versioning,
// whose pre-release answer the decision point asks: a version it calls none would be refused by every rule whatever its range says. A
// format whose adapter narrows no versions gives no fixture. In process, bytes, microseconds.
const CheckExposure Check = 29

// ExposureFixture is the fixture of check 29: ranges of the format's syntax with versions inside and outside each, and texts the
// syntax refuses; and of check 35's local class: the documents of the View fixture's package and the version an endpoint's rule hides.
type ExposureFixture struct {
	Ranges []ExposureRange
	// Refused are texts ValidateRange refuses.
	Refused []string
	// Documents are the escaped request paths of every document of the local class that names the View fixture's package's versions (a
	// package document, a version list, a latest pointer, a tag list, a registration): check 35 serves each over the View fixture's seed
	// on an endpoint whose rule hides Hidden.
	Documents []string
	// Hidden is the version of the View fixture check 35's rule hides, best its newest, so that a pointer to the newest version is held
	// too. The check reads a body for it as text, so it is chosen not to occur in the documents otherwise (no other version or digest
	// contains it).
	Hidden string
	// Remote is check 35's own case of the remote class, for a document whose text names the Delivery fixture's Refused version where it
	// names no version (a registration page's address names its bounds): nil serves the Delivery fixture's documents alone.
	Remote *ExposedRemote
	// Seed stores what the local class's Documents need after the View fixture's seed, a generated index the kit's Host does not build
	// (RPM's repomd.xml and its files); nil for nothing.
	Seed func(h *Host) error
	// Reach reads what a client learns of the versions from a document check 35 serves, for a format whose document names them only in
	// a file it links to (RPM's repomd.xml names its primary by its digest, compressed): given the document's path and body and a GET on
	// the same repository and endpoint, the text that names the versions. Nil reads the document's body as that text.
	Reach func(path string, doc []byte, get func(path string) (*Response, error)) (string, error)
	// Virtual is check 35's case of the virtual class for a format whose virtual repository's documents no core merge serves (the
	// format skips CheckMerge, RPM's index build merges them): nil asks the Merge fixture for a case with a Hidden version.
	Virtual *ExposedVirtual
}

// ExposedVirtual is a virtual repository of check 35 whose documents the format builds itself: what it stores before a request, the
// package's versions its documents list, the documents check 35 serves and the version the endpoint's rule hides, chosen so that no
// document names it otherwise.
type ExposedVirtual struct {
	// Edit changes the Host's options of the virtual repository, for a format whose documents are merged from its members at the request
	// (apk's indexes): its members and the resolver that plans them; nil for none.
	Edit      func(o *HostOptions)
	Seed      func(h *Host) error
	Package   string
	Versions  []string
	Documents []string
	Hidden    string
}

// ExposedRemote is a remote repository of check 35 beside the Delivery fixture's: its upstream, the package's versions there, the
// documents of the package check 35 serves, and the version the endpoint's rule hides, chosen so that no document names it otherwise.
type ExposedRemote struct {
	// Upstream is the remote repository's remote.url; Remote returns its fake upstream, a new one for every request.
	Upstream string
	Remote   func() *MemRemote
	// Seed stores what the remote holds before a request, nil for nothing.
	Seed func(h *Host) error
	// Package is the normalized name, Versions every version the upstream lists of it.
	Package  string
	Versions []string
	// Documents are the escaped request paths of the package's documents; Hidden is the version of Versions the rule hides.
	Documents []string
	Hidden    string
}

// ExposureRange is one range of check 29 and versions of the format inside and outside it.
type ExposureRange struct {
	Range   string
	In, Out []string
}

// exposure is check 29.
func (r *run) exposure() {
	x := r.f.Exposure()
	narrows := x != nil && x.Dimensions().Versions
	fx := r.fx.Exposure
	switch {
	case !narrows && fx != nil:
		r.failf("the fixture has an exposure fixture and the format's exposure adapter narrows no versions: drop it, or declare Versions")
		return
	case !narrows:
		return
	case fx == nil || len(fx.Ranges) == 0 || len(fx.Refused) == 0:
		r.failf("the format's exposure rules narrow versions and the fixture names no ranges with versions and no refused texts (Fixture.Exposure)")
		return
	}
	versioning := formats.CatalogEntry(r.f).Exposure.Versioning
	for _, c := range fx.Ranges {
		if err := x.ValidateRange(c.Range); err != nil {
			r.failf("ValidateRange(%q) refuses a range of the fixture: %v", c.Range, err)
		}
		if len(c.In) == 0 || len(c.Out) == 0 {
			r.failf("the range %q names no version inside it or none outside it", c.Range)
		}
		for _, v := range c.In {
			if !x.InRange(v, c.Range) {
				r.failf("InRange(%q, %q) is false; the fixture places the version inside the range", v, c.Range)
			}
			if versioning != nil {
				if _, ok := versioning.Prerelease(v); !ok {
					r.failf("the range %q admits %q, which the catalog's versioning calls no version of the format: the decision point refuses it whatever a rule says", c.Range, v)
				}
			}
			for _, bad := range fx.Refused {
				if x.InRange(v, bad) {
					r.failf("InRange(%q, %q) is true for a text ValidateRange refuses; a range that does not parse admits nothing", v, bad)
				}
			}
		}
		for _, v := range c.Out {
			if x.InRange(v, c.Range) {
				r.failf("InRange(%q, %q) is true; the fixture places the version outside the range", v, c.Range)
			}
		}
	}
	for _, bad := range fx.Refused {
		if x.ValidateRange(bad) == nil {
			r.failf("ValidateRange(%q) accepts a text the fixture says the format's syntax refuses", bad)
		}
	}
}
