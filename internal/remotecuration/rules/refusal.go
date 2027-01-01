package rules

import (
	"errors"
	"net/url"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// RefusalKind says what a refusal refused (R-CUR-004, the event's member kind).
type RefusalKind string

// The kinds of a refusal.
const (
	// KindDocument: a package document, a version list or tag list, a version document.
	KindDocument RefusalKind = "document"
	// KindArtifact: a file of a version.
	KindArtifact RefusalKind = "artifact"
)

// Refusal is a refusal by the delivery rules of one remote repository (R-CUR-004): what the client's answer says and what the record
// of the refusal counts (the event remote.delivery.refused, the metric and the request list's entry). It travels as the cause of the
// client's error ([Refusal.Err]), so that whoever answers the client finds it ([RefusalOf]) and records it once, whatever the place
// that refused: before a fill, at the serve point or at a document.
type Refusal struct {
	RepoID int64
	Repo   qname.Repo
	// Name is the normalized package name; Version the version in the format's canon, "" for a refusal of the package whole. Both are
	// "" for a refusal of a format without package names, whose subject is Path (R-CUR-001, Q-REPO-545).
	Name, Version string
	Reason        rc.Reason
	Kind          RefusalKind
	// Path is the repository path the client asked for.
	Path string
}

// ByPath reports whether the refusal decided a file's path: a format without package names (R-CUR-001, Q-REPO-545), which has no
// request list to ask in.
func (r *Refusal) ByPath() bool { return r.Name == "" }

// Error renders the refusal for logs.
func (r *Refusal) Error() string {
	if r.ByPath() {
		return "rules: " + r.Path + " is not delivered by " + r.Repo.String() + " (" + string(r.Reason) + ")"
	}
	v := r.Version
	if v == "" {
		v = "any version"
	}
	return "rules: " + r.Name + " " + v + " is not delivered by " + r.Repo.String() + " (" + string(r.Reason) + ")"
}

// Page builds the address of a screen of the web interface from its route below a locale: the request's link builder's
// (formats.LinkBuilder.Page) or its resolved information's (httpserver.RequestInfo.Page), on the origin that serves the web interface
// (endpoints.md Q-EP-111).
type Page func(route string) string

// Text is the answer's text (R-CUR-004): the package, the version or "any version", the repository, the reason and where to ask. It
// names no rule's note and no other repository. The page to ask on is built by page; a nil page names its path alone, and a page that
// builds "" (an endpoint that names no page, endpoints.md Q-EP-112) leaves the sentence out. A refusal of a path names the path and
// no place to ask: a format without package names takes no request (Q-REPO-545).
func (r *Refusal) Text(page Page) string {
	if r.ByPath() {
		return r.sentence(r.Repo.String())
	}
	route := "projects/" + url.PathEscape(r.Repo.Project) + "/repositories/" + url.PathEscape(r.Repo.Key) + "/upstream?name=" +
		url.QueryEscape(r.Name)
	ask := qname.Page("", route)
	if page != nil {
		ask = page(route)
	}
	if ask == "" {
		return r.sentence(r.Repo.String())
	}
	return r.sentence(r.Repo.String()) + " Ask for it at " + ask + "."
}

// ForwardText is the answer's text for a caller of a Bastion (bastion.md R-BAS-114, Q-BAS-387): the package, the version and the
// reason, in "this repository". The repository that holds the rules may be a member of the virtual repository the caller addressed,
// and the page to ask on is one of this installation's web interface, which a Bastion does not serve.
func (r *Refusal) ForwardText() string { return r.sentence("this repository") }

func (r *Refusal) sentence(repo string) string {
	subject := r.Path
	if !r.ByPath() {
		v := r.Version
		if v == "" {
			v = "any version"
		}
		subject = r.Name + " " + v
	}
	why := "blocked by a rule of the repository."
	switch r.Reason {
	case rc.ReasonNotAllowed:
		why = "this repository delivers only what is allowed."
	case rc.ReasonOutsideRange:
		why = "outside the versions a rule of the repository allows."
	}
	return subject + " is not allowed in " + repo + ": " + why
}

// Err is the client's error of the refusal: Forbidden with the code not_allowed_in_repository and Cache-Control: no-store, the text of
// [Refusal.Text] (for a caller of a Bastion [Refusal.ForwardText]), the refusal its cause. Each format's WriteError renders it in its
// client's shape.
func (r *Refusal) Err(page Page) error {
	return errs.E(errs.Forbidden, errs.CodeNotAllowedInRepository, r.Text(page), errs.WithForwardDetail(r.ForwardText()),
		errs.WithHeader("Cache-Control", "no-store"), errs.WithCause(r))
}

// RefusalOf returns the refusal an error carries, if it is one of the rules.
func RefusalOf(err error) (*Refusal, bool) {
	var r *Refusal
	if errors.As(err, &r) {
		return r, true
	}
	return nil, false
}

// EventReason is the event's spelling of a reason: blocked, not_allowed or outside_range (the schema of remote.delivery.refused, the
// metric's label reason).
func EventReason(r rc.Reason) string {
	switch r {
	case rc.ReasonNotAllowed:
		return "not_allowed"
	case rc.ReasonOutsideRange:
		return "outside_range"
	}
	return "blocked"
}

// errPackageUnknown is the cause of a [FileUnknown] that names no package.
var errPackageUnknown = errors.New("rules: nothing read names the package of the file")

// IsPackageUnknown reports whether err is a [FileUnknown] of a file whose package is not known.
func IsPackageUnknown(err error) bool { return errors.Is(err, errPackageUnknown) }

// FileUnknown is the answer for a file of a remote no rule can be held against (R-DEB-036, R-RPM-016), by its subject: no index the
// repository read names its version, or for a file whose name does not say its package, or alone says it, its package. It is a 404 with Cache-Control: no-store, so the
// client asks again once the repository has read the index that lists the file. It is no refusal of the rules and is not recorded as one.
func FileUnknown(repo qname.Repo, f servefacts.Subject, path string) error {
	noStore := errs.WithHeader("Cache-Control", "no-store")
	name := f.Package
	if name == "" || f.ByName {
		return errs.E(errs.NotFound, errs.CodeNotFound,
			"The package of "+path+" is not known: no index "+repo.String()+" has read lists the file, and its delivery rules decide by the "+
				"package. Read the repository's index first.", noStore, errs.WithCause(errPackageUnknown))
	}
	return errs.E(errs.NotFound, errs.CodeNotFound,
		"The version of this file of "+name+" is not known: no index "+repo.String()+" has read lists it, and its delivery rules decide "+name+
			" by the version. Read the repository's index first.", noStore)
}
