package quota

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_029_Admission is the arithmetic of an admission: a quota reached refuses every upload, a declared length that would
// cross it refuses that upload, an unknown length passes below the quota (the bodies in flight may overshoot), the repository's quota
// is asked before the project's, and none at all admits everything.
func TestR_STOR_029_Admission(t *testing.T) {
	const mib = int64(1 << 20)
	repo := Target{RepoID: 7, Name: "web/npm-local", ProjectID: "p", ProjectKey: "web", Quota: 100 * mib}
	none := Target{RepoID: 8, Name: "web/raw", ProjectID: "p", ProjectKey: "web"}
	cases := []struct {
		name     string
		t        Target
		f        Figures
		declared int64
		scope    Scope
	}{
		{"below, declared fits", repo, Figures{RepoUsed: 50 * mib}, 50 * mib, ""},
		{"below, declared crosses", repo, Figures{RepoUsed: 50 * mib}, 50*mib + 1, ScopeRepository},
		{"below, length unknown", repo, Figures{RepoUsed: 99 * mib}, -1, ""},
		{"at the quota, length unknown", repo, Figures{RepoUsed: 100 * mib}, -1, ScopeRepository},
		{"over the quota, empty body", repo, Figures{RepoUsed: 120 * mib}, 0, ScopeRepository},
		{"project reached", none, Figures{ProjectQuota: 10 * mib, ProjectUsed: 10 * mib}, 1, ScopeProject},
		{"project crossed", none, Figures{ProjectQuota: 10 * mib, ProjectUsed: 9 * mib}, 2 * mib, ScopeProject},
		{"repository before project", repo, Figures{RepoUsed: 100 * mib, ProjectQuota: 10 * mib, ProjectUsed: 200 * mib}, 1, ScopeRepository},
		{"no quota anywhere", none, Figures{RepoUsed: 1 << 40}, 1 << 40, ""},
	}
	for _, c := range cases {
		err := Decide(c.t, c.f, c.declared)
		if c.scope == "" {
			if err != nil {
				t.Errorf("%s: refused: %v", c.name, err)
			}
			continue
		}
		e, ok := errs.As(err)
		if !ok {
			t.Errorf("%s: admitted, want a refusal of %s", c.name, c.scope)
			continue
		}
		if e.Status() != http.StatusInsufficientStorage || e.Code != errs.CodeQuotaExceeded || e.RetryAfter != 0 {
			t.Errorf("%s: %d %s retry %v", c.name, e.Status(), e.Code, e.RetryAfter)
		}
		if e.Extensions["scope"] != string(c.scope) {
			t.Errorf("%s: scope %v, want %s", c.name, e.Extensions["scope"], c.scope)
		}
	}
}

// TestR_STOR_029_TheRefusalNamesTheLimit: the problem's members and its sentence name the limit, the figures and who can raise it.
func TestR_STOR_029_TheRefusalNamesTheLimit(t *testing.T) {
	e, _ := errs.As(Exceeded(ScopeProject, "web", 50<<30, 49<<30, 2<<30))
	if e.Extensions["quota"] != "web" || e.Extensions["limitBytes"] != int64(50<<30) || e.Extensions["usedBytes"] != int64(49<<30) {
		t.Errorf("members = %v", e.Extensions)
	}
	for _, s := range []string{"project web", "49.0 GiB", "50.0 GiB", "2.0 GiB would cross it", "instance administrator"} {
		if !strings.Contains(e.Detail, s) {
			t.Errorf("detail %q lacks %q", e.Detail, s)
		}
	}
	if got := Bytes(512); got != "512 bytes" {
		t.Errorf("Bytes(512) = %q", got)
	}
	if got := Bytes(1536 << 20); got != "1.5 GiB" {
		t.Errorf("Bytes(1.5 GiB) = %q", got)
	}
}

// TestR_STOR_029_OnlyALocalRepositoryTakesAQuota: the owner's O1 (a) of 2026-12-06: a remote's cache fill is never refused, so a
// remote takes no quota of its own; a virtual repository holds only generated files.
func TestR_STOR_029_OnlyALocalRepositoryTakesAQuota(t *testing.T) {
	for class, want := range map[string]bool{"local": true, "remote": false, "virtual": false} {
		if TakesQuota(class) != want {
			t.Errorf("TakesQuota(%s) = %v", class, !want)
		}
	}
}

// A nil service admits everything: a host whose writes are the product's own has none (P11 of the plan).
func TestR_STOR_029_NoServiceAdmitsEverything(t *testing.T) {
	var s *Service
	if err := s.Admit(t.Context(), Target{Quota: 1}, 1<<40); err != nil {
		t.Fatal(err)
	}
}
