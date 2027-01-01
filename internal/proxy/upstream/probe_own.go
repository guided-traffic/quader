package upstream

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The format's own stages of the upstream test (catalog.Entry.Stages, architecture.md Q-ARCH-1462): after Format and Signature, each in
// turn with the probe's answer, its body up to the format's bound, what the stage before it carried, the format's settings the form
// holds (Q-ARCH-1492), a fetch below the upstream URL and a question to a host beside it (Q-ARCH-33800), both through the test's client. A
// verdict with a code fails the stage; a request a stage sends is its exchange.
//
//	probe's answer (≤ StageBodyBytes) ─▶ stage 1 ─▶ Carry ─▶ stage 2 (Fetch rel ─▶ GET <upstream URL><rel>) ─▶ …
//	                                     (Ask u ─▶ a host the repository may reach? ─▶ GET u, 64 KiB of it)

// maxStageFetchBytes bounds the body a format's stage reads through Fetch: a package file the stage hashes as it streams, never held.
const maxStageFetchBytes = 1 << 30

// own runs the format's stage name.
func (p *probeCheck) own(ctx context.Context, s *outbound.Step, name string) error {
	s.Answer(p.exchange)
	switch {
	case p.status < http.StatusOK || p.status >= http.StatusMultipleChoices:
		return outbound.Failed(ReasonProbeError, "GET "+p.asked+" answered "+p.statusLine+", which holds nothing the format reads")
	case p.stageBytes > 0 && int64(p.wholeLen) > p.stageBytes:
		return outbound.Failed(ReasonResponseTooLarge, "GET "+p.asked+" answered more than the "+strconv.FormatInt(p.stageBytes>>20, 10)+
			" MiB the test reads of it")
	}
	body, cut := p.whole[:min(int64(len(p.whole)), p.stageBytes)], false
	if p.stageBytes == 0 {
		body, cut = p.body, p.cut
	}
	run := catalog.ProbeRun{
		Answer: catalog.ProbeAnswer{
			Address: p.asked, Status: p.status, ContentType: p.header.Get("Content-Type"), Header: p.header, Reached: p.reached,
			Body: body, Cut: cut,
			// The host rule of every fetch of the repository, as the stage Format hands it (Q-ARCH-1384).
			MayReach: func(u *url.URL) bool { return p.cl.Allowed(u) == nil },
		},
		Carry:    p.carry,
		Settings: p.settings,
		Upstream: p.cl.settings.URL,
		Tried:    p.tried,
		Fetch: func(ctx context.Context, rel string, body io.Writer) (catalog.ProbeAnswer, error) {
			return p.fetch(ctx, s, rel, body)
		},
		Ask: func(ctx context.Context, u *url.URL) (catalog.ProbeAnswer, error) { return p.ask(ctx, s, u) },
	}
	v := p.stage(ctx, name, run)
	for _, f := range v.Facts {
		s.Fact(f.Name, f.Value)
	}
	p.offer(s, v.Offer)
	p.carry = v.Carry
	if v.Err != nil {
		return noRoom(v.Err)
	}
	if v.Code != "" {
		return outbound.Failed(v.Code, v.Message)
	}
	return nil
}

// fetch is a format's stage's request of a path below the upstream URL, with the query after its "?" where it has one, through the test's
// client and with the repository's credential as the probe was: the whole body streams to body, its first 64 KiB kept. A path that leaves the URL, a refused redirect, a failed
// request and a body past maxStageFetchBytes are errors.
func (p *probeCheck) fetch(ctx context.Context, s *outbound.Step, rel string, body io.Writer) (catalog.ProbeAnswer, error) {
	path, query, _ := strings.Cut(rel, "?")
	u, err := upstreamurl.Path(p.cl.origin, path)
	if err != nil {
		return catalog.ProbeAnswer{}, outbound.Failed(outbound.ReasonRequestFailed, "the path the format asks cannot be sent to the upstream")
	}
	u.RawQuery = query
	resp, a, err := p.get(ctx, s, u)
	if err != nil {
		return a, err
	}
	defer func() { _ = resp.Body.Close() }()
	head := &headWriter{max: maxProbeBody}
	w := io.Writer(head)
	if body != nil {
		w = io.MultiWriter(head, body)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, maxStageFetchBytes+1))
	a.Body, a.Cut = head.b, head.cut
	switch {
	case err != nil:
		return a, err
	case n > maxStageFetchBytes:
		return a, outbound.Failed(ReasonResponseTooLarge, "GET "+a.Address+" answered more than the "+strconv.Itoa(maxStageFetchBytes>>20)+
			" MiB the test reads")
	}
	return a, nil
}

// ask is a format's stage's request of an address on a host beside the upstream URL's, held to the host rule of every fetch of the
// repository (Client.Allowed) before anything is sent, and read as the probe is: its first 64 KiB and no more. A host the repository may
// not reach fails with no exchange, since nothing was asked.
func (p *probeCheck) ask(ctx context.Context, s *outbound.Step, u *url.URL) (catalog.ProbeAnswer, error) {
	if err := p.cl.Allowed(u); err != nil {
		s.Answer(nil)
		if hasCode(err, errs.CodeInsecureRedirect) {
			return catalog.ProbeAnswer{}, outbound.Failed(ReasonInsecureRedirect, addressOf(u)+" is reached over plain http, which an https upstream never is")
		}
		return catalog.ProbeAnswer{}, outbound.Failed(ReasonHostNotAllowed, "the remote reads "+addressOf(u)+", and "+strings.ToLower(u.Hostname())+
			" is neither the upstream's host nor one of the repository's further hosts; Quader did not ask it")
	}
	resp, a, err := p.get(ctx, s, u)
	if err != nil {
		return a, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody+1))
	a.Body, a.Cut = body[:min(len(body), maxProbeBody)], len(body) > maxProbeBody
	return a, err
}

// get sends a stage's GET of u and names the request and its status on the stage; the caller reads and closes the body of the response,
// which is nil beside an error.
func (p *probeCheck) get(ctx context.Context, s *outbound.Step, u *url.URL) (*http.Response, catalog.ProbeAnswer, error) {
	asked := addressOf(u)
	ctx = outbound.WithCall(ctx, outbound.Call{Repo: p.cl.key, FlightRole: probeFlightRole})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, catalog.ProbeAnswer{}, outbound.Failed(outbound.ReasonRequestFailed, "the request the format asks cannot be built")
	}
	resp, err := p.t.Client().Do(req) //nolint:gosec // G704: below the upstream an administrator tests, or on a host the repository may reach; the client checks every address against the egress policy (R-REPO-038)
	if err != nil {
		return nil, catalog.ProbeAnswer{}, redirectFailure(err)
	}
	s.Fact("request", "GET "+asked)
	s.Fact("status", resp.Status)
	a := catalog.ProbeAnswer{Address: asked, Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Header: resp.Header}
	if f := resp.Request.URL; f.String() != u.String() {
		a.Reached = addressOf(f)
	}
	return resp, a, nil
}

// headWriter keeps the first max bytes written to it and drops the rest; cut says more came.
type headWriter struct {
	b   []byte
	max int
	cut bool
}

func (h *headWriter) Write(b []byte) (int, error) {
	room := h.max - len(h.b)
	h.b = append(h.b, b[:min(max(room, 0), len(b))]...)
	h.cut = h.cut || len(b) > room
	return len(b), nil
}
