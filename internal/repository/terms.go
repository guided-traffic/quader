package repository

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	neturl "net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The terms of an upstream's provider (R-REPO-062, Q-REPO-651, Q-REPO-652): a remote uses an upstream when it is switched on, so a write
// that leaves a remote switched on at a URL on the host of a preset with terms, where before it was not (created, switched on, or moved
// there from another host or terms version), needs the caller's confirmation of those terms: termsAccepted naming their version. Without
// it the write answers 422 upstream_terms_required and stores nothing; with it the write records repository.upstream_terms.accepted and
// keeps the confirmation with the repository (repository_terms, Q-REPO-121420), both in its transaction. The reconcile of the product's
// catalog writes the product's address and asks nothing.
//
//	write ─▶ termsAt(after) ─▶ none, or the same terms before and switched on ─▶ write
//	                        └▶ new terms ─▶ termsAccepted = version? ─▶ write + event + record
//	                                                                 └▶ 422 upstream_terms_required {terms, preset}

// termsUse is what a write asks of the caller's confirmation: the terms and the preset they come from, and the URL the remote uses.
type termsUse struct {
	terms  catalog.PresetTerms
	preset catalog.UpstreamPreset
	url    string
}

// termsAt are the terms that bind a remote document while it is switched on: those of the presets on its URL's host, of any registered
// format (a typed URL of the host as well as a preset's own). ok is false for another class, a switched-off remote, and a host no preset
// with terms has.
func (s *Service) termsAt(d *Document) (termsUse, bool) {
	if d == nil || d.Class != Remote || d.Disabled {
		return termsUse{}, false
	}
	rs, err := parseStoredRemote(d.Remote)
	if err != nil || rs.URL == "" {
		return termsUse{}, false
	}
	return s.termsOf(rs.URL)
}

// termsOf are the terms of the presets on url's host, of any registered format.
func (s *Service) termsOf(url string) (termsUse, bool) {
	if s.cat == nil {
		return termsUse{}, false
	}
	host := urlHost(url)
	if host == "" {
		return termsUse{}, false
	}
	for _, e := range s.cat.List() {
		if p, ok := termsPreset(e, host, url); ok {
			return termsUse{terms: *p.Terms, preset: p, url: url}, true
		}
	}
	return termsUse{}, false
}

// termsPreset is the preset with terms of the format e on host: the one whose URL is url, else the first (Q-REPO-651). Every preset of
// a host carries the same terms (catalog.checkTerms), so a URL typed on the host is bound by them as the preset's own URL is.
func termsPreset(e catalog.Entry, host, url string) (catalog.UpstreamPreset, bool) {
	var first *catalog.UpstreamPreset
	for i, p := range e.UpstreamPresets {
		if p.Terms == nil || urlHost(p.URL) != host {
			continue
		}
		if p.URL == url {
			return p, true
		}
		if first == nil {
			first = &e.UpstreamPresets[i]
		}
	}
	if first == nil {
		return catalog.UpstreamPreset{}, false
	}
	return *first, true
}

// urlHost is the host of a URL in lower case, without its port; "" for no URL.
func urlHost(raw string) string {
	u, err := neturl.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// inBulk keeps the preset repositories **Switch all on** may switch on. One whose provider attaches terms, which a caller confirms after
// reading them (R-REPO-062), and the archive of old releases (Q-DEB-105280) say something when they are switched on: each is switched on
// in its row, and the bulk leaves it off (R-REPO-073).
func (s *Service) inBulk(keys []string) []string {
	decls := wellknown.Declared(s.cat)
	return slices.DeleteFunc(keys, func(k string) bool {
		d, ok := wellknown.Lookup(decls, k)
		if !ok {
			return false
		}
		_, terms := s.termsOf(d.URL)
		return terms || d.OldReleases
	})
}

// checkTerms decides a write of the document nd over cur (nil for a create): the terms it asks the caller to confirm, or none. A write
// that asks and carries no confirmation of their version is refused.
func (s *Service) checkTerms(c Caller, cur, nd *Document) (*termsUse, error) {
	if c.product.on && c.product.reason == ReasonCatalog {
		return nil, nil
	}
	after, ok := s.termsAt(nd)
	if !ok {
		return nil, nil
	}
	if before, ok := s.termsAt(cur); ok && before.terms == after.terms {
		return nil, nil
	}
	if subtle.ConstantTimeCompare([]byte(c.TermsAccepted), []byte(after.terms.Version)) != 1 {
		return nil, termsRequired(after)
	}
	return &after, nil
}

// termsRequired is the refusal of a write that asks for the terms and carries no confirmation of them.
func termsRequired(u termsUse) error {
	return errs.E(errs.Unprocessable, errs.CodeUpstreamTermsRequired,
		u.preset.DisplayName+" is offered under its provider's terms ("+u.terms.URL+"). Nothing was stored; send the request again with "+
			"termsAccepted set to "+u.terms.Version+" to confirm them.",
		errs.WithExtension("terms", map[string]string{"url": u.terms.URL, "note": u.terms.Note, "version": u.terms.Version}),
		errs.WithExtension("preset", map[string]string{"id": u.preset.ID, "displayName": u.preset.DisplayName}))
}

// TermsConfirmation is the latest confirmation of the terms a remote's provider attaches to its upstream (R-REPO-062): which version of
// which preset's terms, when, and who gave it. The server writes it and nothing decides by it (Q-REPO-121420).
type TermsConfirmation struct {
	Preset      string
	Version     string
	URL         string
	ConfirmedAt time.Time
	// ConfirmedBy is the principal's reference (managed.Ref), "" when the account is gone or the actor was no principal.
	ConfirmedBy string
}

// termsConfirmation reads the confirmation the repository id keeps; nil without one.
func termsConfirmation(ctx context.Context, qs *q.Queries, id int64) (*TermsConfirmation, error) {
	rows, err := qs.RepositoryTermsOf(ctx, id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	r := rows[0]
	out := &TermsConfirmation{Preset: r.Preset, Version: r.Version, URL: r.Url, ConfirmedAt: time.UnixMicro(r.ConfirmedUs).UTC()}
	if r.ByName != "" {
		out.ConfirmedBy = managed.Ref(r.ByKind, r.ByName)
	}
	return out, nil
}

// details is the audit details of the confirmation u: the terms, and the server of the remote.
func (u termsUse) details() map[string]string {
	return map[string]string{"preset": u.preset.ID, "version": u.terms.Version, "url": u.terms.URL, "remote": originOf(u.url)}
}

// recordTerms records the confirmation u of the write that left st: the event repository.upstream_terms.accepted and the record the
// repository keeps, in the write's transaction.
func (s *Service) recordTerms(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, st *Stored, u *termsUse) error {
	if u == nil {
		return nil
	}
	r := st.Repository
	raw, err := json.Marshal(u.details())
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(r.ID, 10, 64)
	if err != nil {
		return err
	}
	if err := qs.SetRepositoryTerms(ctx, q.SetRepositoryTermsParams{
		RepoID: id, Preset: u.preset.ID, Version: u.terms.Version, Url: u.terms.URL, ConfirmedBy: c.principalID(),
	}); err != nil {
		return err
	}
	if st.Terms, err = termsConfirmation(ctx, qs, id); err != nil {
		return err
	}
	return s.rec.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventRepositoryUpstreamTermsAccepted, Actor: c.Actor, Outcome: audit.Success, Source: c.Source,
		Subject: audit.Subject{Kind: "repository", ID: r.ID, Name: r.Name.String()}, Project: r.Name.Project, Details: raw,
	})
}
