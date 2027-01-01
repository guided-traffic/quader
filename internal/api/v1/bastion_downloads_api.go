package v1

import (
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The downloads operation of the Bastion interface (R-BAS-008, R-BAS-016). The Bastion token was checked by the
// recognition stage before the handler runs; the shared authorization step admits the route on that proof (the
// declaration {bastion: true}). Every answer carries iface.HeaderInterface.

// downloadEventBytes bounds the body of the intake per event: a path and a user agent are clipped to 4 KiB
// each by the audit table, and the other members are short.
const downloadEventBytes = 10 << 10

// usageRowBytes bounds the body per usage row (Q-BAS-442, Q-BAS-555): a row of an anonymous subject with a repository of a usual name
// and no limit event is about 300 bytes, one with a repository name of 255 characters and a few limit events about 600, and each rule
// beyond the first a row names (a caller in several groups, at most iface.MaxSubjectRules) adds 39 bytes, 390 for eleven.
const usageRowBytes = 1024

// downloadsRestBytes holds the rest of a batch: the replica's state with its 100 blocks, the overflow rows and the members.
const downloadsRestBytes = 256 << 10

// servedRowBytes bounds the body per row of a report of served downloads (R-BAS-140): a repository's qualified name of at most 97
// characters, a digest of 64, a count and a time, about 220 bytes with the member names.
const servedRowBytes = 256

// downloadsBodyLimit bounds the body of a batch (R-BAS-016, Q-BAS-442, Q-BAS-552, R-BAS-140): maxBatch events, iface.MaxUsageRows usage
// rows, iface.MaxServedRows rows of served downloads and the rest; with the default max_batch of 1,000 about 22 MiB. A larger body is
// refused 413 before it is decoded.
func downloadsBodyLimit(maxBatch int) int64 {
	return int64(maxBatch)*downloadEventBytes + int64(iface.MaxUsageRows)*usageRowBytes + int64(iface.MaxServedRows)*servedRowBytes +
		downloadsRestBytes
}

// bastionBatchValues bounds the values of a batch (R-API-017): the largest bastions.downloads.max_batch of events with their eleven
// members, the usage rows with their twelve members, the rules a row names and two counts per figure, the rows of served downloads with
// their four, and the rest.
const bastionBatchValues = 10_000*(1+11) + iface.MaxUsageRows*(1+12+iface.MaxSubjectRules+2*11) + iface.MaxServedRows*(1+4) + 10_000

// BastionDownloads implements POST /api/v1/bastion/downloads (R-BAS-016): the downloads the Bastion served from
// its cache become asynchronous artifact.downloaded events. With audit.record_downloads off the answer is 204 and
// nothing is recorded.
func (s *Server) BastionDownloads(w http.ResponseWriter, r *http.Request, _ gen.BastionDownloadsParams) {
	in := s.o.Bastion.Downloads
	rec, ok := bastionmain.RecognitionFrom(r.Context())
	if !ok || in == nil {
		httpserver.Problem(w, r, unavailable("The Bastion download intake"))
		return
	}
	body, err := ReadBody(w, r, MediaJSON, downloadsBodyLimit(s.o.Bastion.Config.Downloads.MaxBatch))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	var req iface.DownloadsRequest
	if err := StrictUnmarshal(body, &req); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out, err := in.Accept(r.Context(), rec, req)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if out.UsageDropped > 0 {
		bastionLog(r).Warn("a Bastion reported usage rows that were not stored", "bastion", rec.Bastion, "replica", rec.Replica, "rows", out.UsageDropped)
	}
	if out.BatchRepeated {
		bastionLog(r).Info("a Bastion sent a batch again; it was counted before", "bastion", rec.Bastion, "replica", rec.Replica, "events", out.Repeated)
	}
	if out.Served.Repeated {
		bastionLog(r).Info("a Bastion sent a report of served downloads again; it was counted before", "bastion", rec.Bastion, "replica", rec.Replica)
	}
	if out.Repeated > 0 && !out.BatchRepeated {
		bastionLog(r).Info("a Bastion delivered spooled download events again; they were recorded before", "bastion", rec.Bastion, "replica", rec.Replica, "events", out.Repeated)
	}
	w.Header().Set(iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
