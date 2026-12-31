package formathost

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// R-REPO-041, R-REPO-053: an artifact that came back with the wrong digest, or whose document announces nothing it could be
// compared with, fails its package at once; other upstream failures stay transient.
func TestR_REPO_053_AnIntegrityFailureOfAFillIsPermanentForThePass(t *testing.T) {
	for _, code := range []string{errs.CodeUpstreamIntegrityMismatch, errs.CodeUpstreamDigestMissing} {
		err := errs.E(errs.UpstreamFailed, code, "x")
		var perm *mirror.PermanentError
		if !errors.As(mapFill(err), &perm) {
			t.Errorf("mapFill(%s) is not permanent", code)
		}
		if code == errs.CodeUpstreamDigestMissing && !errors.As(mapGate(err), &perm) {
			t.Errorf("mapGate(%s) is not permanent", code)
		}
	}
	if err := errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "x"); errors.As(mapFill(err), new(*mirror.PermanentError)) {
		t.Error("an unreachable upstream is permanent")
	}
}

// R-REPO-041, R-CUR-034: a document or a file the upstream moved to another name is told so by every attempt: it ends its package of a pass
// at once, and a background download of it ends after one attempt with the sentence that names both names. Unit tier, no data.
func TestR_REPO_041_AMovedNameIsPermanentForThePassAndTheQueue(t *testing.T) {
	const sentence = `The upstream moved the model "gpt2" to the name "openai-community/gpt2"; ask for it by that name.`
	err := errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageRenamed, sentence, errs.WithCause(errs.ErrUpstreamMoved))
	for name, mapped := range map[string]error{"mapFill": mapFill(err), "mapGate": mapGate(err)} {
		if !errors.As(mapped, new(*mirror.PermanentError)) || !errors.Is(mapped, errs.ErrUpstreamMoved) {
			t.Errorf("%s: %v, want a permanent failure", name, mapped)
		}
	}
	if f := proxy.Describe(context.Background(), err); f.Code != errs.CodeUpstreamPackageRenamed || f.Recourse(false) != remotecuration.RetryRepeats || !strings.Contains(f.Detail, sentence) {
		t.Errorf("a row of the download queue: %s, recourse %s, %q", f.Code, f.Recourse(false), f.Detail)
	}
}
