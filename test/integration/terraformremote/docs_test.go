//go:build integration

package terraformremote

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/terraformstub"
)

// The documentation a remote fetches (R-TF-024): the stub answers as registry.opentofu.org on port 443 and its documentation host as
// api.opentofu.org, the remote's extra host, so the remote takes the OpenTofu Registry's documentation as in production. Each provider's
// pages are a few hundred bytes (terraformstub/docs.go).
const (
	tofuRegistry = "registry.opentofu.org"
	tofuDocs     = "api.opentofu.org"
)

// docsEnv is one installation with a remote of the stub as the OpenTofu Registry and a replica of the role all, which runs the jobs.
type docsEnv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *terraformstub.Server
	r     *testenv.Replica
	admin string
}

func newDocsEnv(t *testing.T, key string) *docsEnv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("terraformstub", tofuRegistry, tofuDocs, terraformstub.DefaultReleaseHost, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	e := &docsEnv{t: t}
	if e.stub, err = terraformstub.New(terraformstub.Config{DocsHost: tofuDocs}); err != nil {
		t.Fatal(err)
	}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	dial := map[string]string{}
	for _, h := range []string{tofuRegistry, tofuDocs, terraformstub.DefaultReleaseHost} {
		dial[h+":443"] = run.Addr
	}
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "terraformremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	remote := map[string]any{
		"url": "https://" + tofuRegistry + "/",
		"extraHosts": []any{
			map[string]any{"pattern": tofuDocs, "sendCredentials": false},
			map[string]any{"pattern": terraformstub.DefaultReleaseHost, "sendCredentials": false},
		},
		"authMode": "none", "username": "", "password": nil, "clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false,
		"outboundProxy": map[string]any{"mode": "direct"}, "connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil,
		"cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		t.Fatal(err)
	}
	e.st.Repository(key, "remote", "terraform", string(doc))
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: dial, Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	return e
}

// fetchZip fetches a provider version's linux_amd64 zip through the remote's network mirror: the version's first zip, after which the
// documentation is queued.
func (e *docsEnv) fetchZip(repo, provider, ver string) {
	e.t.Helper()
	base := "/api/terraform/" + project + "/" + repo + "/mirror/v1/" + tofuRegistry + "/" + provider + "/"
	a := e.st.Do(e.r, http.MethodGet, base+ver+".json", e.admin, nil)
	var d struct {
		Archives map[string]struct {
			URL string `json:"url"`
		} `json:"archives"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &d) != nil || d.Archives[linux.String()].URL == "" {
		e.t.Fatalf("the version document of %s %s: %d %s", provider, ver, a.Status, a.Body)
	}
	if z := e.st.Do(e.r, http.MethodGet, base+d.Archives[linux.String()].URL, e.admin, nil); z.Status != http.StatusOK {
		e.t.Fatalf("the zip of %s %s: %d %s", provider, ver, z.Status, z.Body)
	}
}

// docIndex is what the test reads of getTerraformProviderDocs.
type docIndex struct {
	Source     string `json:"source"`
	Pages      int    `json:"pages"`
	Listed     int    `json:"listed"`
	Stopped    bool   `json:"fetchStopped"`
	License    string `json:"license"`
	LicenseURL string `json:"licenseUrl"`
	Groups     []struct {
		Kind          string `json:"kind"`
		Subcategories []struct {
			Entries []struct {
				Slug string `json:"slug"`
			} `json:"entries"`
		} `json:"subcategories"`
	} `json:"groups"`
}

// slugs are the index's pages as "<kind>/<slug>", in its order.
func (d docIndex) slugs() string {
	var out []string
	for _, g := range d.Groups {
		for _, s := range g.Subcategories {
			for _, en := range s.Entries {
				out = append(out, g.Kind+"/"+en.Slug)
			}
		}
	}
	return strings.Join(out, " ")
}

func (e *docsEnv) docsPath(provider, ver string) string {
	return "/api/v1/packages/" + url.PathEscape(view.ID("terraform", tofuRegistry+"/"+provider)) + "/versions/" + ver + "/provider-docs"
}

// awaitIndex reads the index until until accepts it, at most 20 s.
func (e *docsEnv) awaitIndex(provider, ver string, until func(docIndex) bool) docIndex {
	e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	var last testenv.Answer
	for time.Now().Before(deadline) {
		last = e.st.Do(e.r, http.MethodGet, e.docsPath(provider, ver), e.admin, nil)
		var d docIndex
		if last.Status == http.StatusOK && json.Unmarshal(last.Body, &d) == nil && until(d) {
			return d
		}
		time.Sleep(100 * time.Millisecond)
	}
	e.t.Fatalf("the documentation of %s %s: last %d %s", provider, ver, last.Status, last.Body)
	return docIndex{}
}

// TestR_TF_024_ARemoteFetchesItsProvidersDocumentation: the first zip of a version queues the fetch; the set is the upstream's pages
// with source registry and the licence the upstream names, shown as a published set is; a page the upstream does not serve is not in the
// index; a page that fails leaves a set in part, which says so, and the queue's next attempt asks only for what is missing and never
// again for a page not served (Q-TF-117). A set whose job failed is taken up by the task describe, not once its five take-ups without
// progress are spent (Q-TF-116), and the index then says its fetch stopped (Q-TF-118).
func TestR_TF_024_ARemoteFetchesItsProvidersDocumentation(t *testing.T) {
	e := newDocsEnv(t, "tf-tofu")

	e.fetchZip("tf-tofu", "hashicorp/null", "3.2.4")
	d := e.awaitIndex("hashicorp/null", "3.2.4", func(d docIndex) bool { return d.Pages == 4 })
	if d.Source != "registry" || d.Listed != 4 || d.License != "MPL-2.0" ||
		d.LicenseURL != "https://github.com/hashicorp/terraform-provider-null/blob/v3.2.4/LICENSE" {
		t.Errorf("the set: %+v", d)
	}
	if got, want := d.slugs(), "overview/index guides/upgrade resources/resource data-sources/data_source"; got != want {
		t.Errorf("the index: %s, want %s", got, want)
	}
	page := e.st.Do(e.r, http.MethodGet, e.docsPath("hashicorp/null", "3.2.4")+"/resources/resource", e.admin, nil)
	if page.Status != http.StatusOK || !strings.Contains(string(page.Body), "Version 3.2.4 of hashicorp/null") {
		t.Errorf("a page: %d %s", page.Status, page.Body)
	}
	if n := e.stub.Counts().OfKind(terraformstub.KindDocsPage, http.MethodGet); n != 4 {
		t.Errorf("%d page requests, want 4", n)
	}

	// acme/tiny lists three pages: the overview, the guide "missing", which the upstream answers 404 for, and the resource "item", which
	// fails while DocsFail holds it.
	e.stub.SetMode(terraformstub.Mode{DocsFail: []string{"acme/tiny"}})
	e.stub.Reset()
	e.fetchZip("tf-tofu", "acme/tiny", "0.1.0")
	d = e.awaitIndex("acme/tiny", "0.1.0", func(d docIndex) bool { return d.Pages == 1 && d.Listed == 2 })
	if got := d.slugs(); got != "overview/index" {
		t.Errorf("the set in part: %s, want the overview alone", got)
	}
	e.stub.SetMode(terraformstub.Mode{})
	d = e.awaitIndex("acme/tiny", "0.1.0", func(d docIndex) bool { return d.Pages == 2 })
	if got := d.slugs(); got != "overview/index resources/item" || d.Listed != 2 {
		t.Errorf("the set fetched on: %s of %d, want the overview and the item of 2", got, d.Listed)
	}
	// Two attempts: each reads the index; the overview and the guide the host does not serve are asked once, the item twice.
	if idx, pages := e.stub.Counts().OfKind(terraformstub.KindDocsIndex, http.MethodGet), e.stub.Counts().OfKind(terraformstub.KindDocsPage, http.MethodGet); idx != 2 || pages != 4 {
		t.Errorf("%d index and %d page requests, want 2 and 4", idx, pages)
	}

	// A refusal fails the job of hashicorp/null 3.2.3 at once, with the overview kept: a set in part that no zip queues again.
	e.stub.SetMode(terraformstub.Mode{DocsRefuse: []string{"hashicorp/null"}})
	e.fetchZip("tf-tofu", "hashicorp/null", "3.2.3")
	e.awaitIndex("hashicorp/null", "3.2.3", func(d docIndex) bool { return d.Pages == 1 && d.Listed == 4 })
	e.awaitNoFetch()
	e.stub.SetMode(terraformstub.Mode{})
	const set = ` WHERE name = 'registry.opentofu.org/hashicorp/null' AND version = '3.2.3'`
	if d = e.awaitIndex("hashicorp/null", "3.2.3", func(docIndex) bool { return true }); d.Stopped {
		t.Error("a set in part with take-ups left says its fetch stopped")
	}
	e.st.Exec(`UPDATE tf_doc_sets SET resumes = 5` + set)
	if queued := e.describe(); queued != 0 {
		t.Errorf("the task describe took up a set whose five take-ups are spent: %d jobs", queued)
	}
	if d = e.awaitIndex("hashicorp/null", "3.2.3", func(docIndex) bool { return true }); !d.Stopped {
		t.Error("a set in part whose take-ups are spent does not say its fetch stopped (Q-TF-118)")
	}
	e.st.Exec(`UPDATE tf_doc_sets SET resumes = 4` + set)
	if queued := e.describe(); queued != 1 {
		t.Errorf("the task describe queued %d jobs for the set in part, want 1", queued)
	}
	d = e.awaitIndex("hashicorp/null", "3.2.3", func(d docIndex) bool { return d.Pages == 4 })
	if d.Listed != 4 || d.Stopped {
		t.Errorf("the set the task took up: %d of %d pages, stopped %t, want 4 of 4, not stopped", d.Pages, d.Listed, d.Stopped)
	}
	if n := e.st.Number(`SELECT resumes FROM tf_doc_sets` + set); n != 0 {
		t.Errorf("a run that added pages left %d take-ups counted, want 0", n)
	}
	e.awaitNoFetch()
	if queued := e.describe(); queued != 0 {
		t.Errorf("the task describe queued %d jobs over complete sets", queued)
	}
}

// awaitNoFetch waits, at most 20 s, until no job terraform-provider-docs is queued or running: the last one ended, done or failed.
func (e *docsEnv) awaitNoFetch() {
	e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for e.st.Number(`SELECT count(*) FROM job WHERE kind = 'terraform-provider-docs' AND state IN ('queued', 'running', 'cancelling')`) > 0 {
		if time.Now().After(deadline) {
			e.t.Fatal("a documentation fetch is still queued or running after 20 s")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// describe runs the task describe through the tasks API and returns how many jobs it queued.
func (e *docsEnv) describe() int {
	e.t.Helper()
	e.st.WaitJobsOfKind(e.t, "describe")
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/system/tasks/describe/run", e.admin, nil)
	if a.Status != http.StatusAccepted {
		e.t.Fatalf("the run of describe: %d %s", a.Status, a.Body)
	}
	ref, _ := a.JSON(e.t)["job"].(map[string]any)
	id, _ := ref["id"].(string)
	end := e.st.WaitJob(e.t, id)
	var res struct {
		State  string `json:"state"`
		Queued int    `json:"queued"`
	}
	if err := json.Unmarshal([]byte(end.Result), &res); err != nil || res.State != "done" {
		e.t.Fatalf("the run of describe %s: result %q (%v)", id, end.Result, err)
	}
	return res.Queued
}
