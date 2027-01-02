package v1

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/osv"
	"github.com/guided-traffic/quader/internal/vuln/report"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// TestR_VULN_020_DetailsAreSanitized: the advisory's Markdown is untrusted; the HTML member is the README sanitizer's output.
func TestR_VULN_020_DetailsAreSanitized(t *testing.T) {
	rd, err := readme.New(readme.Options{MaxSourceBytes: 1 << 16})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{o: Options{Packages: PackageServices{Readme: rd}}}
	got := s.detailsHTML("# Title\n\n<script>alert(1)</script>\n\n[x](javascript:alert(1)) <img src=x onerror=alert(1)> **bold**")
	for _, bad := range []string{"<script", "javascript:", "onerror", "alert(1)>"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q survived in %s", bad, got)
		}
	}
	if !strings.Contains(got, "<strong>bold</strong>") || !strings.Contains(got, "Title") {
		t.Errorf("the Markdown was not rendered: %s", got)
	}
	// Without a renderer the text is escaped, never passed through.
	if got := (&Server{}).detailsHTML("<script>x</script>"); strings.Contains(got, "<script") {
		t.Errorf("unrendered: %s", got)
	}
}

// TestR_VULN_020_ExportRowProtectsFormulas: a cell that starts like a formula gets the apostrophe.
func TestR_VULN_020_ExportRowProtectsFormulas(t *testing.T) {
	f := report.Finding{Row: store.Row{ID: "i", Package: `=HYPERLINK("http://x")`, Summary: "+1", Version: "-1", Repository: "@r", DetectedAt: time.Unix(0, 0), CVSSScore: -1}}
	row := exportRow(f)
	if len(row) != len(exportHeader()) {
		t.Fatalf("%d cells for %d columns", len(row), len(exportHeader()))
	}
	for _, c := range []string{"summary", "project", "repository", "package"} {
		if i := slices.Index(exportHeader(), c); !strings.HasPrefix(row[i], "'") {
			t.Errorf("%s = %q", c, row[i])
		}
	}
}

func TestR_VULN_020_Patch(t *testing.T) {
	req, err := findingPatch([]byte(`{"status":"dismissed","dismissalReason":"mitigated","comment":null}`))
	if err != nil || req.Status != "dismissed" || !req.HasReason || !req.HasComment || req.Comment != "" {
		t.Fatalf("%+v %v", req, err)
	}
	for _, bad := range []string{`{"status":null}`, `{"status":1}`, `{"id":"x"}`, `[]`} {
		if _, err := findingPatch([]byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

// TestR_VULN_031_TheEndOfADismissal: the merge patch and the bulk body carry dismissedUntil, an RFC 3339 time or null; the
// finding and the export name it.
func TestR_VULN_031_TheEndOfADismissal(t *testing.T) {
	req, err := findingPatch([]byte(`{"status":"dismissed","dismissalReason":"risk_accepted","dismissedUntil":"2027-02-26T23:59:59+01:00"}`))
	if err != nil || !req.HasUntil || req.DismissedUntil == nil || !req.DismissedUntil.Equal(time.Date(2027, 2, 26, 22, 59, 59, 0, time.UTC)) {
		t.Fatalf("%+v %v", req, err)
	}
	req, err = findingPatch([]byte(`{"dismissedUntil":null}`))
	if err != nil || !req.HasUntil || req.DismissedUntil != nil {
		t.Fatalf("null: %+v %v", req, err)
	}
	for _, bad := range []string{`{"dismissedUntil":1}`, `{"dismissedUntil":"tomorrow"}`, `{"dismissedUntil":"2027-02-26"}`} {
		if _, err := findingPatch([]byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	id := "01933b2a-7c1e-7d10-9a4b-3f0e2c1d0a11"
	reason, until := "risk_accepted", time.Now().Add(90*24*time.Hour).UTC().Format(time.RFC3339)
	req, err = bulkRequest(setStatusBody{IDs: []string{id}, Status: "dismissed", DismissalReason: &reason, DismissedUntil: &until})
	if err != nil || !req.HasUntil || req.DismissedUntil == nil {
		t.Fatalf("bulk: %+v %v", req, err)
	}
	if req, err = bulkRequest(setStatusBody{IDs: []string{id}, Status: "dismissed", DismissalReason: &reason}); err != nil || !req.HasUntil || req.DismissedUntil != nil {
		t.Fatalf("a bulk dismissal without an end has none: %+v %v", req, err)
	}
	if _, err := bulkRequest(setStatusBody{IDs: []string{id}, Status: "confirmed", DismissedUntil: &until}); err == nil {
		t.Error("an end with another status accepted")
	}
	end := time.Date(2027, 2, 26, 22, 59, 59, 0, time.UTC)
	f := report.Finding{Row: store.Row{ID: "i", DetectedAt: time.Unix(0, 0), CVSSScore: -1, DismissedUntil: &end}}
	if got := toFinding(f).DismissedUntil; got == nil || !got.Equal(end) {
		t.Errorf("toFinding: %v", got)
	}
	if got := findingFor(report.Caller{Anonymous: true}, f).DismissedUntil; got != nil {
		t.Errorf("an anonymous caller is told the end: %v", got)
	}
	if row, i := exportRow(f), slices.Index(exportHeader(), "dismissedUntil"); row[i] != "2027-02-26T22:59:59Z" {
		t.Errorf("export: %v", row)
	}
}

func TestR_VULN_020_FilterParsing(t *testing.T) {
	spec := findingListSpec()
	for _, bad := range []string{"severity=urgent", "status=x", "kind=y", "blocked=maybe", "blockReason=z", "detectedFrom=now", "unknown=1"} {
		r := httptest.NewRequest("GET", "/x?"+bad, nil)
		lq, err := ParseList(r, spec, edgetest.Paging(apiCfg()))
		if err == nil {
			_, err = findingFilter(lq, &report.Snapshot{}, report.Caller{}, true)
		}
		if err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

// TestR_VULN_030_TheFilterAndTheSortByTheScore: epssFrom is a probability from 0 to 1 read in the stored 1/100,000; it and the sort by the
// score answer 400 while the source is off (Q-VULN-373); a finding carries its score and percentile, and the export two columns for them.
func TestR_VULN_030_TheFilterAndTheSortByTheScore(t *testing.T) {
	parse := func(query string, on bool) (store.Filter, ListQuery, error) {
		lq, err := ParseList(httptest.NewRequest("GET", "/x?"+query, nil), findingListSpec(), edgetest.Paging(apiCfg()))
		if err != nil {
			return store.Filter{}, lq, err
		}
		f, err := findingFilter(lq, &report.Snapshot{}, report.Caller{}, on)
		return f, lq, err
	}
	if f, lq, err := parse("epssFrom=0.1&sort=-epss", true); err != nil || f.EPSSFrom == nil || *f.EPSSFrom != 10000 || findingOrder(lq) != (store.Order{Sort: "epss", Desc: true}) {
		t.Errorf("on: %+v %v", f.EPSSFrom, err)
	}
	if f, _, err := parse("epssFrom=0.000004", true); err != nil || *f.EPSSFrom != 0 {
		t.Errorf("rounding: %v %v", f.EPSSFrom, err)
	}
	for _, c := range []struct {
		query string
		on    bool
		want  string
	}{
		{"epssFrom=1.5", true, "from 0 to 1"},
		{"epssFrom=-0.1", true, "from 0 to 1"},
		{"epssFrom=NaN", true, "from 0 to 1"},
		{"epssFrom=a", true, "from 0 to 1"},
		{"epssFrom=0.1&epssFrom=0.2", true, "once"},
		{"epssFrom=0.1", false, "EPSS"},
		{"sort=-epss", false, "EPSS"},
		{"sort=epss", false, "EPSS"},
	} {
		if _, _, err := parse(c.query, c.on); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s (on %v): %v, want %q", c.query, c.on, err, c.want)
		}
	}
	if f, _, err := parse("severity=high", false); err != nil || f.EPSSFrom != nil {
		t.Errorf("off without the score: %+v %v", f, err)
	}

	f := report.Finding{Row: store.Row{ID: "i", DetectedAt: time.Unix(0, 0), CVSSScore: -1, EPSS: 94512, EPSSPercentile: 99987}}
	out := toFinding(f)
	if out.Epss != nil {
		t.Error("toFinding names a score without its source")
	}
	withEPSS(&out, f)
	if out.Epss == nil || *out.Epss != float32(0.94512) || *out.EpssPercentile != float32(0.99987) {
		t.Errorf("withEPSS: %v %v", out.Epss, out.EpssPercentile)
	}
	none := report.Finding{Row: store.Row{ID: "j", DetectedAt: time.Unix(0, 0), CVSSScore: -1, EPSS: -1, EPSSPercentile: -1}}
	out = toFinding(none)
	if withEPSS(&out, none); out.Epss != nil || out.EpssPercentile != nil {
		t.Error("a finding without a score carries one")
	}
	h := exportHeader()
	e, p := slices.Index(h, "epss"), slices.Index(h, "epssPercentile")
	if row := exportRow(f); e < 0 || row[e] != "0.94512" || row[p] != "0.99987" {
		t.Errorf("export: %v", row)
	}
	if row := exportRow(none); row[e] != "" || row[p] != "" {
		t.Errorf("export without a score: %v", row)
	}
	src := toEPSSSource(&report.EPSSInfo{Source: osv.EPSSSource(), Attribution: osv.EPSSAttribution, ModelVersion: "v2025.03.14", ScoreDate: "2026-12-14"})
	if src == nil || src.Url != "https://www.first.org/epss" || !strings.Contains(src.Attribution, "FIRST") || *src.ModelVersion != "v2025.03.14" || src.ScoreDate.Format(time.DateOnly) != "2026-12-14" {
		t.Errorf("source: %+v", src)
	}
	if toEPSSSource(nil) != nil {
		t.Error("a source while it is off")
	}
}

// TestR_VULN_020_WhoTriagedIsToldToInternalCallersOnly: the detail of a finding names who triaged and blocked it, and carries what they
// wrote, for an internal caller at the main installation's own door alone; another caller, a member of the project and a holder of
// vulnerabilities:triage too, reads that an account did it and when, never an id, and a change of Quader's own stays one of Quader's.
// Unit, fakes, milliseconds.
func TestR_VULN_020_WhoTriagedIsToldToInternalCallersOnly(t *testing.T) {
	const id, name, words = "0192f0c4-0000-4000-8000-00000000000a", "olga", "Not reachable, see ticket OPS-4711."
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	d := report.Detail{
		Finding: report.Finding{Blocked: true, BlockReason: vuln.BlockTriage, Row: store.Row{
			ID: "0192f0c4-0000-4000-8000-0000000000f1", Repository: "web/npm-local", Status: vuln.StatusBlocked,
			Comment: words, StatusChangedAt: at, StatusChangedBy: id, StatusChangedByName: name,
		}},
		History: []store.Event{
			{At: at, Change: "status_changed", From: "confirmed", To: "blocked", Comment: words, ActorID: id, ActorName: name},
			{At: at, Change: "detected", To: "needs_triage"},
		},
	}
	member := func(project string) projectCaller {
		return projectCaller{members: map[string]authz.ProjectRole{project: authz.ProjectRoleReader}}
	}
	for what, access := range map[string]projectCaller{
		"no member":                          {},
		"a member of the project":            member("web"),
		"a holder of projects:read":          {caps: map[string]bool{"projects:read": true}},
		"a holder of vulnerabilities:triage": {caps: map[string]bool{"vulnerabilities:triage": true}},
	} {
		s := New(Options{Access: access})
		for _, caller := range namesFor {
			t.Run(caller.name+", "+what, func(t *testing.T) {
				b, err := json.Marshal(s.toDetail(caller.ctx(t.Context()), d, nil))
				if err != nil {
					t.Fatal(err)
				}
				var got struct {
					Comment   any
					BlockedBy map[string]any
					History   []map[string]any
				}
				if err := json.Unmarshal(b, &got); err != nil {
					t.Fatal(err)
				}
				var who any
				actor, comment := map[string]any{"id": nil, "name": nil}, any(nil)
				if caller.names {
					actor = map[string]any{"id": id, "name": name}
					who, comment = actor, words
				}
				if !reflect.DeepEqual(got.Comment, comment) || !reflect.DeepEqual(got.BlockedBy, map[string]any{"at": "2026-12-01T09:00:00Z", "principal": who, "comment": comment}) {
					t.Errorf("comment %v, blockedBy %v; want %v by %v", got.Comment, got.BlockedBy, comment, who)
				}
				if len(got.History) != 2 || !reflect.DeepEqual(got.History[0]["actor"], any(actor)) || !reflect.DeepEqual(got.History[0]["comment"], comment) {
					t.Errorf("history %v, want %v by %v first", got.History, comment, actor)
				} else if got.History[1]["actor"] != nil {
					t.Errorf("a change of Quader's own names %v", got.History[1]["actor"])
				}
				if told := strings.Contains(string(b), name) || strings.Contains(string(b), id); told != caller.names {
					t.Errorf("the answer names the account: %v\n%s", told, b)
				}
			})
		}
	}
}
