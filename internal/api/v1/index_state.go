package v1

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// IndexUnitState is the state of one unit of a repository's index (a Debian suite, an RPM root) as the index state read reports it
// (R-API-090, R-REPO-081).
type IndexUnitState struct {
	Unit         string
	ChangeSeq    int64
	PublishedSeq int64
	Generation   int64
	// PublishedAt is the time the published generation is dated with (a Release's Date); nil before the first build.
	PublishedAt *time.Time
	State       string
	Reason      string
	SignedBy    []string
	// Apk are the facts of an apk architecture directory (Q-REPO-673); nil for a unit of another format.
	Apk *ApkUnitFacts
	// Deb are the facts of a Debian suite; nil for a unit of another format.
	Deb *DebUnitFacts
}

// DebUnitFacts are what a Debian suite adds to its unit's state (R-DEB-014).
type DebUnitFacts struct {
	// Components are the components the published generation lists (Q-DEB-152).
	Components []string
	// MergedDates is, for a virtual suite, the Date of each remote member's release its last build merged, by the member's full name, as
	// the member list writes it (repository.MemberRef, H-727).
	MergedDates map[string]time.Time
	// Release is the release of Debian or Ubuntu the suite's codename names, judged against the end-of-life data (Q-VULN-340); nil for a
	// suite whose name names none.
	Release *runtimeeol.Verdict
}

// IndexStateService reads the index state of the local and virtual repositories of one format that builds its index (R-API-090). The
// composition root offers one per such format (Options.IndexStates).
type IndexStateService interface {
	// State lists the units of the repository.
	State(ctx context.Context, repoID int64) ([]IndexUnitState, error)
	// Wait returns the unit once its published number has reached seq, or after max with the state it has reached; found is false for
	// a unit the repository does not have. It holds no transaction (Q-DEB-25).
	Wait(ctx context.Context, repoID int64, unit string, seq int64, max time.Duration) (s IndexUnitState, found bool, err error)
	// MaxWait is the format's index_wait_max (deb.index_wait_max).
	MaxWait() time.Duration
}

type indexUnitJSON struct {
	Unit         string       `json:"unit"`
	ChangeSeq    int64        `json:"changeSeq"`
	PublishedSeq int64        `json:"publishedSeq"`
	Generation   int64        `json:"generation"`
	PublishedAt  *time.Time   `json:"publishedAt,omitempty"`
	State        string       `json:"state"`
	Reason       *string      `json:"reason,omitempty"`
	SignedBy     *[]string    `json:"signedBy,omitempty"`
	Deb          *debUnitJSON `json:"deb,omitempty"`
	Apk          *apkUnitJSON `json:"apk,omitempty"`
}

// ApkUnitFacts are what an apk architecture directory adds to its unit's state (R-APK-022).
type ApkUnitFacts struct {
	// Packages counts the directory's live packages, which its indexes list.
	Packages int64
}

type apkUnitJSON struct {
	Packages int64 `json:"packages"`
}

type debUnitJSON struct {
	Components []string `json:"components"`
	// MemberReleases is set for a virtual repository's suite and a caller who may read its configuration only.
	MemberReleases *[]memberReleaseJSON `json:"memberReleases,omitempty"`
	// Release is the release the suite's codename names with its end of life (Q-VULN-340).
	Release *gen.VulnerabilityRuntime `json:"release,omitempty"`
}

type memberReleaseJSON struct {
	Member string    `json:"member"`
	Date   time.Time `json:"date"`
}

// memberReleases lists the merged release Date of each remote member of a virtual repository in member order, under the name the
// member list writes, which is the name the build records it by (H-727).
func memberReleases(v repository.Repository, dates map[string]time.Time) []memberReleaseJSON {
	out := []memberReleaseJSON{}
	for _, m := range v.Members() {
		name := repository.MemberRef(v.Name.Project, m.Name)
		if d, ok := dates[name]; ok {
			out = append(out, memberReleaseJSON{Member: name, Date: d.UTC()})
		}
	}
	return out
}

// unitBody is the answer of one unit; members is the virtual repository whose member releases its caller may read, nil otherwise.
func unitBody(s IndexUnitState, members *repository.Repository) indexUnitJSON {
	out := indexUnitJSON{
		Unit: s.Unit, ChangeSeq: s.ChangeSeq, PublishedSeq: s.PublishedSeq, Generation: s.Generation, PublishedAt: s.PublishedAt, State: s.State,
	}
	if a := s.Apk; a != nil {
		out.Apk = &apkUnitJSON{Packages: a.Packages}
	}
	if s.State == string(gen.IndexUnitStateFailed) && s.Reason != "" {
		out.Reason = &s.Reason
	}
	if len(s.SignedBy) > 0 {
		out.SignedBy = &s.SignedBy
	}
	if d := s.Deb; d != nil {
		out.Deb = &debUnitJSON{Components: append([]string{}, d.Components...)}
		if d.Release != nil {
			r := toRuntime(*d.Release)
			out.Deb.Release = &r
		}
		if members != nil {
			rel := memberReleases(*members, d.MergedDates)
			out.Deb.MemberReleases = &rel
		}
	}
	return out
}

// waitForError is the answer to a wait list that does not parse or names too many units.
func waitForError(err error) error {
	if errors.Is(err, indexbuild.ErrWaitForTooMany) {
		return errs.E(errs.Invalid, errs.CodeValidation, "waitFor names too many units.",
			errs.WithFields(errs.FieldError{Pointer: "/waitFor", Code: "out_of_range", Detail: "at most 64 units"}))
	}
	return errs.E(errs.Invalid, errs.CodeValidation, "waitFor is a list of <unit>:<changeSeq>.",
		errs.WithFields(errs.FieldError{Pointer: "/waitFor", Code: "invalid_value", Detail: "must be <unit>:<changeSeq>, separated by commas"}))
}

// indexStateOf resolves the repository of an index state read and its format's service (R-API-090): 400 not_applicable for a format that
// builds no index and for a repository that keeps none of its own, by the rule the reindex answers with (keepsIndex, Q-REPO-682): a
// remote serves the upstream's index, and a virtual apk repository merges its members at each request (R-APK-018), so neither has a
// unit to report.
func (s *Server) indexStateOf(ctx context.Context, projectKey, repoKey string) (repository.Repository, int64, IndexStateService, error) {
	if s.o.Packages.Reader == nil {
		return repository.Repository{}, 0, nil, unavailable("The index state")
	}
	repo, err := s.o.Packages.Reader.ByName(ctx, qname.Repo{Project: projectKey, Key: repoKey})
	if err != nil {
		return repository.Repository{}, 0, nil, err
	}
	repoID, err := parseRepositoryID(repo.ID)
	if err != nil {
		return repository.Repository{}, 0, nil, err
	}
	svc := s.o.IndexStates[repo.Format]
	if svc == nil || !keepsIndex(s.o.Reindexers[repo.Format], &repo) {
		return repository.Repository{}, 0, nil, errs.E(errs.Invalid, errs.CodeNotApplicable,
			"The repository "+repo.Name.String()+" keeps no index of its own, so it has no index state to read.")
	}
	return repo, repoID, svc, nil
}

// GetIndexState implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/index (R-API-090): the state of each unit of the
// repository's index, and with waitFor the wait until every named unit has published the change number, or the format's index_wait_max
// has passed, and in any case before the handler's bound (indexWaitEnd). The wait holds no transaction and no upload waits for it.
func (s *Server) GetIndexState(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, params gen.GetIndexStateParams) {
	var targets []indexbuild.WaitTarget
	var err error
	if params.WaitFor != nil {
		if targets, err = indexbuild.ParseWaitFor(*params.WaitFor); err != nil {
			err = waitForError(err)
		}
	}
	var repo repository.Repository
	var repoID int64
	var svc IndexStateService
	if err == nil {
		repo, repoID, svc, err = s.indexStateOf(r.Context(), projectKey, repoKey)
	}
	if err == nil && repo.Class == repository.Virtual && len(targets) > 0 {
		// A virtual repository has no change number of its own to wait for: its index follows the members (R-DEB-026).
		err = errs.E(errs.Invalid, errs.CodeValidation, "A virtual repository has no change number to wait for.",
			errs.WithFields(errs.FieldError{Pointer: "/waitFor", Code: "invalid_value", Detail: "not supported for a virtual repository"}))
	}
	if err == nil {
		deadline := indexWaitEnd(r.Context(), time.Now(), svc.MaxWait())
		for _, t := range targets {
			left := time.Until(deadline)
			if left <= 0 {
				break
			}
			if _, _, err = svc.Wait(r.Context(), repoID, t.Unit, t.Seq, left); err != nil {
				break
			}
		}
	}
	var list []IndexUnitState
	if err == nil {
		list, err = svc.State(r.Context(), repoID)
	}
	// The members of a virtual repository are part of its configuration (R-REPO-010): their release dates go to its readers only.
	var members *repository.Repository
	if err == nil && repo.Class == repository.Virtual {
		var reads bool
		if reads, err = s.readsConfig(r.Context(), projectKey); reads {
			members = &repo
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	body := struct {
		Units []indexUnitJSON `json:"units"`
	}{Units: make([]indexUnitJSON, 0, len(list))}
	for _, st := range list {
		body.Units = append(body.Units, unitBody(st, members))
	}
	writeJSON(w, r, http.StatusOK, body)
}

// indexWaitEnd is when the waits of one index state read end (R-API-090, Q-DEB-167): the format's index_wait_max after now, and at the
// latest when nine tenths of the time left to the request's handler bound (api.handler_timeout) have passed, so that the read answers
// the state it has reached before the bound cuts it off with 503.
func indexWaitEnd(ctx context.Context, now time.Time, maxWait time.Duration) time.Time {
	end := now.Add(maxWait)
	if cut, ok := httpserver.BoundDeadline(ctx); ok {
		if last := now.Add(cut.Sub(now) * 9 / 10); last.Before(end) {
			end = last
		}
	}
	return end
}
