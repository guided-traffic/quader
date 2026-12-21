package vsxstub

import "github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"

// The registry of the e2e set vsx (formats/vsx.md R-VSX-026, Q-VSX-24): one extension in two versions, so that an install takes the
// newer and a pin the older, and one extension of a publisher the set blocks with a delivery rule. Every version is signed, as Open VSX
// signs what it publishes, and was published long before any minimum release age (R-VSX-022), so the remote's default of 7 days in the
// field holds nothing back. Each .vsix is vsxtest.VSIX's, about 1.2 KB.
const (
	E2ERegistry = "e2e"
	// E2ENamespace is the extension's publisher.
	E2ENamespace = "acme"
	// E2EName is the extension's name.
	E2EName = "hello"
	// E2EOld is the older version of the extension, the one a pin takes.
	E2EOld = "0.9.0"
	// E2ENew is the newer version of the extension, the one an install takes.
	E2ENew = "1.0.0"
	// E2EBlockedNamespace is the publisher the set blocks.
	E2EBlockedNamespace = "badpub"
	// E2EBlockedName is the blocked publisher's one extension.
	E2EBlockedName = "tool"
	// e2eKeySeed is the seed of the key that signs every version (vsxtest.NewKey).
	e2eKeySeed = 26
)

// E2ESpecs are the versions the registry holds, oldest first.
func E2ESpecs() []vsxtest.Spec {
	return []vsxtest.Spec{
		{Namespace: E2ENamespace, Name: E2EName, Version: E2EOld},
		{Namespace: E2EBlockedNamespace, Name: E2EBlockedName, Version: E2ENew},
		{Namespace: E2ENamespace, Name: E2EName, Version: E2ENew},
	}
}

// NewE2E makes the stub of the e2e set: E2ERegistry with E2ESpecs, its objects naming their files below https://<public>/, the name of
// the stub's Service, on whatever host name a request comes.
func NewE2E(public string) *Server {
	s := New()
	s.public = public
	key := vsxtest.NewKey(e2eKeySeed)
	// One month apart, in the order they were published.
	published := []string{"2026-04-01T10:00:00.000Z", "2026-05-01T10:00:00.000Z", "2026-06-01T10:00:00.000Z"}
	for i, spec := range E2ESpecs() {
		s.Add(E2ERegistry, Version{Spec: spec, Key: &key, Published: published[i]})
	}
	return s
}
