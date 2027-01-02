package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/fills"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// UpstreamDownloadReader reads the downloads from upstreams as PostgreSQL holds them (operations-and-observability.md R-OPS-052): every
// live row with its age, the newest finished downloads, and the names they need; ReadRunningDownloads the live rows alone, for the
// progress of a queue's running rows (remote-curation.md Q-CUR-337). *fills.Store implements it.
type UpstreamDownloadReader interface {
	ReadUpstreamDownloads(ctx context.Context) (fills.View, error)
	ReadRunningDownloads(ctx context.Context) (fills.View, error)
}

// ListUpstreamDownloads implements GET /api/v1/system/upstream-downloads (R-OPS-052); content:metadata-read is enforced before it runs. A
// replica without the reader answers 503.
func (s *Server) ListUpstreamDownloads(w http.ResponseWriter, r *http.Request) {
	v, ok := s.readUpstreamDownloads(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	writeJSON(w, r, http.StatusOK, upstreamDownloadList(v, s.o.UpstreamDownloadInterval, s.panelReaders(ctx), s.panelNames(ctx)))
}

// GetUpstreamDownloadSummary implements GET /api/v1/system/upstream-downloads/summary (R-OPS-052): the count of the list's runningCount.
func (s *Server) GetUpstreamDownloadSummary(w http.ResponseWriter, r *http.Request) {
	v, ok := s.readUpstreamDownloads(w, r)
	if !ok {
		return
	}
	list := upstreamDownloadList(v, s.o.UpstreamDownloadInterval, func(fills.RepoName, string, bool) panelRead { return panelRead{} }, nil)
	writeJSON(w, r, http.StatusOK, gen.UpstreamDownloadSummary{Running: list.RunningCount, PollSeconds: list.PollSeconds})
}

func (s *Server) readUpstreamDownloads(w http.ResponseWriter, r *http.Request) (fills.View, bool) {
	if s.o.UpstreamDownloads == nil {
		httpserver.Problem(w, r, errs.E(errs.Unavailable, errs.CodeUnavailable, "The downloads from upstreams cannot be read on this replica."))
		return fills.View{}, false
	}
	v, err := s.o.UpstreamDownloads.ReadUpstreamDownloads(r.Context())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listUpstreamDownloads"))
		return fills.View{}, false
	}
	return v, true
}

// panelRead is what the caller reads of one download in the list: its failure, and with person who caused it.
type panelRead struct {
	failureReader
	person bool
}

// panelReader is what the caller reads of a repository's failures and of its upstream's name in the list (remote-curation.md R-CUR-036):
// started says the unit is a queue row's run that the person by started, who reads what the upstream wrote as the row's starter does.
type panelReader func(repo fills.RepoName, by string, started bool) panelRead

// panelReaders draws the queue's line per repository for the caller (Q-CUR-268, Q-CUR-325): what the upstream wrote to a holder of manage
// on it or of the system role admin and to the row's starter; the addresses asked to those and to whom may read its configuration. A
// repository's decisions are read once per answer; one that cannot be decided withholds both. Who caused a download is told as the queue
// tells who started a row ([Server.starter]): to a holder of manage and to that person.
func (s *Server) panelReaders(ctx context.Context) panelReader {
	type decided struct{ manager, config bool }
	seen := map[qname.Repo]decided{}
	return func(repo fills.RepoName, by string, started bool) panelRead {
		key := qname.Repo{Project: repo.Project, Key: repo.Key}
		d, ok := seen[key]
		if !ok {
			if actx, acc, err := s.downloadAccess(ctx, key); err == nil {
				d.manager = manages(actx, acc, key)
			}
			d.config = d.manager || s.readsAddresses(ctx, repo.Project)
			seen[key] = d
		}
		person := d.manager || (by != "" && by == callerID(ctx))
		upstream := d.manager || (started && person)
		return panelRead{
			failureReader: failureReader{upstream: upstream, addresses: upstream || d.config, name: presetName(repo.Format, repo.URL), remote: repo.URL},
			person:        person,
		}
	}
}

// upstreamDownloadList builds the answer from a read (R-OPS-049 to R-OPS-052): the records are merged into units (fills.Merge: a live row
// older than three publish intervals is left out, the records of one unit's key across replicas are one download, the elapsed time is
// the one at the write plus the age of the write); a unit whose repository is gone is left out and still counts in runningCount; running
// units in the order of their begin, finished ones newest first; the queues an upstream's rate limit holds as read, the longest held
// first, with the upstream's name (remote-curation.md Q-CUR-176). A failure and an upstream's name are what rd lets the caller read of
// their repository (Q-CUR-325): the preset's name, else the host to whom reads the addresses, else null. A version that is a commit
// carries what nm names it by.
func upstreamDownloadList(v fills.View, interval time.Duration, rd panelReader, nm downloadNamer) gen.UpstreamDownloadList {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	out := gen.UpstreamDownloadList{
		AsOf: v.Now.UTC(), PollSeconds: interval.Seconds(),
		Running: []gen.UpstreamDownloadRunning{}, Finished: []gen.UpstreamDownloadFinished{}, Waiting: []gen.UpstreamDownloadWaiting{},
	}
	for _, l := range v.Limited {
		w := gen.UpstreamDownloadWaiting{
			Repository: gen.UpstreamDownloadRepository{Project: l.Repo.Project, Key: l.Repo.Key, Format: l.Repo.Format},
			Waiting:    l.Waiting, Since: l.Since, Until: l.Until, Hinted: l.Hinted,
		}
		repo := l.Repo
		repo.URL = l.URL
		if r := rd(repo, "", false); r.addresses {
			name := upstreamName(l.Repo.Format, l.URL)
			w.Upstream = &name
		} else if r.name != "" {
			w.Upstream = &r.name
		}
		if l.Status != 0 {
			st := l.Status
			w.Status = &st
		}
		out.Waiting = append(out.Waiting, w)
	}
	units := fills.Merge(v, interval)
	out.RunningCount = int64(units.RunningCount)
	names := namesOf(units, v.Repos, nm)
	for _, u := range units.Running {
		repo, ok := v.Repos[u.RepoID]
		if !ok {
			continue
		}
		d := runningDownload(u, repo, v.Principals, rd)
		d.Refs, d.CommittedAt = namedBy(names[u.RepoID][formats.NameVersion{Name: u.Name, Version: u.Version}])
		out.Running = append(out.Running, d)
	}
	for _, f := range units.Finished {
		repo, ok := v.Repos[f.RepoID]
		if !ok {
			continue
		}
		d := finishedDownload(f, repo, v.Principals, rd)
		d.Refs, d.CommittedAt = namedBy(names[f.RepoID][formats.NameVersion{Name: f.Name, Version: f.Version}])
		out.Finished = append(out.Finished, d)
	}
	return out
}

// downloadNamer names the versions of a repository's downloads (R-UI-283); nil names none, as the summary, which every page's top bar asks.
type downloadNamer func(repo int64, name fills.RepoName, of []formats.NameVersion) map[formats.NameVersion]formats.VersionName

// panelNames is the list's downloadNamer.
func (s *Server) panelNames(ctx context.Context) downloadNamer {
	return func(repo int64, name fills.RepoName, of []formats.NameVersion) map[formats.NameVersion]formats.VersionName {
		key := qname.Repo{Project: name.Project, Key: name.Key}
		return s.versionNames(ctx, formats.RepoRef{ID: repo, Name: key, Class: formats.Remote, Format: formats.ID(name.Format)}, of)
	}
}

// namesOf are the names of the versions of a list's units that are commits, by repository, each repository's in one read; a repository
// that is gone has none.
func namesOf(units fills.Units, repos map[int64]fills.RepoName, nm downloadNamer) map[int64]map[formats.NameVersion]formats.VersionName {
	if nm == nil {
		return nil
	}
	of := map[int64][]formats.NameVersion{}
	add := func(repo int64, name, version string) {
		if version != "" {
			of[repo] = append(of[repo], formats.NameVersion{Name: name, Version: version})
		}
	}
	for _, u := range units.Running {
		add(u.RepoID, u.Name, u.Version)
	}
	for _, f := range units.Finished {
		add(f.RepoID, f.Name, f.Version)
	}
	out := map[int64]map[formats.NameVersion]formats.VersionName{}
	for id, versions := range of {
		if repo, ok := repos[id]; ok {
			out[id] = nm(id, repo, versions)
		}
	}
	return out
}

// namedBy are the members refs and committedAt of a download whose version has the name n; nil, absent, where it has none.
func namedBy(n formats.VersionName) (*[]gen.PackageVersionRef, *time.Time) {
	if n.CommittedAt.IsZero() {
		return versionRefs(n), nil
	}
	at := n.CommittedAt.UTC()
	return versionRefs(n), &at
}

func runningDownload(u fills.RunningUnit, repo fills.RepoName, names map[string]string, rd panelReader) gen.UpstreamDownloadRunning {
	d := gen.UpstreamDownloadRunning{
		Id: uuidOf(u.ID), Repository: gen.UpstreamDownloadRepository{Project: repo.Project, Key: repo.Key, Format: repo.Format},
		Name: u.Name, Version: u.Version, Path: u.Path, Parts: u.Parts, Bytes: u.Bytes + u.Resumed, ResumedBytes: u.Resumed,
		Restarted: restartOf(u.Restarted), WaitsForTurnUntil: u.WaitsUntil, Total: u.Total, BytesPerSecond: u.Speed,
		StartedAt: u.StartedAt.UTC(), ElapsedSeconds: u.Elapsed.Seconds(),
		Origin: gen.UpstreamDownloadOrigin(u.Origin), QueueRow: uuidPtr(u.QueueRow), Replica: u.Replica,
	}
	if rd(repo, u.By, u.QueueOrigin != "").person {
		d.By = principalOf(u.By, names)
	}
	if u.QueueOrigin != "" {
		qo := gen.UpstreamDownloadQueueOrigin(u.QueueOrigin)
		d.QueueOrigin = &qo
	}
	return d
}

// restartOf is why a download starts again from its first byte, as the API answers it; nil for one that does not.
func restartOf(reason string) *gen.DownloadRestartReason {
	if reason == "" {
		return nil
	}
	r := gen.DownloadRestartReason(reason)
	return &r
}

func finishedDownload(f fills.Finished, repo fills.RepoName, names map[string]string, rd panelReader) gen.UpstreamDownloadFinished {
	d := gen.UpstreamDownloadFinished{
		Id: uuidOf(f.ID), Repository: gen.UpstreamDownloadRepository{Project: repo.Project, Key: repo.Key, Format: repo.Format},
		Name: f.Name, Version: f.Version, Path: f.Path, Parts: max(f.Parts, 1), Bytes: f.Bytes + f.Resumed, ResumedBytes: f.Resumed, Total: f.Total,
		StartedAt: f.StartedAt.UTC(), FinishedAt: f.FinishedAt.UTC(), DurationSeconds: float64(f.DurationMs) / 1000,
		Outcome: gen.UpstreamDownloadFinishedOutcome(f.Outcome), Origin: gen.UpstreamDownloadOrigin(f.Origin), Replica: f.Replica,
	}
	if f.DurationMs > 0 {
		avg := f.Bytes * 1000 / f.DurationMs
		d.BytesPerSecond = &avg
	}
	by := strOf(f.By)
	read := rd(repo, by, f.QueueRow != nil && f.QueueOrigin != "")
	if read.person {
		d.By = principalOf(by, names)
	}
	if f.Outcome == fills.OutcomeFailed && f.Failure != nil {
		d.Failure = finishedFailure(*f.Failure, f.FinishedAt, read.failureReader)
	}
	if f.QueueOrigin != "" {
		qo := gen.UpstreamDownloadQueueOrigin(f.QueueOrigin)
		d.QueueOrigin = &qo
	}
	if f.QueueRow != nil {
		d.QueueRow = uuidPtr(*f.QueueRow)
	}
	return d
}

// principalOf names a principal by its current name; nil for none, a removed one, anonymous and authenticated (absent from names).
func principalOf(id string, names map[string]string) *gen.UpstreamDownloadPrincipal {
	name, ok := names[id]
	if id == "" || !ok {
		return nil
	}
	return &gen.UpstreamDownloadPrincipal{Id: uuidOf(id), Name: name}
}

func uuidPtr(s string) *uuid.UUID {
	if s == "" {
		return nil
	}
	u, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &u
}

// finishedFailure is a finished download's failure in the queue's list form, drawn by the queue's line for rd (R-CUR-036, Q-CUR-325), so
// that the panel says the sentence the tab Downloads says of it; the failure's time is the unit's end where it kept none.
func finishedFailure(f remotecuration.Failure, end time.Time, rd failureReader) *gen.RemoteDownloadFailure {
	if f.At.IsZero() {
		f.At = end
	}
	doc, err := json.Marshal(failureView(&f, rd, false))
	if err != nil {
		return nil
	}
	var out gen.RemoteDownloadFailure
	if json.Unmarshal(doc, &out) != nil {
		return nil
	}
	return &out
}
