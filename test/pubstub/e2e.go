package pubstub

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
)

// The registry of the e2e set pub (formats/pub.md R-PUB-027, Q-PUB-32): one package of one version, which the package the set publishes
// depends on, so that dart pub fetches it through the remote member of the virtual repository. Its name is not the published package's, so
// no claim of the local member hides it (R-PUB-018).
const (
	E2ERegistry = "hosted"
	E2EPackage  = "e2e_hello"
	E2EVersion  = "1.0.0"
)

// E2EBody is the archive of E2EPackage: pubspec.yaml, README.md and lib/e2e_hello.dart of one line, under a kilobyte, the same bytes on
// every start.
func E2EBody() []byte { return pubtest.Archive(e2eSpec()) }

func e2eSpec() pubtest.Spec { return pubtest.Spec{Name: E2EPackage, Version: E2EVersion} }

// NewE2E makes the stub of the e2e set: the configuration's hosts and E2ERegistry with E2EPackage.
func NewE2E(cfg Config) *Server {
	s := NewWith(cfg)
	s.SetPackage(E2ERegistry, Package{Name: E2EPackage, Versions: []Version{
		{Version: E2EVersion, Body: E2EBody(), Pubspec: json.RawMessage(pubtest.JSON(e2eSpec()))},
	}})
	return s
}
