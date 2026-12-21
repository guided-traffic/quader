package ci

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/ci/subject"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The exchange's one transaction (R-CI-007 steps 3 to 10, R-CI-018, R-CI-020, Q-CI-15, Q-CI-49): the issuer row FOR
// SHARE and the versions compared with what the replica's copies hold, which confirms the selection made on the copy
// before the transaction; on a mismatch the second validation against the re-read issuer (R-CI-004 steps 5 to 9,
// with the key set already held) and the evaluation of the mapping set read from PostgreSQL FOR SHARE; the restore
// cut-off; the jti; the selection's failure, the derived grants (R-CI-024, exchange_derived.go), the bundle, the scope,
// the lifetimes (Q-CI-47), the token row, the issuance record and ci.exchange.succeeded. Everything between the statements is
// computed in memory: no Valkey, issuer or other service is called (R-ARCH-019). Any failure rolls the
// transaction back, so a refused or failed exchange leaves its jti unused: no row, or under single use the row prepareJTI
// wrote before the transaction, at count 0.

// exchangeQueries are the statements of ci_exchange.sql the transaction runs; *q.Queries implements them, and the
// unit tests of the second mismatch replace them (ExchangeService.queries).
type exchangeQueries interface {
	CiExchangeLockMappings(ctx context.Context, ids []string) ([]q.CiExchangeLockMappingsRow, error)
	CiExchangeClock(ctx context.Context) (q.CiExchangeClockRow, error)
	CiExchangeRestoredAt(ctx context.Context) (int64, error)
	CiExchangePrepareJTI(ctx context.Context, arg q.CiExchangePrepareJTIParams) error
	CiExchangeLockJTI(ctx context.Context, arg q.CiExchangeLockJTIParams) (q.CiExchangeLockJTIRow, error)
	CiExchangeUseJTI(ctx context.Context, arg q.CiExchangeUseJTIParams) (int32, error)
	CiExchangeInsertIssuance(ctx context.Context, arg q.CiExchangeInsertIssuanceParams) error
	// The statements of the grants derived from the job's subject (exchange_derived.go, R-CI-024).
	CiExchangeTriggeringUser(ctx context.Context, arg q.CiExchangeTriggeringUserParams) ([]q.CiExchangeTriggeringUserRow, error)
	CiGroupsByName(ctx context.Context, names []string) ([]q.CiGroupsByNameRow, error)
	CiExchangeServiceAccounts(ctx context.Context, ids []string) ([]q.CiExchangeServiceAccountsRow, error)
}

// pgQueries is the statements of the PostgreSQL store on the exchange's transaction.
func pgQueries(tx meta.Tx) (exchangeQueries, error) { return queriesOf(tx) }

// exchangeInput is what steps 1 and 2 established outside the transaction, and the selection on the replica's copy
// of the mapping set (Q-CI-49): the transaction only confirms the versions it was made at.
type exchangeInput struct {
	unverified subject.Unverified
	keys       *heldKeys
	issuer     Issuer
	verified   subject.Verified
	set        MappingSet
	sel        Selection
}

// evaluation is steps 4 to 7 on one mapping set.
type evaluation struct {
	set MappingSet
	sel Selection
}

// issued is what the transaction produced.
type issued struct {
	res ExchangeResult
}

// issue runs the transaction. The transaction runner may run fn again after a failover, so fn starts each attempt
// from the input and leaves its findings in the trace only through the attempt that ends.
func (s *ExchangeService) issue(ctx context.Context, req ExchangeRequest, p params, in exchangeInput, st *trace) (ExchangeResult, error) {
	if err := s.prepareJTI(ctx, in); err != nil {
		return ExchangeResult{}, s.unavailable(err)
	}
	var out issued
	// at is the trace of the last attempt: each attempt starts from the trace before the transaction, and a transaction that
	// never began (no connection within the retry bound) keeps that trace, with the request ID and the issuer for the log line.
	at := *st
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		at = *st
		var err error
		out, err = s.inTx(ctx, tx, req, p, in, &at)
		return err
	})
	*st = at
	if st.stale {
		s.o.Issuers.Reload(ctx, in.issuer)
	}
	if err != nil {
		return ExchangeResult{}, s.unavailable(err)
	}
	return out.res, nil
}

func (s *ExchangeService) inTx(ctx context.Context, tx meta.Tx, req ExchangeRequest, p params, in exchangeInput, st *trace) (issued, error) {
	qs, err := s.queries(tx)
	if err != nil {
		return issued{}, err
	}
	row, err := s.o.Issuers.LockShareTx(ctx, tx, in.issuer.ID)
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return issued{}, refuse(reason.UnknownIssuer, "the CI issuer of the token's iss no longer exists")
	}
	if err != nil {
		return issued{}, err
	}
	v := in.verified
	ev, current, err := s.evaluateCached(ctx, qs, row, in)
	if err != nil {
		return issued{}, err
	}
	if !current {
		st.stale = true
		if row.Version != in.issuer.Version {
			// The issuer's settings changed under the copy: R-CI-004 steps 5 to 9 again against the re-read row,
			// with the keys this exchange already holds (R-CI-007).
			if err := subject.CheckIssuer(true, row.Enabled); err != nil {
				return issued{}, s.failure(err)
			}
			if v, err = in.unverified.Verify(ctx, row.Settings(), in.keys, s.now()); err != nil {
				return issued{}, s.failure(err)
			}
			if ee := checkJTI(row, v); ee != nil {
				return issued{}, ee
			}
		}
		if ev, err = s.evaluateFresh(ctx, tx, qs, row, v.Claims, p.admin); err != nil {
			return issued{}, err
		}
	}
	if err := s.replay(ctx, qs, row, v, st); err != nil {
		return issued{}, err
	}
	if ev.sel.Failure != "" {
		return issued{}, refuse(ev.sel.Failure, ev.sel.Detail)
	}
	owned, ee := withOwnedChoices(ev.sel)
	if ee != nil {
		return issued{}, ee
	}
	sel, err := s.resolveDerived(ctx, qs, row, v.Claims, owned)
	if err != nil {
		return issued{}, err
	}
	return s.mint(ctx, tx, qs, req, p, row, v, sel)
}

// evaluateCached confirms the selection made on the replica's copy before the transaction (Q-CI-49) against the
// locked issuer row and the contributing mapping rows (FOR SHARE): current is false when any of them changed
// (Q-CI-15). Every mapping write takes the issuer row FOR UPDATE and moves its mappings_version, and this
// transaction holds the row FOR SHARE, so equal versions mean that the copy is the committed set and that it stays
// so until the commit: the selection is the one an evaluation inside the transaction would make, and the
// transaction evaluates nothing on this path.
func (s *ExchangeService) evaluateCached(ctx context.Context, qs exchangeQueries, row Issuer, in exchangeInput) (evaluation, bool, error) {
	if row.Version != in.issuer.Version || row.MappingsVersion != in.set.MappingsVersion {
		return evaluation{}, false, nil
	}
	same, err := s.matchedUnchanged(ctx, qs, in.sel)
	if err != nil || !same {
		return evaluation{}, false, err
	}
	return evaluation{set: in.set, sel: in.sel}, true, nil
}

// evaluateFresh reads the mapping set FOR SHARE in the transaction, which refreshes the replica's copy, and
// evaluates it. A set that disagrees with the locked issuer row, or matched rows that changed again, are the second
// mismatch: configuration_changed (R-CI-007). Under the lock protocol of R-CI-009 neither can happen (every
// mapping write locks the issuer row this transaction holds FOR SHARE); a writer outside the protocol can cause it.
// This is the one path that evaluates inside the transaction (Q-CI-49): only after the copy was found behind, at
// most once per exchange, over a set bounded by ci.mappings.max_per_issuer and the condition limits, with the
// compiled conditions and without a trace.
func (s *ExchangeService) evaluateFresh(ctx context.Context, tx meta.Tx, qs exchangeQueries, row Issuer, c claims.Claims, admin bool) (evaluation, error) {
	set, err := s.o.Mappings.SetTx(ctx, tx, row.ID)
	if err != nil {
		return evaluation{}, err
	}
	if set.MappingsVersion != row.MappingsVersion || set.IssuerVersion != row.Version {
		return evaluation{}, configurationChanged()
	}
	sel := SelectFor(set, row.Profile().Roles, c, admin)
	same, err := s.matchedUnchanged(ctx, qs, sel)
	if err != nil {
		return evaluation{}, err
	}
	if !same {
		return evaluation{}, configurationChanged()
	}
	return evaluation{set: set, sel: sel}, nil
}

func configurationChanged() *ExchangeError {
	return &ExchangeError{Reason: reason.ConfigurationChanged, Description: "the configuration of the issuer changed during the exchange; retry", RetryAfter: time.Second}
}

// matchedUnchanged re-reads the contributing mappings FOR SHARE and reports whether each is still enabled and at
// the version the evaluation used (R-CI-007). It sets each contribution's writer from the row it read (Q-AUTHZ-430): a user's
// deletion changes the writer without moving the version, so the replica's copy of the set may hold one that is gone.
func (s *ExchangeService) matchedUnchanged(ctx context.Context, qs exchangeQueries, sel Selection) (bool, error) {
	if len(sel.Contributions) == 0 {
		return true, nil
	}
	ids := make([]string, 0, len(sel.Contributions))
	want := map[string]int64{}
	for _, c := range sel.Contributions {
		ids = append(ids, c.Mapping.ID)
		want[c.Mapping.ID] = c.Mapping.Version
	}
	rows, err := qs.CiExchangeLockMappings(ctx, ids)
	if err != nil {
		return false, err
	}
	if len(rows) != len(ids) {
		return false, nil
	}
	writers := make(map[string]token.Issuer, len(rows))
	owns := make(map[string]bool, len(rows))
	for _, r := range rows {
		if !r.Enabled || r.Version != want[r.ID] {
			return false, nil
		}
		writers[r.ID] = token.Issuer{ID: r.WrittenBy, WasExternal: r.WriterWasExternal}
		owns[r.ID] = r.WriterOwns
	}
	for i := range sel.Contributions {
		sel.Contributions[i].Writer = writers[sel.Contributions[i].Mapping.ID]
		sel.Contributions[i].WriterOwns = owns[sel.Contributions[i].Mapping.ID]
	}
	return true, nil
}

// withOwnedChoices drops the contribution of a project's provisioning choice whose writer the transaction found no longer an
// active Owner of the project (R-CI-041, Q-CI-141): such a choice administers nothing. When a dropped choice leaves the token no
// provisioning contribution, the exchange asked for admin and is refused as scope_not_granted with the cause; the evaluator asks
// the same question again on every request of a token (authz, ciProvisionedRole).
func withOwnedChoices(sel Selection) (Selection, *ExchangeError) {
	dropped := ""
	kept := make([]Contribution, 0, len(sel.Contributions))
	for _, c := range sel.Contributions {
		if c.Mapping.ProjectChoice() && !c.WriterOwns {
			dropped = c.Mapping.ShortName()
			continue
		}
		kept = append(kept, c)
	}
	if dropped == "" {
		return sel, nil
	}
	if !slices.ContainsFunc(kept, func(c Contribution) bool { return c.Mapping.Choice() }) {
		return Selection{}, refuse(reason.ScopeNotGranted, "the provisioning choice "+dropped+" acts with the Owner role of the user who chose it, who is no longer an Owner of the project")
	}
	sel.Contributions = kept
	return sel, nil
}

// prepareJTI writes the row of a single-use jti with count 0, in a short transaction before the exchange's, when the replica's
// copy of the issuer has single use on (R-CI-018): the exchange's transaction then claims a committed row without waiting
// (replay). Two exchanges that prepare one jti at once wait only for each other's insert, which commits at once.
func (s *ExchangeService) prepareJTI(ctx context.Context, in exchangeInput) error {
	if !in.issuer.SingleUseSubjectTokens || in.verified.JTI == "" {
		return nil
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := s.queries(tx)
		if err != nil {
			return err
		}
		return qs.CiExchangePrepareJTI(ctx, q.CiExchangePrepareJTIParams{IssuerID: in.issuer.ID, Jti: in.verified.JTI, ExpiresUnix: ceilUnix(in.verified.ExpiresAt)})
	})
}

// replay is the restore cut-off and the jti upsert (R-CI-018), with the settings of the re-read issuer row. Under
// single use the exchange first claims the jti's row (prepareJTI wrote it) without waiting: while another exchange of it
// holds the row, this one is subject_token_replayed at once rather than waiting in the upsert for the other's outcome, a
// wait that a slow transaction would end at the statement bound. A row that was not prepared (the replica's copy had
// single use off when the re-read row has it on) is inserted by the upsert, which may wait as without single use. A jti exchanged before is subject_token_replayed by its count. Without single use the
// count is kept and, past ci.replay.warn_after_exchanges, the exchange records ci.exchange.repeated. A database error is
// returned as it is, for the transaction runner to classify: a statement past its bound is the 503 of R-ARCH-019.
func (s *ExchangeService) replay(ctx context.Context, qs exchangeQueries, row Issuer, v subject.Verified, st *trace) error {
	if row.SingleUseSubjectTokens {
		us, err := qs.CiExchangeRestoredAt(ctx)
		if err != nil {
			return err
		}
		if predatesRestore(v.IssuedAt, restoredAtOf(us), time.Duration(row.ClockSkewSeconds)*time.Second) {
			return refuse(reason.SubjectTokenPredatesRestore, "the subject token was issued before the last restore of Quader finished; request a new one")
		}
	}
	if v.JTI == "" {
		return nil
	}
	if row.SingleUseSubjectTokens {
		claim, err := qs.CiExchangeLockJTI(ctx, q.CiExchangeLockJTIParams{IssuerID: row.ID, Jti: v.JTI})
		if err != nil {
			return err
		}
		if claim.Present && !claim.Locked {
			st.jti, st.replayed, st.concurrent = v.JTI, true, true
			return refuse(reason.SubjectTokenReplayed, "the issuer allows each subject token once, and another exchange of this one is running")
		}
	}
	n, err := qs.CiExchangeUseJTI(ctx, q.CiExchangeUseJTIParams{IssuerID: row.ID, Jti: v.JTI, ExpiresUnix: ceilUnix(v.ExpiresAt)})
	if err != nil {
		return err
	}
	st.jti, st.count = v.JTI, n
	switch {
	case row.SingleUseSubjectTokens && n > 1:
		st.replayed = true
		return refuse(reason.SubjectTokenReplayed, "the issuer allows each subject token once, and this one was exchanged before")
	case !row.SingleUseSubjectTokens && int(n) > s.o.Config.Replay.WarnAfterExchanges:
		st.repeated = true
	}
	return nil
}

// ceilUnix is an instant in whole seconds, rounded up: the replay set never stores a subject expiry earlier than the
// token's own (R-CI-018, Q-CI-51), whatever fraction of a second its exp carries.
func ceilUnix(t time.Time) int64 {
	s := t.Unix()
	if time.Unix(s, 0).Before(t) {
		s++
	}
	return s
}

// mint is steps 8 to 10: the lifetime of the token and of each contribution, the bundle, the scope, the token row,
// the issuance record and the event.
//
// Every contribution is the tier's own (R-CI-009, Q-CI-47): the token belongs to its owner's mapping (tokenOwner:
// the system tier's when it contributes), whose bound with the issuer's and the global bounds is the token's
// lifetime (R-CI-016); a project tier's maxTtlSeconds ends that contribution only, frozen as its expiry on the
// database clock that the token row's expiry counts from; and the bundle carries the authorization epoch read
// here, against which the evaluator later decides whether each contributing mapping is still active.
func (s *ExchangeService) mint(ctx context.Context, tx meta.Tx, qs exchangeQueries, req ExchangeRequest, p params, row Issuer, v subject.Verified, sel Selection) (issued, error) {
	if len(sel.Contributions) == 0 {
		return issued{}, errors.New("ci: a selection without a failure has no contribution")
	}
	clock, err := qs.CiExchangeClock(ctx)
	if err != nil {
		return issued{}, err
	}
	roles := row.Profile().Roles
	id := roles.Of(v.Claims)
	f := claims.Frozen{
		Version: claims.FrozenVersion, Issuer: row.Name, IssuerID: row.ID, PublicIssuer: row.PublicIssuer, RepositoryID: id.RepositoryID,
		RepositoryPath: id.RepositoryPath, AuthzEpoch: clock.AuthzEpoch, Job: claims.JobOf(id),
	}
	names := make([]string, 0, len(sel.Contributions))
	for _, c := range sel.Contributions {
		f.Add(c.Frozen())
		names = append(names, c.Mapping.ShortName())
	}
	// Step 8, the scope, before step 9, the lifetime (R-CI-007's order).
	accounts, err := liveAccounts(ctx, qs, sel.Contributions)
	if err != nil {
		return issued{}, err
	}
	idx := s.o.Grants.CIScope(&f, accounts)
	sc, ee := narrow(f, p.items, idx)
	if ee != nil {
		return issued{}, ee
	}
	if ee := admitAdmin(&sc, p.admin); ee != nil {
		return issued{}, ee
	}
	if req.Package != nil {
		// The second entry into the exchange, a client's native trusted publishing (formats/npm.md R-NPM-022, formats/vsx.md
		// R-VSX-027): the token is bound to the package, and to the repository where the binding names one.
		if ee := bindPackage(&sc, *req.Package, idx); ee != nil {
			return issued{}, ee
		}
	}
	var issuerMax *time.Duration
	if row.MaxTTLSeconds != nil {
		d := time.Duration(*row.MaxTTLSeconds) * time.Second
		issuerMax = &d
	}
	cfg := s.o.Config.Token
	life, failure, detail := ComputeLifetime(TTLInput{
		Requested: p.ttl, Default: cfg.DefaultTTL, Max: cfg.MaxTTL, Min: cfg.MinTTL, IssuerMax: issuerMax,
		SubjectExpiresAt: v.ExpiresAt, Now: s.now(),
	}, sel.Contributions)
	if failure != "" {
		return issued{}, refuse(failure, detail)
	}
	dbNow := time.UnixMicro(clock.NowUs).UTC()
	sc.bundle.Contributions = slices.Clone(sc.bundle.Contributions)
	for i := range sc.bundle.Contributions {
		if life.Windows[i] < life.TTL {
			end := dbNow.Add(life.Windows[i])
			sc.bundle.Contributions[i].ExpiresAt = &end
		}
	}
	ttl := life.TTL
	snapshot := roles.Snapshot(v.Claims)
	owner := sel.Contributions[life.Owner].Mapping
	tok, err := s.o.Tokens.IssueCITx(ctx, tx, token.CITRequest{
		OwnerID: owner.PrincipalID, Description: description(row.Name, id.JobID), Frozen: sc.bundle, Scope: sc.stored, TTL: ttl,
		Claims: snapshot, Source: req.Source,
	})
	if err != nil {
		return issued{}, err
	}
	if err := s.record(ctx, tx, qs, req, row, v, id, sc, owner, names, snapshot, tok, ttl, sel.Contributions); err != nil {
		return issued{}, err
	}
	return issued{res: ExchangeResult{
		AccessToken: tok.Secret, IssuedTokenType: TokenTypeAccessToken, TokenType: "Bearer", ExpiresIn: int64(ttl / time.Second),
		Scope: sc.granted, CIIssuer: row.Name, Mappings: names,
	}}, nil
}

// description is the token's description, "CI exchange <issuer> job <job_id>", at most 1024 characters.
func description(issuer, jobID string) string {
	d := "CI exchange " + issuer
	if jobID != "" {
		d += " job " + jobID
	}
	if utf8.RuneCountInString(d) > 1024 {
		d = string([]rune(d)[:1024])
	}
	return d
}

// record writes the issuance record (R-CI-020) beside the token row and ci.exchange.succeeded, both in the
// transaction. The record's expiry is the token row's; its columns are the normalised identity (R-CI-031) and the claim
// groups the contributions ignored (R-CI-024, Q-CI-107).
func (s *ExchangeService) record(ctx context.Context, tx meta.Tx, qs exchangeQueries, req ExchangeRequest, row Issuer, v subject.Verified, id claims.Identity, sc scoped,
	owner Mapping, names []string, snapshot map[string]any, tok token.CITIssued, ttl time.Duration, cs []Contribution,
) error {
	claimsJSON, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	grants, err := json.Marshal(sc.bundle)
	if err != nil {
		return err
	}
	ignored, ignoredCount, err := ignoredRecord(cs)
	if err != nil {
		return err
	}
	if err := qs.CiExchangeInsertIssuance(ctx, q.CiExchangeInsertIssuanceParams{
		TokenID: tok.ID, IssuerID: row.ID, MappingIds: sc.bundle.MappingIDs, MappingNames: names,
		Jti: v.JTI, RepositoryID: id.RepositoryID, RepositoryPath: id.RepositoryPath, TenantID: id.TenantID,
		RunID: id.RunID, JobID: id.JobID, Ref: id.Ref, RefType: id.RefType, RefProtected: id.RefProtected,
		Event: id.Event, Environment: id.Environment, Sha: id.SHA, ActorID: id.ActorID,
		ActorLogin: id.ActorLogin, Workflow: id.Workflow, Claims: string(claimsJSON), Grants: string(grants), RequestedScope: req.Scope,
		GrantedScope: sc.granted, ExpiresUs: tok.ExpiresAt.UnixMicro(),
		ClientIp: req.Source.ClientAddr, UserAgent: boundedAgent(req.Source.UserAgent), ClaimGroupsIgnored: ignored,
	}); err != nil {
		return err
	}
	d := map[string]any{
		"tokenId": tok.ID, "issuer": row.Name, "mappings": sc.bundle.Mappings, "claims": snapshot, "grantedScope": sc.granted,
		"ttlSeconds": int64(ttl / time.Second),
	}
	derivedDetails(sc.bundle, ignoredCount, d)
	if b := req.Package; b != nil {
		// The package a trusted-publishing exchange bound its token to (formats/npm.md R-NPM-022), and the repository where the binding
		// names one (formats/vsx.md R-VSX-027).
		p := map[string]string{"format": b.Format, "name": b.Name}
		if b.Repository != "" {
			p["repository"] = b.Repository
		}
		d["package"] = p
	}
	if req.Scope != "" {
		d["requestedScope"] = req.Scope
	}
	if v.JTI != "" {
		d["jti"] = v.JTI
	}
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, auditSucceeded(req, owner, tok, b)); err != nil {
		return err
	}
	if p := req.Package; p != nil && p.Event != "" {
		ev, err := auditPackageExchange(req, owner, row.Name, tok)
		if err != nil {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, ev)
	}
	return nil
}

// auditPackageExchange is the format's event of a trusted-publishing exchange (formats/npm.md R-NPM-044): the actor and the subject
// of ci.exchange.succeeded, the package, the matched mapping and the CI issuer.
func auditPackageExchange(req ExchangeRequest, owner Mapping, issuer string, tok token.CITIssued) (audit.Event, error) {
	details, err := json.Marshal(map[string]string{"package": req.Package.Name, "mapping": owner.Ref, "issuer": issuer})
	if err != nil {
		return audit.Event{}, err
	}
	ev := auditSucceeded(req, owner, tok, details)
	ev.Type = req.Package.Event
	return ev, nil
}

// boundedAgent cuts a user agent to 1024 bytes on a rune boundary; the column is text, the header is the caller's.
func boundedAgent(ua string) string {
	if len(ua) <= 1024 {
		return ua
	}
	ua = ua[:1024]
	for !utf8.ValidString(ua) {
		ua = ua[:len(ua)-1]
	}
	return strings.TrimSpace(ua)
}

// auditSucceeded is ci.exchange.succeeded: the actor is the mapping that owns the token, the subject the token.
func auditSucceeded(req ExchangeRequest, owner Mapping, tok token.CITIssued, details []byte) audit.Event {
	return audit.Event{
		Type: audit.EventCIExchangeSucceeded, Outcome: audit.Success,
		Actor:   audit.Actor{Kind: string(principal.KindCI), ID: owner.PrincipalID, Name: owner.PrincipalName()},
		Source:  req.Source,
		Subject: audit.Subject{Kind: "token", ID: tok.ID, Name: tok.Hint}, Details: details,
	}
}
