package files

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_AUTHZ_029_ATrashRequestRecordsTheRefusalItGives: a restore and a permanent removal that answer 403 record it once, with the action
// that was refused on the first file it was refused on, however many files and units were refused; an entry left out because its repository
// is hidden is recorded as no write, only as the one refused read, and an act that is allowed records nothing. A job that decides again
// records its own refusal. Unit tier, 52 rows, microseconds.
func TestR_AUTHZ_029_ATrashRequestRecordsTheRefusalItGives(t *testing.T) {
	own := []int64{firstOwn + 1, firstOwn + 2}
	for name, tc := range map[string]struct {
		r       rights
		ids     []int64
		restore []string
		removal []string
		kinds   [2]errs.Kind // of the restore's and the removal's answer
	}{
		"deploy without delete": {
			r: rights{denied: []string{"delete open", "manage open"}}, ids: own,
			restore: []string{"delete open own/01"}, removal: []string{"delete open own/01"}, kinds: [2]errs.Kind{errs.Forbidden, errs.Forbidden},
		},
		"manage alone": {
			r: rights{denied: []string{"deploy open", "delete open"}}, ids: own,
			restore: []string{"deploy open own/01"}, kinds: [2]errs.Kind{errs.Forbidden, 0},
		},
		"a reader": {
			r: rights{denied: []string{"deploy open", "delete open", "manage open"}}, ids: own,
			restore: []string{"deploy open own/01"}, removal: []string{"delete open own/01"}, kinds: [2]errs.Kind{errs.Forbidden, errs.Forbidden},
		},
		"one entry of two refused": {
			r: rights{denied: []string{"delete open own/02", "manage open"}}, ids: own,
			restore: []string{"delete open own/02"}, removal: []string{"delete open own/02"}, kinds: [2]errs.Kind{errs.Forbidden, errs.Forbidden},
		},
		"a hidden repository": {
			r: rights{hidden: "held"}, ids: []int64{60, 61},
			restore: []string{"read held"}, removal: []string{"read held"}, kinds: [2]errs.Kind{errs.NotFound, errs.NotFound},
		},
		"no credential": {
			r: rights{nobody: true}, ids: []int64{60, 61},
			restore: []string{"read held"}, removal: []string{"read held"}, kinds: [2]errs.Kind{errs.Unauthenticated, errs.Unauthenticated},
		},
		"an act that is allowed": {ids: own},
	} {
		t.Run(name, func(t *testing.T) {
			sel := items.TrashSelection{IDs: tc.ids}
			for i, act := range []func(*Service, Caller) error{
				func(s *Service, c Caller) error {
					_, err := s.RestoreTrash(t.Context(), c, TrashRestoreRequest{Selection: sel})
					return err
				},
				func(s *Service, c Caller) error { _, err := s.PurgeTrash(t.Context(), c, sel); return err },
			} {
				svc, _ := trashed(t, 100)
				r := tc.r
				err := act(svc, askerOf(anna, &r))
				want := [][]string{tc.restore, tc.removal}[i]
				if errs.KindOf(err) != tc.kinds[i] || !slices.Equal(r.records(), want) {
					t.Errorf("act %d: %v, recorded %q, want %q", i, err, r.records(), want)
				}
				if tc.kinds[i] != errs.Forbidden && err != nil && strings.Contains(err.Error(), "held") {
					t.Errorf("act %d names the repository: %v", i, err)
				}
			}
		})
	}

	// Several files of one unit are one refusal, on the first file it was refused on.
	svc, st := trashed(t, 100)
	st.units = []items.TrashUnit{{Key: "u", Repo: items.RepoRef{ID: 2, Name: qr("open"), Class: "local"}, Operation: "op", Files: []items.TrashFile{{ID: 1, Path: "a/1"}, {ID: 2, Path: "b/1"}, {ID: 3, Path: "b/2"}}}}
	r := &rights{denied: []string{"delete open b/", "manage open"}}
	if _, err := svc.RestoreTrash(t.Context(), askerOf(anna, r), TrashRestoreRequest{Selection: items.TrashSelection{Operation: "op"}}); errs.KindOf(err) != errs.Forbidden || !slices.Equal(r.records(), []string{"delete open b/1"}) {
		t.Errorf("three files, two refused: %v, recorded %q", err, r.records())
	}

	svc, _ = trashed(t, 100)
	job := &rights{access: &access{}, denied: []string{"delete open", "manage open"}}
	begin := func(context.Context, authz.Subject, ...qname.Repo) (Access, error) { return job, nil }
	_, err := svc.runRestoreJob(t.Context(), "job", &progressed{}, TrashJobArgs{Request: TrashRestoreRequest{Selection: items.TrashSelection{IDs: own}}}, anna, begin, &standings{})
	if errs.KindOf(err) != errs.Forbidden || !slices.Equal(job.records(), []string{"delete open own/01"}) {
		t.Errorf("the job: %v, recorded %q", err, job.records())
	}
}
