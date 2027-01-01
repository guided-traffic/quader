package files

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// versionsStore is a store whose source holds versions of one file each, "<package>/<version>", and whose copies run one unit a batch.
type versionsStore struct {
	sourceStore
	versions []string
}

func (s *versionsStore) PlanCopy(context.Context, items.PlanSpec) (items.CopyPlan, error) {
	p := items.CopyPlan{Items: len(s.versions)}
	for _, v := range s.versions {
		pkg, version, _ := strings.Cut(v, "/")
		it := s.byPath[v]
		p.Units = append(p.Units, items.CopyUnit{
			Key: v, Version: &items.CopyVersion{Package: pkg, Version: version, TargetPackage: pkg, TargetVersion: version},
			Files: []items.CopyFile{{ID: it.ID, Source: v, Target: v, SHA256: it.Digest[:], Size: it.Size}},
		})
	}
	return p, nil
}

func (*versionsStore) BatchSize() int { return 1 }

// TestR_STOR_019_ACopyJobKeepsARefusedNameRefused: an attempt of the job asks the shadowing check once for a name it refuses, whose
// versions are in three batches, and refuses the later ones with the first answer (Q-STOR-8300); a name that passes is asked per batch.
// Unit tier, five rows in memory, milliseconds.
func TestR_STOR_019_ACopyJobKeepsARefusedNameRefused(t *testing.T) {
	seam := &shadowSeam{asked: map[string]int{}}
	st := &versionsStore{versions: []string{"lodash/1", "lodash/2", "vue/1", "lodash/3", "vue/2"}}
	claims := func(r *repository.Repository) { r.Format = "claims" }
	svc, _ := heldSource(t, items.Item{ID: 1}, claims, claims, false, func(o *Options) { o.Items, o.Formats = st, seam })
	st.byPath = map[string]items.Item{}
	for i, v := range st.versions {
		st.byPath[v] = items.Item{
			ID: int64(i + 1), Path: v, Kind: items.KindFile, Size: 1, Malware: malware.Verdict{Known: true, State: malware.StateClean},
		}
	}
	begin := func(context.Context, authz.Subject, ...qname.Repo) (Access, error) {
		return &rights{access: &access{}}, nil
	}
	var p progressed
	a := CopyJobArgs{Request: CopyRequest{Source: qr("held"), SourcePath: "x", Target: qr("open")}, SourceID: 1, TargetID: 2}
	res, err := svc.runCopyJob(t.Context(), &p, a, anna, begin, &standings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"lodash/1", "vue/1", "vue/2"}; !slices.Equal(seam.paths, want) {
		t.Errorf("the check was handed %q, want %q: a refused name is asked about once, a passed one per batch", seam.paths, want)
	}
	if len(st.ran) != 2 || st.ran[0].Key != "vue/1" || st.ran[1].Key != "vue/2" {
		t.Errorf("ran %+v, want the versions of vue alone", st.ran)
	}
	if len(res.Messages) != 3 || len(res.Versions) != 3 {
		t.Fatalf("the refusals: %+v of %+v", res.Messages, res.Versions)
	}
	for _, m := range res.Messages {
		if m.Code != errs.CodeShadowsRemotePackage || m.Text != res.Messages[0].Text {
			t.Errorf("%s was refused with %q %q, want the first answer", m.Path, m.Code, m.Text)
		}
	}
	if p.done != 5 || p.total != 5 {
		t.Errorf("the attempt ended at %d of %d files, want 5 of 5", p.done, p.total)
	}
}
