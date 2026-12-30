package formats

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/authz"
)

// ContentAsDocument declares a route that reads stored content as a document of its package ([Route.ContentAsDocument]): its reads are
// decided as the route's kind says although their target is a path the format classifies as [Content] (architecture.md R-ARCH-008,
// Q-ARCH-140600). The zero value declares nothing.
type ContentAsDocument struct {
	What    string // what the route reads and answers, e.g. "the list of a manifest's referrers"
	Decided string // the requirement or decision of the spec that makes it a document, e.g. "Q-OCI-140"
}

// Declared reports whether the route declares anything.
func (c ContentAsDocument) Declared() bool { return c != ContentAsDocument{} }

// ReadsContent reports whether a request on the route r that names path reads stored content: every request of a Download route, and one of
// a Metadata, Computed or Volatile route whose path classify places as [Content], unless the route declares [Route.ContentAsDocument]. A
// nil classify, of a format that is not registered, leaves the route's kind.
func ReadsContent(r *Route, path string, classify func(Path) PathInfo) bool {
	switch {
	case r == nil:
		return false
	case r.Kind == Download:
		return true
	case r.Kind != Metadata && r.Kind != Computed && r.Kind != Volatile:
		return false
	case path == "" || classify == nil || r.ContentAsDocument.Declared():
		return false
	}
	return classify(Path{Path: path}).Kind == Content
}

// NeedsArtifactRead reports whether what a request on the route r is handed at path needs an allowed read asked as an artifact first: a path
// that reads stored content (ReadsContent) on a route that is no Download, whose own coarse check asked no artifact. The host and the kit
// ask it where stored content leaves the store (architecture.md Q-ARCH-149870).
func NeedsArtifactRead(r *Route, path string, classify func(Path) PathInfo) bool {
	return r != nil && r.Kind != Download && ReadsContent(r, path, classify)
}

// DecisionKind is the request kind the decision point is asked with for a target on the route r: the route's own, raised to
// [KindArtifact] for a read whose target names stored content (ReadsContent, architecture.md Q-ARCH-140600). A target of the wiki part
// and one that asks no read keep the route's kind. classify is the [Format.Classify] of the format of the repository decided.
func DecisionKind(r *Route, t Target, classify func(Path) PathInfo) RequestKind {
	read := len(t.Actions) == 0 || slices.Contains(t.Actions, ActionRead)
	if read && t.Part != authz.PartWiki && ReadsContent(r, t.Path, classify) {
		return KindArtifact
	}
	return r.Kind.RequestKind()
}

// specID is the form of a requirement's or a decision's identifier in the spec.
var specID = regexp.MustCompile(`^[RQ]-[A-Z0-9]+-[0-9]+$`)

// checkContentAsDocument refuses a declaration that a route reads content as a document (Q-ARCH-140600) on a route that serves content
// or writes, and one that does not name what it reads and the requirement or decision that allows it: a declaration is a reviewed act.
func checkContentAsDocument(d Descriptor, r *Route) error {
	c := r.ContentAsDocument
	switch {
	case !c.Declared():
		return nil
	case r.Method != http.MethodGet || r.Kind != Metadata && r.Kind != Computed && r.Kind != Volatile:
		return fmt.Errorf("%q: route %q (%s %s) declares that it reads content as a document, which only a GET of the kind metadata, computed or volatile can (Q-ARCH-140600)", d.ID, r.Name, r.Method, r.Kind)
	case strings.TrimSpace(c.What) == "" || !specID.MatchString(c.Decided):
		return fmt.Errorf("%q: route %q declares that it reads content as a document without saying what it reads and the requirement or decision that allows it (Q-ARCH-140600)", d.ID, r.Name)
	}
	return nil
}
