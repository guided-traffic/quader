//go:build integration

package genericremote

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Integration, area genericremote: two files of 64 bytes over two remotes, one whose section rule blocks nightly/** and one that
// delivers only v*/** (R-GENERIC-024's second and third row). A refused path answers 403 not_allowed_in_repository with
// Cache-Control: no-store, and the stub is never asked for it.
func TestR_GENERIC_024_ASectionRuleDecidesAPathOfAGenericRemote(t *testing.T) {
	e := newEnv(t)
	e.repo("gr-block", nil, nil)
	e.repo("gr-only", nil, map[string]any{"delivery": testenv.OnlyAllowed()})
	e.st.DeliveryRule("gr-block", testenv.SectionRule("nightly/**", "block"))
	e.st.DeliveryRule("gr-only", testenv.SectionRule("v*/**", "allow"))
	e.start()
	tool, nightly := bytesOf("tool ", 64), bytesOf("nightly ", 64)
	e.stub.file("v1.2/tool.tar.gz", "application/gzip", tool)
	e.stub.file("nightly/tool.tar.gz", "application/gzip", nightly)

	for _, repo := range []string{"gr-block", "gr-only"} {
		served(t, repo+": the file below the delivered section", e.get(repo, "v1.2/tool.tar.gz"), tool)
		a := e.get(repo, "nightly/tool.tar.gz")
		if a.Status != http.StatusForbidden || a.Code(t) != "not_allowed_in_repository" ||
			!strings.Contains(a.Header.Get("Cache-Control"), "no-store") {
			t.Errorf("%s: the refused path answered %d %q, Cache-Control %q; want 403 not_allowed_in_repository, no-store",
				repo, a.Status, snippet(a.Body), a.Header.Get("Cache-Control"))
		}
	}
	if n := e.stub.requests(http.MethodGet, "v1.2/tool.tar.gz"); n != 2 {
		t.Errorf("the stub was asked for the delivered file %d times, want once per remote", n)
	}
	if n := e.stub.counts.Snapshot().Sum(func(en stubkit.Entry) bool { return strings.Contains(en.Path, "nightly/") }); n != 0 {
		t.Errorf("the stub was asked %d times for the refused path, want never", n)
	}
}

// Integration, area genericremote: no file; three writes of the management API. A package rule, a request for an allow and a download
// ahead each name a package, which a generic remote has none of: the rule's kind is refused 422 validation_failed, the other two operations
// 422 not_applicable (R-CUR-001, Q-REPO-545, Q-ARCH-1519).
func TestR_CUR_001_WhatNamesAPackageIsNotApplicableOnAGenericRemote(t *testing.T) {
	e := newEnv(t)
	e.repo("gr", nil, nil)
	e.start()
	path := testenv.ManagementURL(project, "gr")
	if a := e.st.PutDeliveryRule(e.r, e.admin, "gr", testenv.PackageRule("tool", "block")); a.Status != http.StatusUnprocessableEntity || a.Code(t) != "validation_failed" {
		t.Errorf("a package rule answered %d %s, want 422 validation_failed at /kind", a.Status, snippet(a.Body))
	}
	for what, a := range map[string]testenv.Answer{
		"a request for an allow": e.st.Do(e.r, http.MethodPost, path+"/delivery-requests", e.admin, map[string]any{"name": "tool"}, "Idempotency-Key", "generic-request"),
		"a download ahead":       e.st.Do(e.r, http.MethodPost, path+"/downloads", e.admin, map[string]any{"level": "package", "name": "tool"}, "Idempotency-Key", "generic-download"),
	} {
		if a.Status != http.StatusUnprocessableEntity || a.Code(t) != "not_applicable" {
			t.Errorf("%s answered %d %s, want 422 not_applicable", what, a.Status, snippet(a.Body))
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM remote_delivery_rules`); n != 0 {
		t.Errorf("%d rules were stored, want none", n)
	}
}
