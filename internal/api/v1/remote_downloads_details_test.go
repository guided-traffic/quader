package v1

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// detailedFailure is a failure as DL-WHY keeps it (R-CUR-035), about 3 KiB as JSON: the upstream's words (an excerpt of 512 bytes, the
// limit's headers, a refused target, the host a redirect ended at) beside what Quader measured (side, decision, bound, bytes, two
// exchanges, the trace, the job and ten earlier attempts).
func detailedFailure() *remotecuration.Failure {
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	next := at.Add(4 * time.Minute)
	f := &remotecuration.Failure{
		Class: remotecuration.ClassUpstreamError, Side: remotecuration.SideUpstream, Step: remotecuration.StepStatus, Code: "upstream_error",
		Retry:    &remotecuration.Retry{Decision: remotecuration.RetryAgain, Reason: remotecuration.RetryMayPass, At: &next},
		Bound:    &remotecuration.FailureBound{Key: "model_layers", Limit: 10000, Value: 9000, RaisedBy: errs.RaisedByNobody},
		Received: 120, Expected: 300, File: "library/muse/blobs/sha256-0f1e", Address: "https://registry.internal.example/v2/library/muse/blobs/sha256-0f1e",
		Target: "https://mirror.internal.example/blob", Status: 503, Excerpt: strings.Repeat("x", 512), RetryAfter: 30,
		Headers: map[string]string{"RateLimit-Remaining": "0"}, Detail: "registry.internal.example answered 503 Service Unavailable; a later attempt may succeed.",
		Attempt: 11, At: at, Trace: "4bf92f3577b34da6a3ce929d0e0e4736", Job: "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e09",
		Exchanges: []remotecuration.FailureExchange{
			{
				Role: remotecuration.ExchangePlan, Method: "GET", Address: "https://registry.internal.example/v2/library/muse/manifests/latest",
				Status: 200, ContentType: "application/vnd.oci.image.manifest.v1+json", Received: 900, Expected: 900, Ms: 14,
			},
			{
				Role: remotecuration.ExchangeFile, Method: "GET", Address: "https://registry.internal.example/v2/library/muse/blobs/sha256-0f1e",
				Status: 503, ContentType: "text/html", Received: 120, Expected: 300, Ms: 31, AnsweredHost: "cdn.internal.example",
			},
		},
	}
	for i := 10; i >= 1; i-- {
		f.Earlier = append(f.Earlier, remotecuration.EarlierAttempt{
			Attempt: i, At: at.Add(-time.Duration(11-i) * time.Minute), Class: remotecuration.ClassUpstreamError, Step: remotecuration.StepStatus,
			Code: "upstream_error", Status: 503, Side: remotecuration.SideUpstream,
		})
	}
	return f
}

// TestR_CUR_036_TheDetailsGoToTheirReaders: a row's GET answers its failure whole (the members of R-CUR-011 and R-CUR-035, and the
// stages), the list without exchanges, earlier attempts and stages, a bulk and the limit with exchanges and earlier attempts but no
// stages (remote-curation.md R-CUR-036). What Quader measured or decided goes to every reader; what the upstream wrote (the excerpt,
// the limit's headers, the refused target, the host a redirect ended at) to a holder of manage, an instance administrator and the
// row's starter, and a reader who only reads the configuration is no such reader (Q-CUR-314). The addresses asked follow the
// configuration's consumer view: a reader who neither manages, started the row nor reads the configuration gets them null, the preset's
// name in their place where the upstream is a preset, and a sentence that names no host of them (Q-CUR-325). Unit, microseconds, a
// failure of about 3 KiB.
func TestR_CUR_036_TheDetailsGoToTheirReaders(t *testing.T) {
	const me, other = "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01", "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e02"
	if b, _ := json.Marshal(detailedFailure()); len(b) < 2<<10 || len(b) > remotecuration.FailureMaxBytes {
		t.Fatalf("the failure is %d bytes, want about 3 KiB", len(b))
	}
	internal := downloadTarget{ID: 7, Key: qname.Repo{Project: "p", Key: "r"}, Format: "oci", Upstream: "https://registry.internal.example/", Rules: deliversOnly{}}
	ctx := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: me, Name: "mia"})
	cases := []struct {
		name string
		// manage: the decider answers manage (a Maintainer, an Owner, the system role admin); config: the caller holds
		// repositories:read-config.
		manage, config      bool
		by                  string
		upstream, addresses bool
	}{
		{"a member who reads the repository", false, false, other, false, false},
		{"a member who reads its configuration", false, true, other, false, true},
		{"an instance administrator", true, true, other, true, true},
		{"a holder of manage", true, false, other, true, true},
		{"the member who started the row", false, false, me, true, true},
	}
	for _, tc := range cases {
		t.Run("R-CUR-036 "+tc.name, func(t *testing.T) {
			target := internal
			s := New(Options{Access: holdsOnly{"repositories:read-config": tc.config}})
			if held, _ := s.holds(ctx, capabilityReadConfig); held != tc.config {
				t.Fatalf("the caller holds read-config %v, want %v", held, tc.config)
			}
			acc, err := edge.Begin(ctx, rowRights{manage: tc.manage}, authz.Subject{Name: "mia"})
			if err != nil {
				t.Fatal(err)
			}
			row := queue.Row{
				ID: "row", Name: "library/muse", Version: "latest", StartedBy: tc.by, Origin: remotecuration.OriginPerson,
				State: remotecuration.StateWaiting, Files: 2, Stored: 1, Bytes: 4096, Failure: detailedFailure(),
			}

			whole := asMap(t, s.downloadDetail(ctx, acc, target, row)["failure"])
			checkFailure(t, "the row's GET", whole, tc.upstream, tc.addresses)
			checkMeasured(t, "the row's GET", whole)
			checkAttempt(t, "the row's GET", whole, tc.upstream, tc.addresses)
			stages, _ := whole["stages"].([]downloadStage)
			if len(stages) != 5 || stages[2].State != stageFailed || (stages[2].Exchange["answeredHost"] != nil) != tc.upstream ||
				(stages[2].Exchange["address"] != nil) != tc.addresses {
				t.Errorf("the row's stages %+v", stages)
			}

			listed := asMap(t, s.downloadView(ctx, acc, target, row)["failure"])
			checkFailure(t, "the list", listed, tc.upstream, tc.addresses)
			checkMeasured(t, "the list", listed)
			for _, k := range []string{"exchanges", "earlier", "stages"} {
				if _, ok := listed[k]; ok {
					t.Errorf("the list answers %s", k)
				}
			}

			// The version's row on the tab Upstream answers the facts the list answers, by the same line, so that both say one sentence
			// (Q-CUR-331); never the upstream's answer or its headers.
			call := catalogueCall{ctx: ctx, key: target.Key, manager: tc.manage}
			call.repo.Format, call.t.Upstream = target.Format, target.Upstream
			version := asMap(t, s.versionFailed(call, remotecuration.FailedDownload{
				ID: "row", StartedBy: tc.by, Failure: detailedFailure().Brief(""), At: time.Now(),
			})["failure"])
			for _, k := range []string{"class", "side", "step", "code", "file", "address", "addressWithheld", "upstreamName", "target", "status", "retryAfter", "bound", "detail"} {
				if !reflect.DeepEqual(version[k], listed[k]) {
					t.Errorf("the version's row answers %s %v, the list %v", k, version[k], listed[k])
				}
			}
			if version["excerpt"] != nil || version["headers"] != nil {
				t.Errorf("the version's row answers the upstream's answer: %v", version)
			}

			bulk := asMap(t, s.bulkView(ctx, acc, target, queue.Bulk{ID: "bulk", StartedBy: tc.by, Failure: detailedFailure()}, nil)["failure"])
			checkFailure(t, "the bulk", bulk, tc.upstream, tc.addresses)
			checkAttempt(t, "the bulk", bulk, tc.upstream, tc.addresses)
			if _, ok := bulk["stages"]; ok {
				t.Error("the bulk answers stages")
			}

			lim := asMap(t, limitView(target, queue.Limit{Failure: *detailedFailure()}, true, s.failureReader(ctx, target, manages(ctx, acc, target.Key)), time.Now()))
			limit := asMap(t, lim["failure"])
			limitAddresses := tc.manage || tc.config
			checkFailure(t, "the limit", limit, tc.manage, limitAddresses)
			checkAttempt(t, "the limit", limit, tc.manage, limitAddresses)
			if want := map[bool]any{true: "registry.internal.example", false: nil}[limitAddresses]; lim["upstream"] != want {
				t.Errorf("the limit's upstream %v, want %v", lim["upstream"], want)
			}
			if whole["upstreamName"] != nil {
				t.Errorf("an upstream that is no preset has no name: upstreamName %v", whole["upstreamName"])
			}
		})
	}

	t.Run("R-CUR-036 a reader without the configuration's view reads a preset's name in place of the address", func(t *testing.T) {
		hub := downloadTarget{ID: 8, Key: qname.Repo{Project: "p", Key: "hub"}, Format: "oci", Upstream: "https://registry-1.docker.io/", Rules: deliversOnly{}}
		s := New(Options{Access: holdsOnly{}})
		acc, err := edge.Begin(ctx, rowRights{}, authz.Subject{Name: "mia"})
		if err != nil {
			t.Fatal(err)
		}
		f := detailedFailure()
		f.Address = "https://registry-1.docker.io/v2/library/muse/blobs/sha256-0f1e"
		f.Detail = "registry-1.docker.io answered with an error of its own (status 503). A later attempt may succeed. The address asked was " +
			f.Address + " (a query is never shown)."
		for i := range f.Exchanges {
			f.Exchanges[i].Address = strings.Replace(f.Exchanges[i].Address, "registry.internal.example", "registry-1.docker.io", 1)
		}
		row := queue.Row{ID: "row", Name: "library/muse", Version: "latest", StartedBy: other, Origin: remotecuration.OriginPerson, Failure: f}
		got := asMap(t, s.downloadDetail(ctx, acc, hub, row)["failure"])
		checkFailure(t, "the row's GET", got, false, false)
		checkAttempt(t, "the row's GET", got, false, false)
		if got["upstreamName"] != "Docker Hub" || got["detail"] != "Docker Hub answered with an error of its own (status 503). A later attempt may succeed." {
			t.Errorf("upstreamName %v, detail %q, want Docker Hub's name in both", got["upstreamName"], got["detail"])
		}
		lim := asMap(t, limitView(hub, queue.Limit{Failure: *f}, true, s.failureReader(ctx, hub, false), time.Now()))
		if lim["upstream"] != "Docker Hub" {
			t.Errorf("the limit's upstream %v, want Docker Hub", lim["upstream"])
		}
	})

	t.Run("R-CUR-036 a sentence that names no address is kept for a reader without them", func(t *testing.T) {
		f := &remotecuration.Failure{Class: remotecuration.ClassBound, Code: "download_timeout", Address: "https://a.example/x", Detail: "The download took too long."}
		if got := failureView(f, failureReader{remote: "https://a.example/"}, false); got["detail"] != f.Detail || got["address"] != nil || got["addressWithheld"] != true {
			t.Errorf("detail %q, address %v, addressWithheld %v", got["detail"], got["address"], got["addressWithheld"])
		}
		f.Detail = "The engine read a.example:443 and stopped."
		if got := failureView(f, failureReader{remote: "https://a.example/"}, false); strings.Contains(got["detail"].(string), "a.example") {
			t.Errorf("detail %q names the host", got["detail"])
		}
	})

	t.Run("R-REPO-025 a refetch's cause still begins the sentence composed for a reader without the addresses", func(t *testing.T) {
		cause := remotecuration.RefetchCause("corrupt")
		f := &remotecuration.Failure{
			Class: remotecuration.ClassUpstreamError, Code: "upstream_error", Status: 503, Address: "https://a.example/x",
			Detail: cause + " https://a.example/x answered with an error of its own (status 503).",
		}
		got, _ := failureView(f, failureReader{remote: "https://a.example/", name: "Docker Hub"}, false)["detail"].(string)
		if !strings.HasPrefix(got, cause+" Docker Hub answered") || strings.Contains(got, "a.example") {
			t.Errorf("detail %q, want the cause, then the sentence without the host", got)
		}
		f.Detail = "https://a.example/x answered with an error of its own (status 503)."
		if got, _ := failureView(f, failureReader{remote: "https://a.example/"}, false)["detail"].(string); strings.HasPrefix(got, "Quader fetched") {
			t.Errorf("detail %q names a cause the failure did not have", got)
		}
	})

	t.Run("R-CUR-034 a bound says who raises it, and the entry's name goes to who reads the upstream's words alone", func(t *testing.T) {
		const plain = "Quader does not take this: more than 100 times its packed size, and 64 MiB for the archive as a whole, that an archive or one file in it unpacks to. No setting raises this limit."
		const again = " Another attempt ends the same."
		f := &remotecuration.Failure{
			Class: remotecuration.ClassBound, Step: remotecuration.StepParse, Code: "content_refused",
			Bound:  &remotecuration.FailureBound{Key: "archive_ratio", Limit: 100, Value: 101, RaisedBy: errs.RaisedByNobody},
			Detail: plain + " " + remotecuration.AtEntry(`example/a "b". c.bin`) + again,
		}
		got := failureView(f, failureReader{upstream: true, addresses: true}, false)
		if b := asMap(t, got["bound"]); b["key"] != "archive_ratio" || b["raisedBy"] != "nobody" || b["setting"] != nil {
			t.Errorf("the bound %v", b)
		}
		if got["detail"] != f.Detail || got["upstreamWithheld"] != false {
			t.Errorf("a reader of the upstream's words: detail %q, upstreamWithheld %v", got["detail"], got["upstreamWithheld"])
		}
		for name, rd := range map[string]failureReader{"without the upstream's words": {addresses: true}, "without the addresses too": {remote: "https://a.example/"}} {
			got := failureView(f, rd, true)
			if got["detail"] != plain+again || got["upstreamWithheld"] != true {
				t.Errorf("a reader %s: detail %q, upstreamWithheld %v", name, got["detail"], got["upstreamWithheld"])
			}
			if text := fmt.Sprint(got); strings.Contains(text, "example/a") {
				t.Errorf("a reader %s gets the entry's name: %s", name, text)
			}
		}
		// The name cut by the detail's length bound is dropped with its sentence.
		f.Detail = plain + ` The reader stood at the entry "example/a`
		if got := failureView(f, failureReader{addresses: true}, false); got["detail"] != plain {
			t.Errorf("a cut name: detail %q", got["detail"])
		}
		f.Bound = &remotecuration.FailureBound{Key: "spool_bytes", Limit: 1, Value: 2, RaisedBy: errs.RaisedByOperator, Setting: "storage.spool.max_bytes"}
		if b := asMap(t, failureView(f, failureReader{}, false)["bound"]); b["raisedBy"] != "operator" || b["setting"] != "storage.spool.max_bytes" {
			t.Errorf("the spool's bound %v", b)
		}
		f.Bound = &remotecuration.FailureBound{Key: "model_layers", Limit: 1, Value: 2, RaisedBy: errs.RaisedByNobody}
		if b := asMap(t, failureView(f, failureReader{}, false)["bound"]); b["raisedBy"] != "nobody" || b["setting"] != nil {
			t.Errorf("a bound nobody raises: %v", b)
		}
	})

	t.Run("R-CUR-036 upstreamWithheld only where something was kept", func(t *testing.T) {
		f := &remotecuration.Failure{
			Class: remotecuration.ClassNetwork, Step: remotecuration.StepConnect, Code: "upstream_unreachable",
			Exchanges: []remotecuration.FailureExchange{{Role: remotecuration.ExchangeFile, Method: "GET", Address: "https://a.example/x", Status: 200}},
		}
		reader := failureReader{addresses: true}
		if got := failureView(f, reader, true); got["upstreamWithheld"] != false {
			t.Errorf("nothing of the upstream's kept: upstreamWithheld %v", got["upstreamWithheld"])
		}
		f.Exchanges[0].AnsweredHost = "cdn.example"
		if got := failureView(f, reader, true); got["upstreamWithheld"] != true {
			t.Errorf("an answered host kept: upstreamWithheld %v", got["upstreamWithheld"])
		}
		if got := failureView(f, reader, false); got["upstreamWithheld"] != false {
			t.Errorf("the list answers no exchange, so withholds none: upstreamWithheld %v", got["upstreamWithheld"])
		}
	})

	t.Run("R-CUR-036 a failure kept before whose it is says the class's side", func(t *testing.T) {
		got := failureView(&remotecuration.Failure{Class: remotecuration.ClassTLS, Step: remotecuration.StepTLS, Code: "tls_untrusted"}, failureReader{}, false)
		if got["side"] != remotecuration.SideConnection || got["retry"] != nil || got["bound"] != nil || got["trace"] != nil {
			t.Errorf("side %v, retry %v, bound %v, trace %v", got["side"], got["retry"], got["bound"], got["trace"])
		}
	})
}

// checkMeasured asserts what Quader measured or decided, which every reader reads (R-CUR-036).
func checkMeasured(t *testing.T, what string, f map[string]any) {
	t.Helper()
	for _, k := range []string{"side", "retry", "bound", "received", "expected", "trace", "job"} {
		if f[k] == nil {
			t.Errorf("%s: %s is null, every reader reads what Quader measured", what, k)
		}
	}
	if r, _ := f["retry"].(map[string]any); r["decision"] != remotecuration.RetryAgain || r["reason"] != remotecuration.RetryMayPass || r["at"] == nil {
		t.Errorf("%s: retry %v", what, f["retry"])
	}
}

// checkAttempt asserts the attempt's exchanges and earlier attempts of a whole failure: every member to every reader, the answered host
// to an upstream reader alone, the addresses to who reads them.
func checkAttempt(t *testing.T, what string, f map[string]any, upstream, addresses bool) {
	t.Helper()
	xs, _ := f["exchanges"].([]map[string]any)
	if len(xs) != 2 {
		t.Fatalf("%s: exchanges %v", what, f["exchanges"])
	}
	for _, k := range []string{"role", "method", "status", "contentType", "received", "expected", "ms"} {
		if xs[1][k] == nil {
			t.Errorf("%s: the file's exchange has no %s", what, k)
		}
	}
	if (xs[1]["answeredHost"] != nil) != upstream {
		t.Errorf("%s: answeredHost %v, want present %v", what, xs[1]["answeredHost"], upstream)
	}
	for _, x := range xs {
		if (x["address"] != nil) != addresses {
			t.Errorf("%s: an exchange's address %v, want present %v", what, x["address"], addresses)
		}
	}
	if e, _ := f["earlier"].([]map[string]any); len(e) != 10 || e[0]["attempt"] != 10 || e[0]["side"] != remotecuration.SideUpstream {
		t.Errorf("%s: earlier %v", what, f["earlier"])
	}
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%T, want an object", v)
	}
	return m
}

// failingDescriber says every error as the attempt's failure of a 503 the upstream answered behind a redirect.
type failingDescriber struct{}

func (failingDescriber) Attempt(ctx context.Context) context.Context { return ctx }

func (failingDescriber) Describe(_ context.Context, err error) remotecuration.Failure {
	return remotecuration.Failure{
		Class: remotecuration.ClassUpstreamError, Side: remotecuration.SideUpstream, Step: remotecuration.StepStatus, Code: errs.CodeUpstreamError,
		Address: "https://registry.internal.example/library/muse/tags", Status: 503, Excerpt: "<html>503 on proxy-7.corp</html>", Detail: err.Error(),
		Exchanges: []remotecuration.FailureExchange{{
			Role: remotecuration.ExchangePlan, Method: "GET",
			Address: "https://registry.internal.example/library/muse/tags", Status: 503, Received: 33, Ms: 20, AnsweredHost: "edge.internal.example",
		}},
		Earlier: []remotecuration.EarlierAttempt{{Attempt: 1, Class: remotecuration.ClassUpstreamError}},
	}
}

// TestR_CUR_036_APreviewThatCouldNotReadTheVersionsSaysWhy: a download's or a sync's preview refused because the upstream's versions
// could not be read answers its problem with the extension failure in a row's failure's form, without stages and earlier attempts;
// a preview has no starter, so what the upstream wrote goes to a holder of manage alone (R-CUR-036, Q-CUR-322). A refusal that is not
// the upstream's keeps its problem as it was. Unit, microseconds, a failure of a few hundred bytes.
func TestR_CUR_036_APreviewThatCouldNotReadTheVersionsSaysWhy(t *testing.T) {
	ctx := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01", Name: "mia"})
	target := downloadTarget{ID: 7, Key: qname.Repo{Project: "p", Key: "r"}, Format: "ollama"}
	s := New(Options{RemoteDownloads: RemoteDownloadsServices{Describer: failingDescriber{}}})
	unread := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's answer could not be read for the catalogue.",
		errs.WithExtension("other", 1))
	for _, manage := range []bool{false, true} {
		t.Run("R-CUR-036 manage "+map[bool]string{false: "no", true: "yes"}[manage], func(t *testing.T) {
			acc, err := edge.Begin(ctx, rowRights{manage: manage}, authz.Subject{Name: "mia"})
			if err != nil {
				t.Fatal(err)
			}
			got := s.previewFailure(ctx, acc, target, unread)
			ee, ok := errs.As(got)
			if !ok || ee.Code != errs.CodeUpstreamError || ee.Status() != 502 || ee.Extensions["other"] != 1 {
				t.Fatalf("the problem %v", got)
			}
			f := asMap(t, ee.Extensions["failure"])
			if f["class"] != remotecuration.ClassUpstreamError || f["status"] != 503 || (f["address"] != nil) != manage || f["at"] == nil {
				t.Errorf("the failure %v, want the address only to manage, the caller reading no configuration (Q-CUR-325)", f)
			}
			if _, ok := f["stages"]; ok {
				t.Error("a preview's failure has stages")
			}
			if _, ok := f["earlier"]; ok {
				t.Error("a preview's failure has earlier attempts")
			}
			xs, _ := f["exchanges"].([]map[string]any)
			if len(xs) != 1 || (xs[0]["answeredHost"] != nil) != manage || (f["excerpt"] != nil) != manage || f["upstreamWithheld"] != !manage {
				t.Errorf("manage %v: excerpt %v, exchanges %v, withheld %v", manage, f["excerpt"], xs, f["upstreamWithheld"])
			}
			if _, ok := unread.Extensions["failure"]; ok {
				t.Error("the catalogue's error was changed in place")
			}
		})
	}

	// A timeout answers 504 with the failure, and the document declares that answer as it declares the 502 (Q-CUR-334).
	t.Run("R-CUR-036 a timeout is a 504 the document declares", func(t *testing.T) {
		acc, err := edge.Begin(ctx, rowRights{manage: true}, authz.Subject{Name: "mia"})
		if err != nil {
			t.Fatal(err)
		}
		late := errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout, "The upstream did not answer in time.")
		if ee, ok := errs.As(s.previewFailure(ctx, acc, target, late)); !ok || ee.Status() != 504 || ee.Extensions["failure"] == nil {
			t.Fatalf("the timeout's problem %v", ee)
		}
		op := specDocument(t).Paths.Find("/api/v1/projects/{projectKey}/repositories/{repoKey}/downloads/preview").Post
		for _, code := range []int{502, 504} {
			r := op.Responses.Status(code)
			if r == nil || r.Value.Content.Get("application/problem+json") == nil ||
				r.Value.Content.Get("application/problem+json").Schema.Ref != "#/components/schemas/RemoteDownloadPreviewProblem" {
				t.Errorf("previewRemoteDownload declares no %d with the failure", code)
			}
		}
	})

	t.Run("R-CUR-036 a refusal that is not the upstream's has no failure", func(t *testing.T) {
		acc, err := edge.Begin(ctx, rowRights{manage: true}, authz.Subject{Name: "mia"})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range []error{
			errs.E(errs.NotFound, errs.CodeCatalogueNotFound, "The upstream does not list muse 1.0."),
			errs.E(errs.RateLimited, errs.CodeCatalogueBudgetExhausted, "The budget is used up."),
			errors.New("no shape"),
		} {
			if got := s.previewFailure(ctx, acc, target, e); !errors.Is(got, e) {
				t.Errorf("%v became %v", e, got)
			}
		}
	})
}
