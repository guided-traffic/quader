package rubygemsstub

import (
	"bytes"
	"context"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/marshal"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The gem of the e2e set rubygems (formats/rubygems.md R-GEMS-028, Q-GEMS-33): one version of one file, which the gem the set pushes
// depends on, so that Bundler fetches it through the remote member of the virtual repository. Its name is not the pushed gems', so no
// claim of the local member hides it.
const (
	E2EGem     = "e2e-hello"
	E2EVersion = "1.0.0"
)

// E2EBody is the .gem of E2EGem: its specification and lib/e2e-hello.rb of one line, about 4 KB, the same bytes on every start; gem and
// Bundler install it.
func E2EBody() []byte {
	return gemtest.Gem(gemtest.Spec{Name: E2EGem, Version: E2EVersion, Lib: "module E2EHello; end\n"})
}

// NewE2E makes the stub of the e2e set: the configuration's hosts with E2EGem published, its .rz written from its specification as
// rubygems.org serves one, which Bundler loads when it falls back to the classic index (a remote passes the upstream's .rz through,
// R-GEMS-006).
func NewE2E(cfg Config) *Server {
	body := E2EBody()
	g, err := gemfile.Read(context.Background(), bytes.NewReader(body), untrusted.DefaultLimits())
	if err != nil {
		panic("rubygemsstub: the e2e gem does not read: " + err.Error())
	}
	s := NewWith(cfg)
	s.Publish(E2EGem, Version{Version: E2EVersion, Body: body, RZ: marshal.SpecRZ(g.Spec)})
	return s
}
