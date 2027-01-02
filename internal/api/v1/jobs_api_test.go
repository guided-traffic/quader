package v1

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// R-OPS-019, Q-OPS-186: the error column of a job row is answered as the declared JobError.
func TestR_OPS_019_TheErrorOfAJobRowBecomesAJobError(t *testing.T) {
	row := func(errCol string) q.GetJobViewRow {
		r := q.GetJobViewRow{Kind: "probe", State: "failed", Attempt: 2, MaxAttempts: 3}
		if errCol != "" {
			r.Error = []byte(errCol)
		}
		r.ID = pgtype.UUID{Valid: true}
		return r
	}

	t.Run("all three members", func(t *testing.T) {
		e := toJob(t.Context(), row(`{"code":"job_failed","detail":"x","attempt":2}`)).Error
		if e == nil || string(e.Code) != "job_failed" || e.Detail == nil || *e.Detail != "x" || e.Attempt == nil || *e.Attempt != 2 {
			t.Fatalf("%+v", e)
		}
	})
	t.Run("a code alone", func(t *testing.T) {
		e := toJob(t.Context(), row(`{"code":"cancelled"}`)).Error
		if e == nil || string(e.Code) != "cancelled" || e.Detail != nil || e.Attempt != nil {
			t.Fatalf("%+v", e)
		}
	})
	t.Run("the reaper's error has no attempt", func(t *testing.T) {
		e := toJob(t.Context(), row(`{"code":"attempts_exhausted","detail":"the lease expired on the last attempt"}`)).Error
		if e == nil || e.Detail == nil || !strings.Contains(*e.Detail, "lease expired") || e.Attempt != nil {
			t.Fatalf("%+v", e)
		}
	})
	t.Run("a job that waits for the object store says for what, since when and how often it was tried, and no other does", func(t *testing.T) {
		const members = `"reason":"store_full","detail":"x","since":"2027-01-02T05:06:07Z","tries":6}`
		e := toJob(t.Context(), row(`{"code":"waiting_for_store",`+members)).Error
		if e == nil || !e.Code.Valid() || e.Reason == nil || !e.Reason.Valid() || e.Since == nil || e.Since.Format(time.RFC3339) != "2027-01-02T05:06:07Z" ||
			e.Tries == nil || *e.Tries != 6 || e.Attempt != nil {
			t.Fatalf("%+v", e)
		}
		if e := toJob(t.Context(), row(`{"code":"job_failed",`+members)).Error; e == nil || e.Reason != nil || e.Since != nil || e.Tries != nil {
			t.Errorf("an attempt that counted: %+v", e)
		}
	})
	t.Run("SQL NULL, JSON null, a row without a code and a row that is no object are no error", func(t *testing.T) {
		for _, col := range []string{"", "null", `{"detail":"x"}`, `{"code":""}`, `[1]`, `"text"`, `{`} {
			if e := toJob(t.Context(), row(col)).Error; e != nil {
				t.Errorf("%q gave %+v", col, e)
			}
		}
	})
	t.Run("a member the schema does not declare is not answered", func(t *testing.T) {
		body, err := json.Marshal(toJob(t.Context(), row(`{"code":"job_failed","secret":"s3cr3t"}`)))
		if err != nil || strings.Contains(string(body), "s3cr3t") || strings.Contains(string(body), "secret") {
			t.Fatalf("%s %v", body, err)
		}
	})
}

// R-OPS-019, Q-OPS-186: a result that is an object reaches the API, the shape of every job kind.
func TestR_OPS_019_TheResultOfAJobRowIsAnObject(t *testing.T) {
	r := q.GetJobViewRow{Kind: "vuln-sync-osv", State: "succeeded", Result: []byte(`{"ecosystems":[{"ecosystem":"npm","rejected":1}]}`)}
	got := toJob(t.Context(), r).Result
	if got == nil || (*got)["ecosystems"] == nil {
		t.Fatalf("%v", got)
	}
}

// R-API-015, Q-UI-1885: the units a job's progress counts are one closed list. The schema JobProgressUnit, whose values the screens
// translate, holds exactly the units the handlers can save (jobs.Units), so a unit added on one side fails here until the other has it;
// a row's unit reaches the API as its code, and a stored text that is no unit is answered as none.
func TestR_API_015_TheProgressUnitsAreTheOnesTheJobsDeclare(t *testing.T) {
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Enum []string `yaml:"enum"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	decodeEmbedded(t, &doc)
	var declared []string
	for _, u := range jobs.Units() {
		declared = append(declared, string(u))
	}
	schema := slices.Clone(doc.Components.Schemas["JobProgressUnit"].Enum)
	slices.Sort(schema)
	slices.Sort(declared)
	if !slices.Equal(schema, declared) {
		t.Fatalf("JobProgressUnit = %v, jobs.Units = %v", schema, declared)
	}
	row := func(unit string) q.GetJobViewRow {
		r := q.GetJobViewRow{Kind: "repository-deletion", State: "running", ProgressDone: pgtype.Int8{Int64: 3, Valid: true}}
		r.ProgressUnit = pgtype.Text{String: unit, Valid: true}
		return r
	}
	for _, u := range jobs.Units() {
		if p := toJob(t.Context(), row(string(u))).Progress; p == nil || p.Unit == nil || string(*p.Unit) != string(u) {
			t.Errorf("the unit %s is answered as %+v", u, p)
		}
	}
	if p := toJob(t.Context(), row("pairs")).Progress; p == nil || p.Unit != nil || p.Done != 3 {
		t.Errorf("a stored text that is no unit is answered as %+v", p)
	}
}

// R-API-015, R-OPS-019: who started a job is told to an internal caller at the main installation's own door and, to every caller, of the
// jobs it started itself, which is what offers a person the cancelling of their own job; for every other caller it is null and the job
// stays (Q-API-15270). Unit, microseconds.
func TestR_API_015_R_OPS_019_WhoStartedAJobIsToldToInternalCallersAndToThemselves(t *testing.T) {
	const own, other = "0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e11", "0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e22"
	for _, caller := range namesFor {
		ctx := caller.ctx(t.Context())
		if p := httpcaller.PrincipalFrom(ctx); !p.Anonymous {
			p.ID = own
			ctx = httpcaller.WithPrincipal(ctx, p)
		}
		for by, told := range map[string]bool{own: caller.names || callerID(ctx) == own, other: caller.names, "": false} {
			r := q.GetJobViewRow{Kind: "gc", State: "running"}
			if by != "" {
				if err := r.CreatedBy.Scan(by); err != nil {
					t.Fatal(err)
				}
			}
			want := map[string]any{"kind": "gc", "state": "running", "triggeredBy": nil}
			if told {
				want["triggeredBy"] = by
			}
			t.Run(caller.name+" of a job started by "+by, func(t *testing.T) { wantMembers(t, toJob(ctx, r), want) })
		}
	}
}
