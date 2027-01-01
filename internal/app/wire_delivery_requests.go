package app

import (
	"context"
	"errors"
	"sync"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/errs"
	ociformat "github.com/guided-traffic/quader/internal/formats/oci"
	ollamaformat "github.com/guided-traffic/quader/internal/formats/ollama"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/requests"
	"github.com/guided-traffic/quader/internal/remotecuration/retention"
	"github.com/guided-traffic/quader/internal/repository"
)

// The requests for an allow and the retention of what was fetched for examination (remote-curation.md R-CUR-014 to R-CUR-016,
// docs/developer/remote-curation.md R2b): the requests' service and the retention's, built at their first use in every role over the
// delivery rules' store, the download queue, the item store and the formats' classification; the task remote-examination-cleanup on
// the queue maintenance. The journal's replay of a discard is registered by the retention package itself (journal_replay.go).

// defaultExaminationCleanupSchedule is the schedule of the task remote-examination-cleanup: daily at 04:00 (R-CUR-020).
const defaultExaminationCleanupSchedule = "0 4 * * *"

// requestsState is the App's part of the requests: the two services, built once.
type requestsState struct {
	requestsOnce sync.Once
	requestsSvc  *requests.Service
	retentionSvc *retention.Service
	requestsErr  error
}

// curationRequests returns the requests' and the retention's services of the process.
func (a *App) curationRequests() (*requests.Service, *retention.Service, error) {
	a.requestsOnce.Do(func() { a.requestsSvc, a.retentionSvc, a.requestsErr = a.buildRequests() })
	return a.requestsSvc, a.retentionSvc, a.requestsErr
}

func (a *App) buildRequests() (*requests.Service, *retention.Service, error) {
	db := a.database()
	rules := part[deliveryRulesArea](a.parts).store
	itemStore := part[filesArea](a.parts).items
	seam := part[formatsArea](a.parts).seam
	repos := a.Repositories()
	if db == nil || rules == nil || itemStore == nil || seam == nil || repos == nil {
		return nil, nil, errors.New("app: the requests need the database, the delivery rules, the item store, the formats and the repositories")
	}
	q, err := a.downloads()
	if err != nil {
		return nil, nil, err
	}
	ret, err := retention.New(retention.Options{
		Runner: db, Recorder: a.auditRecorder(), Remover: itemStore, Repos: repos,
		Classify: func(repo repository.Repository, path string) (string, string, bool) {
			c := seam.Classify(repo, repository.Cleaned{Path: path})
			return c.Package, c.Version, c.VersionInRow
		},
		NameVersion: func(repo repository.Repository, path, version string) string {
			return seam.ServeFactsKey(repo, path).Kind.NameVersion(version)
		},
		// The manifests and layers of an image only its examination fetched (Q-CUR-140): the one format whose files of a version are
		// shared by digest answers through its data port; every other format has none.
		Leftovers: func(ctx context.Context, tx meta.Tx, repo repository.Repository, name string, versions, paths []string) ([]string, error) {
			oci := part[formatPortsArea](a.parts).oci
			if oci == nil || repo.Format != string(ociformat.ID) {
				return nil, nil
			}
			return oci.ExaminationLeftovers(ctx, tx, repo.NumericID(), name, versions, paths)
		},
	})
	if err != nil {
		return nil, nil, err
	}
	req, err := requests.New(requests.Options{
		Runner: db, Recorder: a.auditRecorder(), Rules: rules, Queue: q, Retention: ret, Settings: a.requestSettings,
		// The upstream catalogue guards an ask and checks the subject of an allow (R-CUR-015, Q-CUR-282, wire_upstream_catalogue.go).
		Lookup: catalogueLookup{a},
		// The rules say what of a request's examination a caller who may not decide does not see (Q-CUR-283).
		Decider: part[deliveryRulesArea](a.parts).decider,
		// Of an image and a model, whose files are stored by their digest, what no delivered tag holds (Q-CUR-108150).
		Content: withheldContent(part[formatPortsArea](a.parts), repos),
	})
	if err != nil {
		return nil, nil, err
	}
	return req, ret, nil
}

// withheldContent reads what no delivered tag holds through the data port of the repository's format; every other format's files name their
// version. A port that is missing is an error, never an answer that nothing is withheld.
func withheldContent(ports formatPortsArea, repos repository.Reader) requests.ContentReader {
	return func(ctx context.Context, tx meta.Tx, repoID int64, names []string, withheld func(name, version string) bool) (map[string][]string, error) {
		repo, err := repos.ByID(ctx, repoID)
		if errs.KindOf(err) == errs.NotFound {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		switch {
		case repo.Format == string(ociformat.ID) && ports.oci != nil:
			return ports.oci.WithheldContent(ctx, tx, repoID, names, withheld)
		case repo.Format == string(ollamaformat.ID) && ports.ollama != nil:
			return ports.ollama.WithheldContent(ctx, tx, repoID, names, withheld)
		case repo.Format == string(ociformat.ID) || repo.Format == string(ollamaformat.ID):
			return nil, errors.New("app: what no delivered tag holds cannot be read: the format " + repo.Format + " has no data port")
		}
		return nil, nil
	}
}

// examinedReader reads what the requests' examinations keep from a caller who may not decide (Q-CUR-283), for the package view and
// the files view: the requests' service, built at its first use, answers; a process that cannot build it answers the reads that ask
// with its error rather than show what it would withhold.
func (a *App) examinedReader() rc.WithheldReader {
	return func(ctx context.Context, ids []int64) (map[int64]rc.Withheld, error) {
		req, _, err := a.curationRequests()
		if err != nil {
			return nil, err
		}
		return req.Withheld(ctx, ids)
	}
}

// requestSettings are the bounds of proxy.delivery and of a bulk (R-CUR-020).
func (a *App) requestSettings() requests.Settings {
	d, b := a.cfg.Proxy.Delivery, a.cfg.Proxy.Downloads
	return requests.Settings{
		OpenPerPerson: d.OpenRequestsPerPerson, ExamineVersions: d.ExamineVersionsPerRequest,
		MaxVersionsPerBulk: b.MaxVersionsPerBulk, MaxBytesPerBulk: int64(b.MaxBytesPerBulk),
	}
}

// registerExaminationJobs registers the task remote-examination-cleanup with its kind (queue maintenance, one run at a time). It
// removes content, so it is mutating: the scheduler does not start it in read-only maintenance mode (R-OPS-024). The handler finds the
// services at run time.
func (a *App) registerExaminationJobs(r *jobs.Registry) {
	r.Register(retention.CleanupKind, a.examinationCleanupHandler())
	spec := jobs.TaskSpec{Schedule: defaultExaminationCleanupSchedule, Mutating: true}
	if c, ok := a.cfg.Maintenance.Tasks[rc.TaskExaminationCleanup]; ok && c.Schedule != "" {
		spec.Schedule, spec.Disabled = c.Schedule, !c.Enabled
	}
	r.RegisterTask(rc.TaskExaminationCleanup, spec)
}

// examinationCleanupHandler runs the task remote-examination-cleanup (R-CUR-016, R-CUR-015 "Withdraw").
func (a *App) examinationCleanupHandler() jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		_, ret, err := a.curationRequests()
		if err != nil {
			return err
		}
		res, err := ret.Cleanup(ctx, a.cfg.Proxy.Delivery.RequestRetention)
		if err != nil {
			return err
		}
		return run.SetResult(res)
	}
}

// deliveryRequestsAPI are the services of the requests' operations; a process that cannot build them answers them with 503.
func (a *App) deliveryRequestsAPI() v1.DeliveryRequestsServices {
	req, ret, err := a.curationRequests()
	if err != nil {
		a.log.Warn("the requests for an allow are not available; their operations answer 503", "error", err)
		return v1.DeliveryRequestsServices{}
	}
	return v1.DeliveryRequestsServices{Requests: req, Retention: ret}
}
