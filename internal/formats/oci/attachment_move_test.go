package oci

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// signed is one layer of cosign's older layout: a payload blob and the signature its annotation carries (cosign v3.1.6
// pkg/oci/mutate AppendSignatures appends such a layer to the manifest the .sig tag names and puts the whole manifest again).
type signed struct{ blob, signature string }

// sigDoc is the manifest of a .sig tag over a config and the signed layers.
func sigDoc(cfg string, layers ...signed) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, `{"schemaVersion":2,"mediaType":%q,"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":%d},"layers":[`,
		ctImage, cfg, sizeOf(cfg, 2))
	for i, l := range layers {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json","digest":%q,"size":%d,"annotations":{"dev.cosignproject.cosign/signature":%q}}`,
			l.blob, sizeOf(l.blob, 3), l.signature)
	}
	b.WriteString(`]}`)
	return []byte(b.String())
}

// overwriteGate is an Allow function that refuses overwrite until allowed and counts the decisions that asked for it.
type overwriteGate struct {
	mu      sync.Mutex
	allowed bool
	asked   int
}

func (g *overwriteGate) allow(tg formats.Target) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, a := range tg.Actions {
		if a == formats.ActionOverwrite {
			g.asked++
			if !g.allowed {
				return errs.E(errs.Forbidden, errs.CodeForbidden, "no overwrite")
			}
		}
	}
	return nil
}

func (g *overwriteGate) take() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := g.asked
	g.asked = 0
	return n
}

func TestR_OCI_055_AnAttachmentTagThatOnlyGrowsMovesWithDeploy(t *testing.T) {
	gate := &overwriteGate{}
	fx := newFixture(t, formattest.HostOptions{Allow: gate.allow})
	_, subject := fx.image("app", "1", "image")
	sig := "sha256-" + strings.TrimPrefix(subject, "sha256:") + ".sig"
	cfgA, cfgB := fx.blob("app", []byte(`{"a":1}`)), fx.blob("app", []byte(`{"b":2}`))
	p1, p2 := fx.blob("app", []byte("payload one")), fx.blob("app", []byte("payload two"))
	first, second := signed{p1, "MEUC-first"}, signed{p2, "MEUC-second"}
	tagIs := func(want []byte) {
		t.Helper()
		if got := fx.get("app/manifests/" + sig).Header().Get("Docker-Content-Digest"); got != sha(want) {
			t.Fatalf("the .sig tag points at %s, want %s", got, sha(want))
		}
	}

	one := sigDoc(cfgA, first)
	fx.wantStatus(fx.put("app/manifests/"+sig, one, ctImage), http.StatusCreated, "")
	// The second signer appends a layer and cosign rewrites the config: deploy alone moves the tag.
	two := sigDoc(cfgB, first, second)
	gate.take()
	fx.wantStatus(fx.put("app/manifests/"+sig, two, ctImage), http.StatusCreated, "")
	if n := gate.take(); n != 0 {
		t.Fatalf("the growing move asked for overwrite %d times", n)
	}
	tagIs(two)

	// A move that loses or changes what the tag held still needs overwrite.
	for name, doc := range map[string][]byte{
		"a layer fewer":                   sigDoc(cfgB, second),
		"a signature replaced in place":   sigDoc(cfgB, signed{p1, "MEUC-forged"}, second),
		"the layers in another order":     sigDoc(cfgB, second, first),
		"the signatures moved to a index": indexOf(subject),
	} {
		ct := ctImage
		if strings.Contains(string(doc), ctIndex) {
			ct = ctIndex
		}
		fx.wantStatus(fx.put("app/manifests/"+sig, doc, ct), http.StatusForbidden, "DENIED")
		if gate.take() == 0 {
			t.Fatalf("%s: overwrite was not asked", name)
		}
		tagIs(two)
	}

	// A tag of no attachment form that grows the same way is an overwrite as before (R-OCI-006).
	fx.wantStatus(fx.put("app/manifests/2", sigDoc(cfgA, first), ctImage), http.StatusCreated, "")
	fx.wantStatus(fx.put("app/manifests/2", sigDoc(cfgB, first, second), ctImage), http.StatusForbidden, "DENIED")

	// The referrers tag's index grows by an entry with deploy, and loses one only with overwrite.
	ref := strings.TrimSuffix(sig, ".sig")
	c1, c2 := sigDoc(cfgA, first), sigDoc(cfgA, second)
	for _, c := range [][]byte{c1, c2} {
		fx.wantStatus(fx.put("app/manifests/"+sha(c), c, ctImage), http.StatusCreated, "")
	}
	fx.wantStatus(fx.put("app/manifests/"+ref, indexOf(sha(c1)), ctIndex), http.StatusCreated, "")
	fx.wantStatus(fx.put("app/manifests/"+ref, indexOf(sha(c1), sha(c2)), ctIndex), http.StatusCreated, "")
	fx.wantStatus(fx.put("app/manifests/"+ref, indexOf(sha(c2)), ctIndex), http.StatusForbidden, "DENIED")

	// With overwrite every move goes through.
	gate.mu.Lock()
	gate.allowed = true
	gate.mu.Unlock()
	fx.wantStatus(fx.put("app/manifests/"+sig, sigDoc(cfgB, second), ctImage), http.StatusCreated, "")
}

// A growing move is decided for the content the tag held when it was read: when another push moves the tag between that read and the
// commit, the commit is refused and decided again against what the tag holds now, so a holder of deploy alone never replaces content
// it did not extend.
func TestR_OCI_055_AGrowingMoveIsDecidedAgainWhenTheTagMovedMeanwhile(t *testing.T) {
	gate := &overwriteGate{}
	fx := newFixture(t, formattest.HostOptions{Allow: gate.allow})
	_, subject := fx.image("app", "1", "image")
	sig := "sha256-" + strings.TrimPrefix(subject, "sha256:") + ".sig"
	cfg := fx.blob("app", []byte(`{"a":1}`))
	first := signed{fx.blob("app", []byte("payload one")), "MEUC-first"}
	mine := signed{fx.blob("app", []byte("payload mine")), "MEUC-mine"}
	theirs := signed{fx.blob("app", []byte("payload theirs")), "MEUC-theirs"}
	fx.wantStatus(fx.put("app/manifests/"+sig, sigDoc(cfg, first), ctImage), http.StatusCreated, "")
	other := sigDoc(cfg, first, theirs)
	fx.interleave(func() {
		fx.wantStatus(fx.put("app/manifests/"+sig, other, ctImage), http.StatusCreated, "")
	})
	// Read against [first], mine extends it; committed against [first, theirs], it does not, and deploy alone cannot replace it.
	fx.wantStatus(fx.put("app/manifests/"+sig, sigDoc(cfg, first, mine), ctImage), http.StatusForbidden, "DENIED")
	if got := fx.get("app/manifests/" + sig).Header().Get("Docker-Content-Digest"); got != sha(other) {
		t.Fatalf("the .sig tag points at %s, want the concurrent push's %s", got, sha(other))
	}
}
