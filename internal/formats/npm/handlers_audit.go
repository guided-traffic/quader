package npm

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/qname"
)

// The security audit (R-NPM-038). A remote repository forwards the bulk advisory request
// of npm 7 and later, pnpm 11 and later and `yarn npm audit` to its advisory provider
// through its upstream client, with only the names it has fetched from its upstream and
// that nothing marks internal; a virtual repository forwards through its first forwarding
// remote member (Q-NPM-62). The forwarded set is decided by one query before the provider
// is asked, so no connection is held while it answers (R-NPM-046).

// auditBulkPath is the bulk advisory endpoint below a registry URL, of quader and of the
// provider.
const auditBulkPath = "-/npm/v1/security/advisories/bulk"

// Bounds of an audit body beyond npm.audit.maxBodySize (Q-NPM-64).
const (
	// auditInflation is the ratio of R-NPM-038: a body may decompress to ten times
	// maxBodySize.
	auditInflation = 10
	// auditMaxNames bounds the names of one body, and so the parameter of the query.
	auditMaxNames = 100_000
	// auditMaxListed bounds the versions of one body over all its names: an install tree names each package in one to three versions.
	auditMaxListed = 500_000
	// auditMaxString bounds one string of a body, which the decoder holds whole: a name is at most 214 characters and a version 256.
	auditMaxString = 64 << 10
)

// The reasons a name is withheld, in the order they are decided: a name is counted once,
// by the first that applies (Q-NPM-63).
const (
	withheldLocal      = "local"
	withheldClaimed    = "claimed"
	withheldPinned     = "pinned"
	withheldNotProxied = "not_proxied"
)

func withheldReasons() []string {
	return []string{withheldLocal, withheldClaimed, withheldPinned, withheldNotProxied}
}

// The texts of R-NPM-038; the guide quotes them (guide_test.go).
const (
	auditUnavailableText = "security audit is not available on repository %s; it is disabled or no upstream provides advisories"
	auditPartialNotice   = "Quader audited %d of %d packages; %d internal or not yet proxied names were not sent to the advisory provider"
)

// auditUnavailable is the 501 of R-NPM-038.
func auditUnavailable(key string) error {
	return errs.E(errs.NotImplemented, errs.CodeNPMAuditUnavailable, fmt.Sprintf(auditUnavailableText, key))
}

// auditForwarder is the remote repository an audit is forwarded through.
type auditForwarder struct {
	// rq is the request addressed to the forwarding remote.
	rq  *formats.Request
	set auditSettings
	// virtualID is the requesting virtual repository whose pin rules apply; 0 for a
	// request addressed to the remote.
	virtualID int64
}

// forwarder finds the repository that forwards an audit of rq, or the 501 (Q-NPM-62). A
// request that may not reach an upstream never forwards: the cache view of a remote, an
// endpoint that does not fill caches, and an endpoint with exposure rules, where the split
// into forwarded and withheld names would tell which names the remote has fetched (R-NPM-048).
// A virtual repository forwards through the first enabled remote member in resolution order
// whose mode is forward, whoever asks, and the caller needs read on it (R-AUTHZ-016).
func (f *Format) forwarder(ctx context.Context, rq *formats.Request) (*auditForwarder, error) {
	if rq.CacheView || rq.Endpoint.Rules || !rq.Endpoint.CacheFill {
		return nil, auditUnavailable(rq.Repo.Name.String())
	}
	switch rq.Repo.Class {
	case formats.Remote:
		if s := settingsOf(rq.Repo.Config).Audit; auditModeOf(rq.Host, rq.Repo.Class, s) == auditForward {
			return &auditForwarder{rq: rq, set: s}, nil
		}
	case formats.Virtual:
		if auditModeOf(rq.Host, rq.Repo.Class, settingsOf(rq.Repo.Config).Audit) != auditForward {
			break // the virtual repository's own mode is local or disabled (R-VULN-017)
		}
		members := slices.Clone(rq.Repo.Members())
		sort.SliceStable(members, func(i, j int) bool { return members[i].PriorityMember && !members[j].PriorityMember })
		for i := range members {
			m := &members[i]
			s := settingsOf(m.Config).Audit
			if m.Class != formats.Remote || m.Disabled || auditModeOf(rq.Host, m.Class, s) != auditForward {
				continue
			}
			mrq, err := rq.Member(m)
			if err != nil {
				return nil, err
			}
			if err := rq.Host.Authorize(ctx, mrq, formats.Target{Actions: []formats.Action{formats.ActionRead}}); err != nil {
				return nil, err
			}
			return &auditForwarder{rq: mrq, set: s, virtualID: rq.RepoRef().ID}, nil
		}
	}
	return nil, auditUnavailable(rq.Repo.Name.String())
}

// handleAudit answers POST -/npm/v1/security/advisories/bulk (R-NPM-038, R-VULN-017): from quader's own advisory
// data in mode local, else through the forwarding remote. Every answer is counted by mode and outcome.
func (f *Format) handleAudit(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	mode := auditModeOf(rq.Host, rq.Repo.Class, settingsOf(rq.Repo.Config).Audit)
	release, err := f.replicaOf(rq.Host).auditSlot(ctx, auditBusyWait)
	if err == nil {
		if mode == auditLocal {
			err = f.handleAuditLocal(ctx, rq, w)
		} else {
			err = f.handleAuditForward(ctx, rq, w)
		}
		release()
	}
	rq.Host.Vulnerabilities().CountAudit(ID, mode, auditOutcome(err))
	return err
}

// The audit slots of a replica (R-NPM-038): an audit holds the names and versions of its body, whose text is at most ten times
// npm.audit.maxBodySize and whose number is bounded (Q-NPM-139), and the memory guard counts it as one download slot, so the slots are
// what bounds the memory of audits on a replica (H-301 has the figures).
const (
	// auditSlots is the number of audits a replica answers at a time.
	auditSlots = 4
	// auditBusyWait is how long an audit waits for a slot before it is answered 503 server_busy with Retry-After.
	auditBusyWait = 2 * time.Second
)

// auditSlot takes one of the replica's audit slots within wait; release gives it back. No slot within wait is 503 server_busy.
func (r *replica) auditSlot(ctx context.Context, wait time.Duration) (release func(), err error) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case r.audits <- struct{}{}:
		return func() { <-r.audits }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy,
			"The replica is answering as many audits as it holds in memory at a time; retry after the Retry-After period.",
			errs.WithRetryAfter(time.Second))
	}
}

// auditOutcome is the outcome label of quader_vuln_audit_requests_total.
func auditOutcome(err error) string {
	if err == nil {
		return "ok"
	}
	e, ok := errs.As(err)
	switch {
	case !ok:
		return "error"
	case e.Kind == errs.NotImplemented:
		return "refused"
	case e.Code == errs.CodeVulnerabilityDataUnavailable:
		return "unavailable"
	}
	return "error"
}

// handleAuditForward answers the bulk endpoint by forwarding (R-NPM-038).
func (f *Format) handleAuditForward(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	start := time.Now()
	fw, err := f.forwarder(ctx, rq)
	if err != nil {
		return err
	}
	body, err := readAuditBody(rq.Request, fw.rq.Repo.Name.String(), fw.set.MaxBodySize)
	if err != nil {
		return err
	}
	forward, withheld, err := f.auditSplit(ctx, rq, fw, body)
	if err != nil {
		return err
	}
	rep := f.replicaOf(rq.Host)
	rep.met.auditWithheld(fw.rq.Repo.Name.String(), withheld)
	notice := ""
	if n := len(body) - len(forward); n > 0 {
		notice = fmt.Sprintf(auditPartialNotice, len(forward), len(body), n)
	}
	if len(forward) == 0 {
		auditHeaders(w, notice)
		return writeJSON(w, http.StatusOK, struct{}{})
	}
	payload, err := json.Marshal(forward)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	fctx, cancel := context.WithDeadline(ctx, start.Add(rep.auditBound(fw.set.Timeout)))
	defer cancel()
	resp, err := rq.Host.Remote().Exchange(fctx, fw.rq, formats.Exchange{
		Method: http.MethodPost, Base: fw.set.Provider, Path: auditBulkPath, Body: payload,
		Header: http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json"}, "Accept-Encoding": {"identity"}},
	})
	switch {
	case errors.Is(err, formats.ErrOffline):
		return auditUnavailable(rq.Repo.Name.String())
	case err != nil:
		return providerFailed(fw.rq.Repo.Name.String(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return providerStatus(fw.rq.Repo.Name.String(), resp.StatusCode)
	}
	if resp.ContentLength > MaxDocumentBytes {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The answer of the advisory provider of "+fw.rq.Repo.Name.String()+" is too large.")
	}
	auditHeaders(w, notice)
	h := w.Header()
	h.Set("Content-Type", "application/json")
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		h.Set("Content-Type", ct)
	}
	if ce := resp.Header.Get("Content-Encoding"); ce != "" {
		h.Set("Content-Encoding", ce)
	}
	if resp.ContentLength >= 0 {
		h.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}
	w.WriteHeader(http.StatusOK)
	n, err := io.Copy(w, io.LimitReader(resp.Body, MaxDocumentBytes+1))
	if err == nil && n > MaxDocumentBytes {
		err = errors.New("npm: the answer of the advisory provider exceeds its bound")
	}
	return err
}

// auditHeaders sets the headers of an answer: never stored, and the notice when names
// were withheld (R-NPM-005).
func auditHeaders(w http.ResponseWriter, notice string) {
	w.Header().Set("Cache-Control", "no-store")
	// A volatile route has no content wrapper; the provider's answer is not to be sniffed.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if notice != "" {
		w.Header().Set("npm-notice", notice)
	}
}

// auditSplit decides which names of the body are forwarded (R-NPM-038, Q-NPM-63): the
// names the forwarding remote holds a stored document of and whose patterns, and those of
// the requesting virtual repository, admit, minus every name a local npm repository holds,
// a claim of any scope covers or a pin rule of the virtual repository selects. withheld
// counts the others by reason.
func (f *Format) auditSplit(ctx context.Context, rq *formats.Request, fw *auditForwarder, body map[string][]string) (map[string][]string, map[string]int, error) {
	withheld := map[string]int{}
	var asked []string
	for n := range body {
		if _, err := name.Parse(n); err != nil {
			withheld[withheldNotProxied]++ // no npm name, so never fetched
			continue
		}
		asked = append(asked, n)
	}
	forward := map[string][]string{}
	if len(asked) == 0 {
		return forward, withheld, nil
	}
	sort.Strings(asked)
	st, err := storeOf(rq.Host.FormatData(ID))
	if err != nil {
		return nil, nil, err
	}
	facts, err := st.AuditNames(ctx, fw.rq.RepoRef().ID, fw.virtualID, asked)
	if err != nil {
		return nil, nil, err
	}
	readable, err := readableNames(ctx, rq, fw)
	if err != nil {
		return nil, nil, err
	}
	for _, a := range facts {
		reason := withheldReason(a, admitted(rq, fw, a.Name) && readable(a.Name))
		if reason == "" {
			forward[a.Name] = body[a.Name]
			continue
		}
		withheld[reason]++
	}
	return forward, withheld, nil
}

// withheldReason is the first reason that withholds a name, "" for a name that is forwarded.
func withheldReason(a rows.AuditName, admitted bool) string {
	switch {
	case a.Local:
		return withheldLocal
	case a.Claimed:
		return withheldClaimed
	case a.Pinned:
		return withheldPinned
	case !a.Proxied || !admitted:
		return withheldNotProxied
	}
	return ""
}

// readableNames is the caller's read of the names on the forwarding remote (R-AUTHZ-016, Q-NPM-81), decided as a read
// through the repository the client addressed: a name the caller may not read is withheld as one the remote has not
// proxied, so neither the provider's answer nor the notice tells the caller whether the remote fetched a name its grants
// hide. A caller who reads the remote whole is asked nothing per name.
func readableNames(ctx context.Context, rq *formats.Request, fw *auditForwarder) (func(string) bool, error) {
	key := fw.rq.Repo.Name
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{key})
	if err != nil {
		return nil, err
	}
	switch scope.Shape(key) {
	case formats.ReadAll:
		return func(string) bool { return true }, nil
	case formats.ReadNone:
		return func(string) bool { return false }, nil
	}
	return func(n string) bool { return scope.MayRead(key, n, "") }, nil
}

// admitted says whether the include and exclude patterns of the forwarding remote, of
// the requesting virtual repository and of each nested virtual repository the remote is
// reached through admit a name (R-REPO-005, R-REPO-018), and whether the forwarding
// remote's delivery rules deliver some version of it: a remote has rules where it had
// patterns, and never asks its upstream about a name they do not deliver (remote-curation.md
// R-CUR-002). A name they refuse is one the remote does not proxy, whatever it fetched
// before the pattern or the rule was set.
func admitted(rq *formats.Request, fw *auditForwarder, n string) bool {
	if set := formats.Delivery(fw.rq); set != nil && !set.Package(n).Delivered {
		return false
	}
	if !fw.rq.Repo.Admits(n, false) || fw.virtualID != 0 && !rq.Repo.Admits(n, false) {
		return false
	}
	for _, c := range rq.Repo.Through(fw.rq.Repo.Name) {
		if !c.Admits(n, false) {
			return false
		}
	}
	return true
}

// readAuditBody reads an audit body within its bounds (Q-NPM-64, Q-NPM-139): maxBody bytes as sent, ten times that decompressed, at
// most auditMaxNames names, each a list of versions, and auditMaxListed versions in all. The names and versions are decoded straight from
// the stream: neither the body nor its decompressed form is held.
// key is the repository whose settings bound it, which for an audit through a virtual repository is the forwarding member: a caller
// of a Bastion reads "this repository" instead (bastion.md R-BAS-114, Q-BAS-387).
func readAuditBody(r *http.Request, key string, maxBody int64) (map[string][]string, error) {
	const text = "The audit body exceeds what %s accepts: %d bytes as sent, ten times that decompressed, %d package names, %d versions in all."
	tooLarge := errs.E(errs.TooLarge, errs.CodeNPMTooLarge, fmt.Sprintf(text, key, maxBody, auditMaxNames, auditMaxListed),
		errs.WithForwardDetail(fmt.Sprintf(text, "this repository", maxBody, auditMaxNames, auditMaxListed)))
	if r.ContentLength > maxBody {
		return nil, tooLarge
	}
	rd, unreadable := untrusted.Limit(r.Body, maxBody), "The audit body could not be read."
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding"))) {
	case "", "identity":
	case "gzip", "x-gzip":
		unreadable = "The audit body is no gzip stream."
		zr, err := gzip.NewReader(rd)
		switch {
		case untrusted.IsTooLarge(err):
			return nil, tooLarge
		case err != nil:
			return nil, errs.E(errs.Invalid, errs.CodeInvalid, unreadable, errs.WithCause(err))
		}
		rd = zr
	default:
		return nil, errs.E(errs.Unsupported, errs.CodeUnsupported, "An audit body is sent as gzip or without a content coding.")
	}
	rd = &shortStrings{r: untrusted.Limit(rd, maxBody*auditInflation), max: auditMaxString}
	body, err := decodeAudit(rd, auditMaxNames, auditMaxListed)
	switch {
	case untrusted.IsTooLarge(err):
		return nil, tooLarge
	case untrusted.IsRefused(err):
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The audit body is not a JSON object of package names and lists of versions.", errs.WithCause(err))
	case err != nil:
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, unreadable, errs.WithCause(err))
	}
	return body, nil
}

// decodeAudit decodes the object of names and version lists that is the whole of r: at most maxNames names and maxVersions versions over
// all of them. Of a name listed twice the last list counts, and the versions of both.
func decodeAudit(r io.Reader, maxNames, maxVersions int) (map[string][]string, error) {
	dec := json.NewDecoder(r)
	body := map[string][]string{}
	left := maxVersions
	err := untrusted.WalkObject(dec, maxNames, func(name string) error {
		versions := []string{}
		err := untrusted.WalkArray(dec, left, func() error {
			tok, err := dec.Token()
			if err != nil {
				return err
			}
			v, ok := tok.(string)
			if !ok {
				return untrusted.Refused("a version is not a string")
			}
			versions = append(versions, v)
			return nil
		})
		left -= len(versions)
		body[name] = versions
		return err
	})
	if err != nil {
		return nil, err
	}
	switch _, err := dec.Token(); {
	case err == nil:
		return nil, untrusted.Refused("the document holds data after its first value")
	case !errors.Is(err, io.EOF):
		return nil, err
	}
	return body, nil
}

// shortStrings fails with TooLarge once max bytes of JSON pass without the quote that begins or ends a string: a decoder over it never
// holds a longer string, or a longer run of spaces, than max. A quote behind a backslash is counted as part of the string, so no string
// evades it.
type shortStrings struct {
	r    io.Reader
	max  int
	run  int
	last byte
}

func (s *shortStrings) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	for _, c := range p[:n] {
		s.run++
		if c == '"' && s.last != '\\' {
			s.run = 0
		}
		if s.last = c; s.run > s.max {
			return 0, untrusted.TooLarge(fmt.Sprintf("a string of the document is longer than %d bytes", s.max))
		}
	}
	return n, err
}

// providerFailed is the 502 of a forward that got no answer (R-NPM-038): the code of the
// engine's classification, the status of an upstream failure.
func providerFailed(key string, err error) error {
	e, ok := errs.As(err)
	if !ok {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "The advisory provider of "+key+" cannot be reached.", errs.WithCause(err))
	}
	if e.Kind == errs.UpstreamFailed || e.Code == errs.CodeUpstreamPaced { // the pace is the remote's own: 503 with the time to wait
		return e
	}
	return errs.E(errs.UpstreamFailed, e.Code, e.Detail, errs.WithCause(err))
}

// providerStatus is the 502 of a provider that did not answer 200.
func providerStatus(key string, status int) error {
	code := errs.CodeUpstreamUnexpectedStatus
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		code = errs.CodeUpstreamAuthFailed
	case status >= 500:
		code = errs.CodeUpstreamError
	}
	return errs.E(errs.UpstreamFailed, code, "The advisory provider of "+key+" answered "+strconv.Itoa(status)+".")
}

// handleAuditLegacy answers npm 6's audit endpoints, -/npm/v1/security/audits and
// …/audits/quick, with 501 (R-NPM-038, Q-NPM-65). npm 7 to 10 fall back to the quick
// endpoint when the bulk request fails, and then print this answer, so a repository without
// a forwarder answers the text of the bulk endpoint.
func (f *Format) handleAuditLegacy(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	if auditModeOf(rq.Host, rq.Repo.Class, settingsOf(rq.Repo.Config).Audit) == auditLocal {
		if err := localAuditAllowed(rq); err != nil {
			return err
		}
	} else if _, err := f.forwarder(ctx, rq); err != nil {
		return err
	}
	return errs.E(errs.NotImplemented, errs.CodeNPMAuditUnavailable,
		"Quader answers security audits on the bulk advisory endpoint only, which npm 7 and later, pnpm 11 and later and yarn npm audit use; "+
			"npm asks this endpoint after its bulk request failed, and npm audit --loglevel=verbose shows why")
}
