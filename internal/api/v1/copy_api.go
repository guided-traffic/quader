package v1

import (
	"context"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The copy and the move of items (storage.md R-STOR-019) and the copy of a version (R-STOR-119), R-API-027. The operations declare
// `authenticated`: the files service decides `read` (or `delete`) on every source item and `deploy` on every target path itself.

// CopyContent implements POST /api/v1/content/copy.
func (s *Server) CopyContent(w http.ResponseWriter, r *http.Request) { s.copyContent(w, r, false) }

// MoveContent implements POST /api/v1/content/move.
func (s *Server) MoveContent(w http.ResponseWriter, r *http.Request) { s.copyContent(w, r, true) }

func (s *Server) copyContent(w http.ResponseWriter, r *http.Request, move bool) {
	var in gen.ContentCopyInput
	err := DecodeJSON(w, r, &in, s.bodyLimit())
	var req files.CopyRequest
	if err == nil {
		req, err = contentCopyRequest(in, move)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.runCopy(w, r, req)
}

// contentCopyRequest reads the request: two repository names and two canonical paths, neither the root.
func contentCopyRequest(in gen.ContentCopyInput, move bool) (files.CopyRequest, error) {
	req := files.CopyRequest{
		Move: move, DryRun: boolOr(in.DryRun, false), StopOnError: boolOr(in.StopOnError, false), Overwrite: boolOr(in.Overwrite, false),
		CopyProperties: boolOr(in.CopyProperties, true),
	}
	var err error
	if req.Source, err = copyRepoName("/source/repository", in.Source.Repository); err != nil {
		return req, err
	}
	if req.Target, err = copyRepoName("/target/repository", in.Target.Repository); err != nil {
		return req, err
	}
	if req.SourcePath, err = CheckItemPath(in.Source.Path, PathOptions{}); err != nil {
		return req, err
	}
	req.TargetPath, err = CheckItemPath(in.Target.Path, PathOptions{})
	return req, err
}

// CopyPackageVersion implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/versions/{version}/copy.
func (s *Server) CopyPackageVersion(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText, packageName, version string) {
	var in gen.VersionCopyInput
	err := DecodeJSON(w, r, &in, s.bodyLimit())
	req := files.CopyRequest{Source: qname.Repo{Project: projectKey, Key: repoKeyText}}
	if err == nil {
		req.Target, err = copyRepoName("/target", in.Target)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	req.Version = &items.CopyVersion{Package: packageName, Version: version, TargetPackage: derefString(in.Package), TargetVersion: derefString(in.Version)}
	req.DryRun, req.Overwrite, req.CopyProperties = boolOr(in.DryRun, false), boolOr(in.Overwrite, false), boolOr(in.CopyProperties, true)
	s.runCopy(w, r, req)
}

// runCopy asks the files service, on a holder that knows both repositories, and answers 200 with the result or 202 with the job.
func (s *Server) runCopy(w http.ResponseWriter, r *http.Request, req files.CopyRequest) {
	svc, err := s.filesService()
	var out files.CopyOutcome
	if err == nil {
		var c files.Caller
		if c, err = s.filesCallerFor(r, req.Source, req.Target); err == nil {
			c.Upstream = s.copyUpstream(r, c)
			out, err = svc.Copy(r.Context(), c, req)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if out.Job.JobID != "" {
		kind := items.CopyJobKind
		if req.Move {
			kind = items.MoveJobKind
		}
		edge.WriteJob(w, r, out.Job.JobID, kind, out.Job.JobState)
		return
	}
	writeJSON(w, r, http.StatusOK, copyResultRep(out.Result))
}

// filesCallerFor is filesCaller on a holder that knows every repository named.
func (s *Server) filesCallerFor(r *http.Request, keys ...qname.Repo) (files.Caller, error) {
	ctx := r.Context()
	if _, ok := edge.AccessFrom(ctx); !ok && s.o.FilesDecider == nil {
		return files.Caller{}, unavailable("The files service")
	}
	acc, err := edge.Resolve(ctx, s.o.FilesDecider, edge.SubjectFrom(r), keys...)
	if err != nil {
		return files.Caller{}, err
	}
	return files.Caller{Access: acc, Subject: acc.Subject, Actor: edge.ActorFrom(httpcaller.PrincipalFrom(ctx)), Source: auditSource(r)}, nil
}

// copyUpstream charges the reads a copy out of a remote repository makes through it before its transaction to the caller (storage.md
// Q-STOR-808), as the caller's read of the files would be charged: one charge of the caller's budget key at the source, in whose context
// the remote engine's step 9a decides each upstream request against the caller's and the remote's figures and counts its uncached bytes.
// The management API's request is no request of the protocol paths and carries no charge of its own (R-LIM-005). An administrator is one
// whatever the token's scope (Q-LIM-18), as for a download. nil without the limits.
func (s *Server) copyUpstream(r *http.Request, c files.Caller) func(ctx context.Context, repo repository.Repository) (context.Context, func()) {
	eng := s.o.Limits.Engine
	if eng == nil {
		return nil
	}
	return func(ctx context.Context, repo repository.Repository) (context.Context, func()) {
		who := httplimit.CallerOf(r, httpcaller.PrincipalFrom(ctx), administratorOf(c.Access, c.Subject))
		return httplimit.BeginRead(ctx, eng, who, repo.Name, repo.NumericID())
	}
}

// administratorOf reports whether the download limits charge the subject as an administrator: the role is held now, whatever the token's
// scope (Q-LIM-18). A question on the request's index; every charge of the management API asks it here.
func administratorOf(on interface{ Index() *authz.Index }, sub authz.Subject) bool {
	return on.Index().HoldsAdmin(sub)
}

// optCopyCode is a version's refusal code, absent for a version that was not refused.
func optCopyCode(code string) *gen.CopyCode {
	if code == "" {
		return nil
	}
	c := gen.CopyCode(code)
	return &c
}

// copyNoteReps are what is said of a version a copy took, absent for nothing.
func copyNoteReps(notes []items.CopyNote) *[]gen.CopyVersionNote {
	if len(notes) == 0 {
		return nil
	}
	out := make([]gen.CopyVersionNote, len(notes))
	for i, n := range notes {
		out[i] = gen.CopyVersionNote{Code: gen.CopyNoteCode(n.Code), Text: n.Text, InFront: inFrontRep(n.InFront)}
	}
	return &out
}

// inFrontRep is where a package stands in front of a remote repository's, absent for none.
func inFrontRep(f *repository.InFront) *gen.InFront {
	if f == nil {
		return nil
	}
	out := &gen.InFront{Repository: f.Repository, Claimed: f.Claimed, More: f.More, Pairs: make([]gen.InFrontPair, len(f.Pairs))}
	for i, p := range f.Pairs {
		out.Pairs[i] = gen.InFrontPair{Virtual: p.Virtual, Remote: optString(p.Remote)}
	}
	return out
}

// inFrontReps is where the packages of a restore stand in front of a remote repository's, absent for none.
func inFrontReps(fs []repository.InFront) *[]gen.InFront {
	if len(fs) == 0 {
		return nil
	}
	out := make([]gen.InFront, len(fs))
	for i := range fs {
		out[i] = *inFrontRep(&fs[i])
	}
	return &out
}

// copyFetchRep is the failed fetch of a refusal, absent for any other; a job's result, which is stored as the items package writes it,
// has the same members.
func copyFetchRep(f *items.CopyFetchFailure) *gen.CopyFetchFailure {
	if f == nil {
		return nil
	}
	out := &gen.CopyFetchFailure{
		Class: gen.RemoteDownloadFailureClass(f.Class), Side: gen.RemoteDownloadFailureSide(f.Side), Step: gen.RemoteDownloadFailureStep(f.Step),
		Code: f.Code, Trace: optString(f.Trace),
		Retry: gen.RemoteDownloadRetry{Decision: gen.RemoteDownloadRetryDecision(f.Retry.Decision), Reason: gen.RemoteDownloadRetryReason(f.Retry.Reason), At: f.Retry.At},
	}
	if f.Status != 0 {
		out.Status = &f.Status
	}
	if f.RetryAfter != 0 {
		out.RetryAfter = &f.RetryAfter
	}
	if f.Bound != nil {
		out.Bound = &gen.RemoteDownloadBound{
			Key: gen.RemoteDownloadBoundKey(f.Bound.Key), Limit: f.Bound.Limit, Value: f.Bound.Value,
			RaisedBy: gen.RemoteDownloadBoundRaisedBy(f.Bound.RaisedBy), Setting: optString(f.Bound.Setting),
		}
	}
	return out
}

func copyResultRep(res items.CopyResult) gen.CopyResult {
	out := gen.CopyResult{
		Files: res.Files, Folders: res.Folders, Unchanged: res.Unchanged, Bytes: res.Bytes, Messages: []gen.CopyMessage{},
		Versions: []gen.CopyVersionResult{}, Unreadable: res.Unreadable,
	}
	for _, m := range res.Messages {
		out.Messages = append(out.Messages, gen.CopyMessage{
			Level: gen.CopyMessageLevel(m.Level), Path: m.Path, Code: gen.CopyCode(m.Code), Text: m.Text, Fetch: copyFetchRep(m.Fetch),
		})
	}
	for _, v := range res.Versions {
		out.Versions = append(out.Versions, gen.CopyVersionResult{
			Package: v.Package, Version: v.Version, TargetPackage: v.TargetPackage, TargetVersion: v.TargetVersion,
			Outcome: gen.CopyVersionResultOutcome(v.Outcome), Code: optCopyCode(v.Code), Text: optString(v.Text), Files: v.Files,
			Notes: copyNoteReps(v.Notes), Fetch: copyFetchRep(v.Fetch),
		})
	}
	return out
}

// copyRepoName reads a qualified repository name of a request: pointer is the body's member ("/target/repository") or the name of the
// query parameter.
func copyRepoName(pointer, text string) (qname.Repo, error) {
	n, err := qname.ParseRepo(text)
	if err != nil {
		return qname.Repo{}, errs.E(errs.Invalid, errs.CodeValidation, strconv.Quote(text)+" is not a repository name <projectKey>/<repoKey>.",
			errs.WithFields(errs.InvalidValue(pointer, errs.ReasonPattern, "is not a repository name <projectKey>/<repoKey>")))
	}
	return n, nil
}

func boolOr(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}
