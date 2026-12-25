package oci

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_REPO_048_APushBesideACopiedImage: what a push to an image name asks that the repository holds only as a copy of an upstream's tag
// (R-REPO-048, R-REPO-023): the copy pushed again, a signature beside it and an attachment by digest ask nothing; a new tag, another
// image under the copied tag and a manifest by digest are the name's first own version and are refused where the check refuses. The moved
// tag that passes ends the copy's mark, so that the next push asks nothing. Milliseconds; manifests of a few hundred bytes.
func TestR_REPO_048_APushBesideACopiedImage(t *testing.T) {
	refuse, asked := false, 0
	fx := newFixture(t, formattest.HostOptions{Resolver: shadowResolver{check: func(string) (formats.ShadowOutcome, error) {
		asked++
		if refuse {
			return formats.ShadowOutcome{Refusal: errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage, "a remote repository serves the name")}, nil
		}
		return formats.ShadowOutcome{Proceed: true}, nil
	}}})
	copied, digest := fx.image("app", "1", "copied")
	fx.h.MarkUpstream()
	fx.blob("app", seedConfig)
	other := imageManifestBytes(fx.blob("app", seedConfig), fx.blob("app", []byte("own")))
	fx.blob("app", sigEnvelope)
	subject := descOf(ctImage, copied)
	attachment := signatureManifest(artifactNotation, emptyConfig, &subject, nil, descOf(layerJWS, sigEnvelope))
	refuse, asked = true, 0
	for _, c := range []struct {
		name, ref string
		body      []byte
		own       bool
	}{
		{"the copied tag again", "1", copied, false},
		{"the copied manifest again", digest, copied, false},
		{"a signature's tag", strings.Replace(digest, ":", "-", 1) + ".sig", other, false},
		{"an attachment by digest", sha(attachment), attachment, false},
		{"a new tag", "2", other, true},
		{"another image under the copied tag", "1", other, true},
		{"another manifest by digest", sha(imageManifestBytes(sha(seedConfig))), imageManifestBytes(sha(seedConfig)), true},
	} {
		asked = 0
		resp := fx.put("app/manifests/"+c.ref, c.body, ctImage)
		want := http.StatusCreated
		if c.own {
			want = http.StatusForbidden
		}
		if resp.Code != want || (asked == 1) != c.own {
			t.Errorf("%s: %d after %d checks, want %d: %s", c.name, resp.Code, asked, want, resp.Body)
		}
	}
	refuse, asked = false, 0
	fx.wantStatus(fx.put("app/manifests/1", other, ctImage), http.StatusCreated, "")
	live, _, err := fx.h.Packages().Versions(context.Background(), fx.h.Ref(), "app")
	if err != nil || len(live) != 1 || live[0].Upstream {
		t.Fatalf("after the own push over the copied tag the versions are %+v, %v", live, err)
	}
	refuse = true
	fx.wantStatus(fx.put("app/manifests/2", other, ctImage), http.StatusCreated, "")
	if asked != 1 {
		t.Fatalf("%d checks, want the one of the first own version", asked)
	}
}
