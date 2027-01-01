package v1

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

func TestR_REPO_014_BatchBodies(t *testing.T) {
	t.Run("R-REPO-014 R-API-012 ifMatch is a config_version, an entity tag or *; absent is the 428 of the service", func(t *testing.T) {
		str := func(s string) *string { return &s }
		cases := []struct {
			in   *string
			want repository.Precondition
		}{
			{nil, repository.Precondition{}},
			{str("*"), repository.MatchAny()},
			{str("3"), repository.MatchVersion(3)},
			{str(`"3"`), repository.MatchVersion(3)},
			{str(`"3.1765000000000000"`), repository.MatchVersion(3)}, // the tag of a read, with its activity suffix
		}
		for _, c := range cases {
			got, err := batchIfMatch(c.in)
			if err != nil || got != c.want {
				t.Errorf("%v: %+v, %v", c.in, got, err)
			}
		}
		for _, bad := range []string{"", "0", "abc", `W/"3"`} {
			_, err := batchIfMatch(str(bad))
			if e, _ := errs.As(err); e == nil || e.Status() != 422 || e.Fields[0].Pointer != "/ifMatch" {
				t.Errorf("%q: %v", bad, err)
			}
		}
	})

	t.Run("R-REPO-014 R-API-013 an entry's patch is read like the body of PATCH, its pointers below /patch", func(t *testing.T) {
		doc, err := batchPatch([]byte(`{"description":"x","updatedAt":"2030-01-01T00:00:00Z","project":"web"}`), "web")
		if err != nil || string(doc) != `{"description":"x"}` {
			t.Fatalf("%s, %v", doc, err)
		}
		_, err = batchPatch([]byte(`{"excludePattern":["a"]}`), "web")
		if e, _ := errs.As(err); e == nil || e.Status() != 400 || e.Fields[0].Pointer != "/patch/excludePattern" {
			t.Fatalf("unknown member: %v", err)
		}
		_, err = batchPatch([]byte(`{"project":"mobile"}`), "web")
		if e, _ := errs.As(err); e == nil || e.Status() != 422 || e.Fields[0].Pointer != "/patch/project" {
			t.Fatalf("another project: %v", err)
		}
	})

	t.Run("R-REPO-014 a document of batch-create is read like the body of a create", func(t *testing.T) {
		if _, err := batchDocument([]byte(`{"key":"a-repo","class":"local","format":"generic","lifecycle":"active"}`), "web"); err != nil {
			t.Fatal(err)
		}
		_, err := batchDocument([]byte(`{"key":"a-repo","class":"local","format":"generic","excludePattern":[]}`), "web")
		if e, _ := errs.As(err); e == nil || e.Status() != 400 || e.Fields[0].Pointer != "/excludePattern" {
			t.Fatalf("unknown member: %v", err)
		}
	})

	t.Run("R-REPO-014 a result of batch-delete is the job, the virtual repository gone, or the refusal's problem", func(t *testing.T) {
		job := batchDeleteOutcome(nil, repository.BatchDeleted{Key: "a", Result: repository.DeleteResult{JobID: "0198a000-0000-7000-8000-000000000001", JobState: "queued"}})
		gone := batchDeleteOutcome(nil, repository.BatchDeleted{Key: "b", Result: repository.DeleteResult{Done: true}})
		refused := batchDeleteOutcome(nil, repository.BatchDeleted{Key: "c", Err: errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no repository")})
		if job.Status != 202 || job.Job == nil || job.Job.Kind != repository.DeleteJobKind || gone.Status != 204 || gone.Job != nil {
			t.Fatalf("job %+v, gone %+v", job, gone)
		}
		if refused.Status != 404 || refused.Problem == nil || refused.Problem.Code != errs.CodeRepositoryNotFound {
			t.Fatalf("refused %+v", refused)
		}
	})
}

// TestR_REPO_014_ABatchPastItsBodysBoundSaysWhatHelps: the 413 of a batch names the bound of the body, by its bytes or by its values, and
// says that fewer entries help, because repositories.batch_limit may allow more entries than the body holds. Unit, milliseconds; the
// largest body is the 1.6 million zeros of the values' bound.
func TestR_REPO_014_ABatchPastItsBodysBoundSaysWhatHelps(t *testing.T) {
	const pattern = "POST /api/v1/projects/{projectKey}/repositories/batch-create"
	for _, c := range []struct {
		name, body string
		limit      int64
		says       string
	}{
		{
			"its bytes", `{"repositories":["` + strings.Repeat("a", 2<<10) + `"]}`, 2 << 10,
			"The request body is larger than 2 KiB (api.max_configuration_body_bytes), the most of one batch, whatever number of entries " +
				"repositories.batch_limit allows. Nothing was done; send fewer entries in one request.",
		},
		{
			"its values", `{"repositories":` + zeros(repositoryBatchValues) + `}`, 8 << 20,
			"The request body holds more than 1,600,000 values, the most of one batch, whatever number of entries repositories.batch_limit allows. " +
				"Nothing was done; send fewer entries in one request.",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(c.body))
			r.Header.Set("Content-Type", MediaJSON)
			_, err := readBatchBody(httptest.NewRecorder(), withBodyBounds(r, testDocument(t).ops[pattern]), c.limit)
			if e := asProblem(t, err); e.Status() != http.StatusRequestEntityTooLarge || e.Code != errs.CodeTooLarge || e.Detail != c.says {
				t.Fatalf("%d %s %q", e.Status(), e.Code, e.Detail)
			}
		})
	}
}
