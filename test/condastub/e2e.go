package condastub

import "github.com/guided-traffic/quader/internal/formats/conda/condatest"

// The channel of the e2e set conda (formats/conda.md R-CONDA-025): two versions of one generic noarch package, so that a client that
// installs the local's package, which asks for the older one, shows that it read both records of the name and chose by its depends.
const (
	// E2EChannel is the channel's name: a remote of the set names https://<stub>/<E2EChannel>/ as its upstream.
	E2EChannel = "e2e"
	// E2EDep is the name of the stub's package.
	E2EDep = "stub-dep"
)

// E2EVersions are the versions of E2EDep the channel serves, oldest first.
var E2EVersions = []string{"1.0.0", "2.0.0"}

// E2ESpec is the package of E2EDep at a version, as the channel serves it.
func E2ESpec(version string) condatest.Spec {
	return condatest.Spec{Name: E2EDep, Version: version, Build: "0", Paths: true}
}

// NewE2E makes the stub of the e2e set: the channel E2EChannel with every E2EVersions of E2EDep in noarch.
func NewE2E() *Server {
	s := New()
	specs := make([]condatest.Spec, 0, len(E2EVersions))
	for _, v := range E2EVersions {
		specs = append(specs, E2ESpec(v))
	}
	s.SetChannel(E2EChannel, Options{}, specs...)
	return s
}
