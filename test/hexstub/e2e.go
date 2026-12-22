package hexstub

import "github.com/guided-traffic/quader/internal/formats/hex/hextest"

// The repository of the e2e set hex (formats/hex.md R-HEX-027, Q-HEX-38): one package of one module that the package the set publishes
// depends on, so that Mix and rebar3 fetch it through the remote member of the virtual repository. Its one release names no publication
// time, so `mix hex.info` has none to print (Q-HEX-111). The control API replaces its tarball with other bytes under the same version, as
// hex.pm may replace a release within its first hour (Q-HEX-74), and puts it back.
const (
	E2ERepo    = "e2e"
	E2EPackage = "tiny"
	E2EVersion = "0.1.0"
)

// E2ESpec is the release the stub serves after its start and after a reset; E2EReplaced the one it serves after a replacement, the same
// name and version with other bytes. Each tarball is a few hundred bytes, the same bytes on every start.
func E2ESpec() hextest.Spec {
	return hextest.Spec{Name: E2EPackage, Version: E2EVersion, Note: "first", Description: "The test upstream's package."}
}

// E2EReplaced is E2ESpec with other bytes.
func E2EReplaced() hextest.Spec {
	s := E2ESpec()
	s.Note = "replaced"
	return s
}

// NewE2E makes the stub of the e2e set: E2ERepo with E2ESpec, answered on every host name, as the cluster names the stub by its Service,
// and the control API behind the token (empty turns it off). Its keys are made at its start; the control API hands out the root keys.
func NewE2E(control string) *Server {
	s := New()
	s.control = control
	s.Add(E2ERepo, Release{Spec: E2ESpec(), Undated: true})
	return s
}
