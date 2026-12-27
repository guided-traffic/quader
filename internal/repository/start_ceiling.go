package repository

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// startCeiling keeps the anonymous ceiling a remote starts with in step with its upstream (usage-and-limits.md R-LIM-015,
// Q-LIM-17251): a remote on the host of a preset that names one, and that sends no credential, holds it from its creation, or from the
// write that makes it such a remote; the write that gives it an account or another upstream takes the ceiling away. What a person has
// set, an empty ceiling included, is never changed. before is nil for a create.
func (s *Service) startCeiling(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, id int64, name qname.Repo, before *Document, after Document) error {
	wasDeclared, isDeclared, err := s.declaredAround(ctx, tx, c, name, before == nil)
	if err != nil {
		return err
	}
	from, err := s.startingCeiling(before, wasDeclared)
	if err != nil {
		return err
	}
	to, err := s.startingCeiling(&after, isDeclared)
	if err != nil || from == to {
		return err
	}
	var changed int64
	if from > 0 {
		if changed, err = qs.LiftStartedLimitCeiling(ctx, q.LiftStartedLimitCeilingParams{RepositoryID: id, UpstreamRequestsPerHour: from}); err != nil {
			return err
		}
	}
	if to > 0 {
		n, err := qs.StartLimitCeiling(ctx, q.StartLimitCeilingParams{RepositoryID: id, UpstreamRequestsPerHour: to})
		if err != nil {
			return err
		}
		changed += n
	}
	if changed == 0 {
		return nil
	}
	anonymous := func(n int64) map[string]any {
		return map[string]any{"anonymous": map[string]int64{"upstreamRequestsPerHour": n}}
	}
	raw, err := json.Marshal(map[string]any{"repository": name.String(), "before": anonymous(from), "after": anonymous(to)})
	if err != nil {
		return err
	}
	if err := s.rec.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventLimitsCeilingChanged, Actor: c.Actor, Outcome: audit.Success, Source: c.Source,
		Subject: audit.Subject{Kind: "repository", ID: strconv.FormatInt(id, 10), Name: name.String()}, Project: name.Project, Repository: name.String(), Details: raw,
	}); err != nil {
		return err
	}
	return s.notif.Notify(tx, cluster.AreaLimits, 1, map[string]string{"what": "ceiling"})
}

// startingCeiling is the ceiling a remote of the document starts with, 0 for none; declared says that the configuration holds an
// account for it, which the document does not show. A document without a remote section has no upstream, so none; a section that does
// not parse is an error.
func (s *Service) startingCeiling(d *Document, declared bool) (int64, error) {
	if d == nil || declared || len(d.Remote) == 0 {
		return 0, nil
	}
	e, ok := s.cat.Lookup(d.Format)
	if !ok {
		return 0, nil
	}
	rs, err := parseStoredRemote(d.Remote)
	if err != nil || rs.AuthMode != AuthNone {
		return 0, err
	}
	return int64(e.PresetAnonymousCeiling(rs.URL)), nil
}

// declaredAround reports whether the configuration declares the remote's account before and after the write (R-REPO-077). The write
// of quader migrate that applies a declaration, or its end, is the one that changes it.
func (s *Service) declaredAround(ctx context.Context, tx meta.Tx, c Caller, name qname.Repo, create bool) (before, after bool, err error) {
	if create || !wellknown.IsProject(name.Project) {
		return false, false, nil
	}
	if a := c.product.account; a != nil {
		after = a.AuthMode != AuthNone
		return !after, after, nil
	}
	_, declared, err := s.declaredAccount(ctx, tx, name.Key)
	return declared, declared, err
}
