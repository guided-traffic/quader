package catalog

import (
	"slices"
	"strings"
	"testing"
)

// TestR_EP_006_TheBoundPrefixesAreTheRegistryRootsAndTheDeclaredPaths: the format that declares the registry root has the
// derived bound-host prefix /v2/, a format that declares bound paths has those, and every other format none (Q-EP-101,
// Q-BAS-562); the handshake's format table carries them (R-BAS-057).
func TestR_EP_006_TheBoundPrefixesAreTheRegistryRootsAndTheDeclaredPaths(t *testing.T) {
	root := Facts{ID: "oci", RegistryRoot: true, ProtocolBasePath: RegistryRootBasePath}
	if got := root.BoundPrefixes(); !slices.Equal(got, []string{"/v2/"}) {
		t.Errorf("BoundPrefixes of the registry root = %q", got)
	}
	disc := Facts{ID: "disc", BoundPaths: []string{"/.well-known/x.json"}}
	if got := disc.BoundPrefixes(); !slices.Equal(got, []string{"/.well-known/x.json"}) {
		t.Errorf("BoundPrefixes of a format with a declared path = %q", got)
	}
	if got := (Facts{ID: "npm"}).BoundPrefixes(); len(got) != 0 {
		t.Errorf("BoundPrefixes of npm = %q, want none", got)
	}
}

// TestR_EP_006_RegisterHoldsTheBoundPathsToTheirRules: a bound path is a literal path below /.well-known/, once, declared by one
// format and never by the format of the registry root (Q-EP-101, Q-EP-102); Register refuses anything else.
func TestR_EP_006_RegisterHoldsTheBoundPathsToTheirRules(t *testing.T) {
	with := func(id string, paths ...string) Entry {
		e := valid(id)
		e.BoundPaths = paths
		return e
	}
	root := with("rooted", "/.well-known/x.json")
	root.RegistryRoot, root.ProtocolBasePath = true, RegistryRootBasePath
	bad := map[string]struct {
		e    Entry
		says string
	}{
		"a path outside /.well-known/":     {with("outside", "/discovery.json"), "literal path below"},
		"the prefix alone":                 {with("bare", "/.well-known/"), "literal path below"},
		"a trailing slash, a subtree":      {with("subtree", "/.well-known/x/"), "literal path below"},
		"a wildcard":                       {with("wild", "/.well-known/{name}"), "literal path below"},
		"an escape ServeMux undoes":        {with("escape", "/.well-known/x%2Ejson"), "literal path below"},
		"a dot segment":                    {with("dots", "/.well-known/../ui/"), "literal path below"},
		"an empty segment":                 {with("empty", "/.well-known//x"), "literal path below"},
		"a path twice":                     {with("twice", "/.well-known/x.json", "/.well-known/x.json"), "twice"},
		"bound paths on the registry root": {root, "derived"},
	}
	for name, c := range bad {
		t.Run("Register panics on "+name, func(t *testing.T) {
			defer func() {
				p := recover()
				if msg, _ := p.(string); p == nil || !strings.Contains(msg, c.says) {
					t.Fatalf("the panic %v does not say %q", p, c.says)
				}
			}()
			NewRegistry().Register(c.e)
		})
	}
	t.Run("a path another format declares", func(t *testing.T) {
		r := NewRegistry()
		r.Register(with("first", "/.well-known/x.json"))
		defer func() {
			if msg, _ := recover().(string); !strings.Contains(msg, `"first" already declares`) {
				t.Fatalf("the panic %q does not name the format that declares the path", msg)
			}
		}()
		r.Register(with("second", "/.well-known/x.json"))
	})
	t.Run("a declared path is kept as registered", func(t *testing.T) {
		r := NewRegistry()
		paths := []string{"/.well-known/x.json", "/.well-known/a/b~c_d-e"}
		r.Register(with("disc", paths...))
		paths[0] = "/changed"
		if e, _ := r.Lookup("disc"); !slices.Equal(e.BoundPaths, []string{"/.well-known/x.json", "/.well-known/a/b~c_d-e"}) {
			t.Fatalf("the registry holds %q", e.BoundPaths)
		}
	})
}

// TestR_EP_022_RegisterHoldsBoundRegistryToItsRules: a format other than the registry root's that declares BoundRegistry has the
// derived prefix /v2/ before its bound paths, and Register refuses the fact on the format of the registry root, whose /v2/ is its own
// on every host (Q-EP-108). The rule that a declaring format has a GET route below v2/ needs its routes: formats.Validate holds it
// (the test of the same name in internal/formats).
func TestR_EP_022_RegisterHoldsBoundRegistryToItsRules(t *testing.T) {
	bound := valid("bound")
	bound.BoundRegistry = true
	if got := bound.BoundPrefixes(); !slices.Equal(got, []string{"/v2/"}) {
		t.Errorf("BoundPrefixes of a format that declares BoundRegistry = %q", got)
	}
	NewRegistry().Register(bound)
	root := valid("rooted")
	root.RegistryRoot, root.ProtocolBasePath, root.BoundRegistry = true, RegistryRootBasePath, true
	defer func() {
		if msg, _ := recover().(string); !strings.Contains(msg, "BoundRegistry") {
			t.Fatalf("the panic %q does not name BoundRegistry", msg)
		}
	}()
	NewRegistry().Register(root)
}
