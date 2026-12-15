package repository

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// checkInTx is what a create and an update check in their transaction beyond the document itself: what the document names in other
// tables (checkReferences), the repositories npm.externalDependencies names (checkNPMExternal) and the installation's malware switch under a write that turns pass-through on (checkPassThroughSwitch).
// cur is the stored document of an update, nil on a create.
func (s *Service) checkInTx(ctx context.Context, qs *q.Queries, v *validation, project string, cur, d *Document) error {
	if err := checkReferences(ctx, qs, v, project, cur, d); err != nil {
		return err
	}
	if err := s.checkNPMExternal(ctx, qs, v, project, d); err != nil {
		return err
	}
	return s.checkPassThroughSwitch(ctx, qs, v, cur, d)
}

// checkPassThroughSwitch refuses a write that turns pass-through on (cache.storeArtifacts false, R-REPO-044) while the installation's
// malware switch lets only checked artifacts be downloaded (R-MAL-019, Q-REPO-598): an artifact that is passed through is never stored
// to be checked, so under the switch it would never be served. It reads the switch in the write's transaction. A write that keeps a
// stored pass-through is not refused: the switch may have been turned on after it, and the download fails closed then (Q-REPO-595).
func (s *Service) checkPassThroughSwitch(ctx context.Context, qs *q.Queries, v *validation, cur, d *Document) error {
	if !s.malwareEnabled || !turnsPassThroughOn(cur, d) {
		return nil
	}
	st, err := qs.MalwareSettings(ctx)
	if err != nil {
		return err
	}
	passThroughUnderSwitch(v, st.OnlyChecked)
	return nil
}

// turnsPassThroughOn reports whether a write sets cache.storeArtifacts false on a remote where it was not false: a create, or an update
// of a stored document that keeps copies. cur is nil on a create.
func turnsPassThroughOn(cur, d *Document) bool {
	return passesThrough(d) && (cur == nil || !passesThrough(cur))
}

// passesThrough reports whether a document is a remote with cache.storeArtifacts false.
func passesThrough(d *Document) bool {
	if d.Class != Remote {
		return false
	}
	s, err := parseStoredRemote(d.Remote)
	return err == nil && !s.Cache.StoreArtifacts
}

// passThroughUnderSwitch is the refusal under the installation's switch, in the words of the repository's own gate (Q-REPO-595).
func passThroughUnderSwitch(v *validation, onlyChecked bool) {
	if onlyChecked {
		v.add("/remote/cache/storeArtifacts", errs.CodeNotApplicable,
			"the installation lets only checked artifacts be downloaded, and an artifact that is passed through is never stored to be checked")
	}
}
