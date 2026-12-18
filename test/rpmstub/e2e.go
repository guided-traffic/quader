package rpmstub

import (
	_ "embed"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest/rpmtree"
)

// The tree of the e2e set rpm (formats/rpm.md R-RPM-032, Q-RPM-35): one root that a local repository of folder depth 2 holds as well, so
// that a virtual repository over both serves one root with both packages, and the two packages of e2e/make-packages.sh, built by rpmbuild
// so that dnf, dnf5 and zypper install them. Each installs /usr/bin/<name>, which prints Line(<name>).
const (
	E2ERoot   = "el10/noarch"
	E2ELocal  = "quader-e2e-local"
	E2ERemote = "quader-e2e-remote"
	// E2EVersion is the packages' <version>-<release>.
	E2EVersion = "1.0-1"
)

var (
	//go:embed e2e/quader-e2e-local-1.0-1.noarch.rpm
	e2eLocal []byte
	//go:embed e2e/quader-e2e-remote-1.0-1.noarch.rpm
	e2eRemote []byte
)

// E2EFile is the file name of a package of the set.
func E2EFile(name string) string { return name + "-" + E2EVersion + ".noarch.rpm" }

// E2EPackage is the bytes of a package of the set: E2ELocal, which the set publishes, or E2ERemote, which the stub serves.
func E2EPackage(name string) []byte {
	switch name {
	case E2ELocal:
		return e2eLocal
	case E2ERemote:
		return e2eRemote
	}
	return nil
}

// Line is what the program a package of the set installs prints.
func Line(name string) string { return "hello from " + name + " " + E2EVersion }

// NewE2E makes the stub of the e2e set: E2ERoot with E2ERemote below Packages/, signed with its key a, and the control API behind the
// token (empty turns it off).
func NewE2E(control string) (*Server, error) {
	return newServer(E2ERoot, []rpmtree.Package{{Href: "Packages/" + E2EFile(E2ERemote), Body: e2eRemote}}, control)
}
