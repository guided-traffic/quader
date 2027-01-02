package v1

import (
	"context"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/support"
)

// The support bundles (operations-and-observability.md R-OPS-027): an instance administrator's diagnostics archive, no screen offers
// it. The download is marked x-quader-duration: transfer, so the bound of a synchronous handler does not cut a large bundle; it is not
// marked x-quader-secret because it answers a tar, which the compression of JSON answers never touches, and because everything in it
// passed the redaction of R-OPS-013 when its part was written (Q-API-563).

// SupportBundles creates, lists, reads, downloads and deletes the bundles; *support.Store implements it.
type SupportBundles interface {
	Create(ctx context.Context, c support.Caller, r support.Request) (support.Created, error)
	List(ctx context.Context) ([]support.Bundle, error)
	Get(ctx context.Context, id string) (support.Bundle, error)
	Delete(ctx context.Context, c support.Caller, id string) error
	OpenDownload(ctx context.Context, c support.Caller, id string) (*support.Download, error)
}

func (s *Server) supportCaller(r *http.Request) support.Caller {
	return support.Caller{Actor: edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), Source: auditSource(r)}
}

// ListSupportBundles implements GET /api/v1/system/support-bundles.
func (s *Server) ListSupportBundles(w http.ResponseWriter, r *http.Request) {
	if s.o.SupportBundles == nil {
		httpserver.Problem(w, r, unavailable("The support bundles"))
		return
	}
	list, err := s.o.SupportBundles.List(r.Context())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listSupportBundles"))
		return
	}
	out := gen.SupportBundleList{Items: make([]gen.SupportBundleSummary, 0, len(list))}
	for _, b := range list {
		out.Items = append(out.Items, supportBundleSummary(b, internalCaller(r.Context())))
	}
	writeJSON(w, r, http.StatusOK, out)
}

// CreateSupportBundle implements POST /api/v1/system/support-bundles: 202 with the bundle's ID and its collection job.
func (s *Server) CreateSupportBundle(w http.ResponseWriter, r *http.Request) {
	if s.o.SupportBundles == nil {
		httpserver.Problem(w, r, unavailable("The support bundles"))
		return
	}
	var in support.Request
	if err := DecodeJSON(w, r, &in, s.bodyLimit()); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	res, err := s.o.SupportBundles.Create(r.Context(), s.supportCaller(r), in)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.createSupportBundle"))
		return
	}
	w.Header().Set("Location", jobLocation(r, res.Job.ID))
	writeJSON(w, r, http.StatusAccepted, gen.SupportBundleCreated{
		Id: parseUUID(res.Bundle.ID), Job: jobReference(res.Job.ID, res.Job.Kind, res.Job.State),
	})
}

// GetSupportBundle implements GET /api/v1/system/support-bundles/{id}.
func (s *Server) GetSupportBundle(w http.ResponseWriter, r *http.Request, id gen.SupportBundleID) {
	if s.o.SupportBundles == nil {
		httpserver.Problem(w, r, unavailable("The support bundles"))
		return
	}
	b, err := s.o.SupportBundles.Get(r.Context(), id.String())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getSupportBundle"))
		return
	}
	writeJSON(w, r, http.StatusOK, supportBundleBody(b, internalCaller(r.Context())))
}

// supportBundleSummary is a bundle in the list; names says whether the caller is told who collected it (internalCaller).
func supportBundleSummary(b support.Bundle, names bool) gen.SupportBundleSummary {
	return gen.SupportBundleSummary{
		Id: parseUUID(b.ID), Name: b.Name, Description: b.Description, State: gen.SupportBundleState(b.State),
		CreatedAt: b.CreatedAt, CreatedBy: nameFor(names, b.CreatedBy), ExpiresAt: b.ExpiresAt, SizeBytes: b.SizeBytes,
	}
}

// supportBundleBody is a bundle with its parts; names as in supportBundleSummary.
func supportBundleBody(b support.Bundle, names bool) gen.SupportBundle {
	in := b.Include
	out := gen.SupportBundle{
		Id: parseUUID(b.ID), Name: b.Name, Description: b.Description, State: gen.SupportBundleState(b.State),
		CreatedAt: b.CreatedAt, CreatedBy: nameFor(names, b.CreatedBy), CollectUntil: b.CollectUntil, CompletedAt: b.CompletedAt,
		ExpiresAt: b.ExpiresAt, SizeBytes: b.SizeBytes, Parts: make([]gen.SupportBundlePart, 0, len(b.Parts)),
		Include: gen.SupportBundleInclude{
			SystemInfo: &in.SystemInfo, EffectiveConfig: &in.EffectiveConfig, ConfigExport: &in.ConfigExport, Logs: &in.Logs,
			GoroutineDumps: &in.GoroutineDumps, GoroutineDumpInterval: &in.GoroutineDumpInterval, HeapProfile: &in.HeapProfile,
			CpuProfileSeconds: &in.CPUProfileSeconds, Metrics: &in.Metrics, Database: &in.Database, SlowQueries: &in.SlowQueries,
			Jobs: &in.Jobs,
		},
	}
	for _, p := range b.Parts {
		gp := gen.SupportBundlePart{Name: p.Name, State: gen.SupportBundlePartState(p.State), Items: make([]gen.SupportBundleItem, 0, len(p.Items))}
		if p.State == support.PartCollected {
			size, sum := p.SizeBytes, hex.EncodeToString(p.SHA256)
			gp.SizeBytes, gp.Sha256, gp.CollectedAt = &size, &sum, p.CollectedAt
		}
		for _, it := range p.Items {
			gi := gen.SupportBundleItem{Name: it.Name, State: gen.SupportBundleItemState(it.State)}
			if it.Reason != "" {
				reason := it.Reason
				gi.Reason = &reason
			}
			gp.Items = append(gp.Items, gi)
		}
		out.Parts = append(out.Parts, gp)
	}
	return out
}

// DeleteSupportBundle implements DELETE /api/v1/system/support-bundles/{id}.
func (s *Server) DeleteSupportBundle(w http.ResponseWriter, r *http.Request, id gen.SupportBundleID) {
	if s.o.SupportBundles == nil {
		httpserver.Problem(w, r, unavailable("The support bundles"))
		return
	}
	if err := s.o.SupportBundles.Delete(r.Context(), s.supportCaller(r), id.String()); err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.deleteSupportBundle"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DownloadSupportBundle implements GET /api/v1/system/support-bundles/{id}/download: the tar, streamed from the blob store. A part that
// cannot be read after the first byte cuts the response, so a client never takes a cut bundle for a whole one.
func (s *Server) DownloadSupportBundle(w http.ResponseWriter, r *http.Request, id gen.SupportBundleID) {
	if s.o.SupportBundles == nil {
		httpserver.Problem(w, r, unavailable("The support bundles"))
		return
	}
	d, err := s.o.SupportBundles.OpenDownload(r.Context(), s.supportCaller(r), id.String())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.downloadSupportBundle"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/x-tar")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(d.Filename(), `"`, "")+`"`)
	w.WriteHeader(http.StatusOK)
	if err := d.WriteTo(r.Context(), w); err != nil {
		if r.Context().Err() != nil {
			return // the client went away
		}
		httpserver.Logger(r.Context()).Error("support bundle download: a part could not be read, the download is cut", "error", err)
		panic(http.ErrAbortHandler)
	}
}
