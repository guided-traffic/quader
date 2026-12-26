package gate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_BAS_114_ASignatureRefusalThroughABastionNamesNoPageOfTheInstallation: the refusal of an unverified signature (R-SIG-068)
// links the file's page of the installation's web interface for its own callers; a caller of a Bastion reads the same sentence
// without it. The pending answer names only the artifact, and a caller of a Bastion reads it too instead of the neutral text of a
// 503 (bastion.md R-BAS-114, Q-BAS-386, Q-BAS-387).
func TestR_BAS_114_ASignatureRefusalThroughABastionNamesNoPageOfTheInstallation(t *testing.T) {
	g := &Gate{o: Options{RetryAfter: time.Minute, Page: func(_ context.Context, route string) string { return qname.Page("https://quader.test", route) }}}
	d := Download{Addressed: Repo{Name: qname.Repo{Project: "web", Key: "docker"}}, Path: "app/manifests/sha256:ab", Name: "app:1.0"}
	r := httptest.NewRequest(http.MethodGet, "/v2/web/docker/app/manifests/1.0", nil)
	fr := r.WithContext(errs.WithBastionForward(r.Context()))

	own, _ := errs.ProblemFor(r, g.refusal(r.Context(), d, ReasonUntrusted), "")
	fwd, _ := errs.ProblemFor(fr, g.refusal(fr.Context(), d, ReasonUntrusted), "")
	if !strings.Contains(own.Detail, "https://quader.test/ui/projects/web/repositories/docker/files/") {
		t.Fatalf("an own caller: %+v", own)
	}
	if fwd.Detail != RefusalText("app:1.0", d.Addressed.Name, ReasonUntrusted) || strings.Contains(fwd.Detail, "/ui/") || fwd.Extensions["reason"] == nil {
		t.Fatalf("a forward: %+v", fwd)
	}
	if p, _ := errs.ProblemFor(fr, g.pendingError(d), ""); p.Detail != PendingText("app:1.0") || p.Status != http.StatusServiceUnavailable {
		t.Fatalf("a forward of the pending answer: %+v", p)
	}
}

// TestR_SIG_068_ARefusalOnAnEndpointWithoutPageLinksKeepsItsSentence: on an endpoint that names no page of the web interface
// (endpoints.md Q-EP-112) the refusal of an unverified signature is its sentence without the file's page. Unit, microseconds.
func TestR_SIG_068_ARefusalOnAnEndpointWithoutPageLinksKeepsItsSentence(t *testing.T) {
	g := &Gate{o: Options{Page: func(context.Context, string) string { return "" }}}
	d := Download{Addressed: Repo{Name: qname.Repo{Project: "web", Key: "docker"}}, Path: "app/manifests/sha256:ab", Name: "app:1.0"}
	r := httptest.NewRequest(http.MethodGet, "/v2/web/docker/app/manifests/1.0", nil)
	if p, _ := errs.ProblemFor(r, g.refusal(r.Context(), d, ReasonUntrusted), ""); p.Detail != RefusalText("app:1.0", d.Addressed.Name, ReasonUntrusted) {
		t.Fatalf("%+v", p)
	}
}

// TestR_SIG_068_ANotCheckedRefusalNamesTheAlgorithmAsACause: a signature with an algorithm Quader does not accept (a gem's over SHA-1,
// formats/rubygems.md R-GEMS-027) and one that leaves files of the artifact out (an R package's hidden ones, formats/cran.md R-CRAN-027)
// refuse with not_checked, so the client's sentence names both causes beside the unread and the failed.
// Unit, microseconds.
func TestR_SIG_068_ANotCheckedRefusalNamesTheAlgorithmAsACause(t *testing.T) {
	const want = "Quader refused old-gem 1.0.0 of ruby/gems: its publisher's or its build's signature could not be checked: " +
		"Quader cannot read it, does not accept its algorithm, it does not cover every file, or its check failed."
	if got := RefusalText("old-gem 1.0.0", qname.Repo{Project: "ruby", Key: "gems"}, ReasonNotChecked); got != want {
		t.Fatalf("%q", got)
	}
}
