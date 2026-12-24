package authz

import (
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_AUTHZ_015_AnUnreadableRepositoryDocumentIsDisabledAndHidden: a repository whose stored document does not parse is disabled in the
// index, as the repository layer loads it, and hides its existence while the instance's setting does not (Q-AUTHZ-541). A document that is
// cut off, and one whose member has the wrong type behind members that parse. Unit tier, milliseconds.
func TestR_AUTHZ_015_AnUnreadableRepositoryDocumentIsDisabledAndHidden(t *testing.T) {
	for name, doc := range map[string]string{
		"cut off": `{"local":`, "a wrong type": `{"disabled":false,"hideExistence":"false","local":{"packageOwnership":7}}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture().repo("docker-broken", "local", "oci", doc).repo("docker-secret", "local", "oci", doc)
			f.levels("docker-broken", "internal", "internal").levels("docker-secret", "private", "private")
			e := newTestEngine(t, f, func(o *Options) { o.Config.HideExistence = false })
			if d := e.Decide(t.Context(), scanSub("docker-broken"), read("docker-broken", "app", "")); d.Outcome != DenyHidden || d.Reason != ReasonRepositoryDisabled {
				t.Errorf("the image scanner: %+v, want %s", d, ReasonRepositoryDisabled)
			}
			idx, err := e.Begin(t.Context(), aliceSub)
			if err != nil {
				t.Fatal(err)
			}
			if r, err := e.ReachOn(t.Context(), idx, aliceSub, []qname.Repo{qr("docker-broken")}); err != nil || r[qr("docker-broken")].Reach != ReachNone {
				t.Errorf("a Bastion keeps answers of it: %+v (%v)", r, err)
			}
			if d := e.Decide(t.Context(), aliceSub, read("docker-secret", "app", "")); d.Outcome != DenyHidden {
				t.Errorf("a refused read shows that it exists: %+v", d)
			}
		})
	}
}
