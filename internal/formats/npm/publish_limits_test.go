package npm

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm/publish"
	"github.com/guided-traffic/quader/internal/repository"
)

// R-NPM-007 step 2: a publish whose parts are each within their limit (the tarball, the metadata
// budget and a provenance bundle of the largest size) is within the cap of the body.
func TestR_NPM_007_BodyLimitHoldsEveryPartAtItsLimit(t *testing.T) {
	const maxTarball = 256 << 20
	parts := base64Len(maxTarball) + publish.DefaultMaxMetadataBytes + base64Len(maxSigstoreBytes)
	if got := bodyLimit(maxTarball); got != parts {
		t.Fatalf("the cap %d is not the sum %d of the parts at their limits", got, parts)
	}
	if want := int64(768<<10 + 349528); bodySlack != want { // 349,528 is the base64 form of 256 KiB
		t.Fatalf("the slack is %d, want 768 KiB of metadata and the %d of a bundle: %d", bodySlack, 349528, want)
	}
}

// TestR_NPM_007_ANameAndAVersionTooLongTogetherAreSaidToBe: a name of 200 and a version of 66 characters are each valid, and their
// tarball's file name is longer than a path's segment may be. The publish answers 400 invalid_path with the file name's length and what to
// shorten, and stores nothing; a deploy of the tarball through /files/ says the same in place of naming a path no request can have. A file
// name of the bound is published. Milliseconds, tarballs of a few hundred bytes.
func TestR_NPM_007_ANameAndAVersionTooLongTogetherAreSaidToBe(t *testing.T) {
	const scope, version = "@acme/", "1.0.0-rc."
	name := strings.Repeat("n", 200)
	at := func(n int) string { // the version whose tarball has a file name of n bytes
		return version + strings.Repeat("1", n-len(name)-len("-")-len(version)-len(tarballSuffix))
	}
	said := func(what, code, text string) {
		t.Helper()
		if code != errs.CodeInvalidPath || !strings.Contains(text, "The name and the version are too long together") || !strings.Contains(text, " 271 bytes") {
			t.Errorf("%s: %s %q", what, code, text)
		}
	}
	if maxFileName != repository.MaxSegmentBytes {
		t.Errorf("a file name has at most %d bytes, a segment of a path %d", maxFileName, repository.MaxSegmentBytes)
	}
	rf := newRepo(t)
	rf.publish(scope+name, at(repository.MaxSegmentBytes))

	r := rf.do(http.MethodPut, escape(scope+name), string(pubBody(t, scope+name, at(271), "latest", nil)))
	body := errorBodyOf(t, r.ResponseRecorder)
	if r.Code != http.StatusBadRequest {
		t.Errorf("the publish answered %d", r.Code)
	}
	said("npm publish", body.Code, body.Error)

	// A provenance bundle's suffix is longer than the tarball's: a version that fits without one may not fit with it.
	if e, ok := errs.As(checkFileName(name + "-" + at(266) + sigstoreSuffix)); ok {
		said("a provenance bundle", e.Code, e.Detail)
	} else {
		t.Error("a bundle's file name of 271 bytes is taken")
	}

	tgz := deployTarball(t, [2]string{"package/package.json", `{"name":"` + scope + name + `","version":"` + at(271) + `"}`})
	_, _, err := readDeploy(t.Context(), &memSpool{b: tgz}, defaultReplica().cfg.Publish, "latest", "misc/ui.tgz")
	if e, ok := errs.As(err); ok {
		said("a deploy through /files/", e.Code, e.Detail)
	} else {
		t.Errorf("a deploy through /files/: %v", err)
	}
}
