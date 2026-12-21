package cranstub

import "github.com/guided-traffic/quader/internal/formats/cran/crantest"

// The repository of the e2e set cran (formats/cran.md R-CRAN-028, Q-CRAN-36): one root with one source package of one R function,
// which the package the set uploads imports, so that R, renv and pak fetch it through the remote member of the virtual repository. Its
// name is not the uploaded package's, so no claim of the local member hides it (R-CRAN-020).
const (
	E2ERoot    = "cran"
	E2EPackage = "tinystub"
	E2EVersion = "0.2.0"
)

// E2ESpec is the source package of E2EPackage, a few hundred bytes, the same bytes on every start; R installs it.
func E2ESpec() crantest.Spec { return crantest.Source(E2EPackage, E2EVersion) }

// NewE2E makes the stub of the e2e set: E2ERoot with E2EPackage, answered on every host name, as the cluster names the stub by its
// Service.
func NewE2E() *Server {
	s := New()
	s.anyHost = true
	s.SetRoot(E2ERoot, Options{}, Root{Current: []crantest.Spec{E2ESpec()}})
	return s
}
