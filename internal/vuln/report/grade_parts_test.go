package report

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// partsDB answers the statements of an image's grades: in the second repository every tag has a critical finding, and every other
// statement finds nothing. asked counts the tags of each VulnImageGradeCounts.
type partsDB struct {
	store.DB
	q.DBTX
	asked []int
}

func (d *partsDB) Read(_ context.Context, fn func(q.DBTX) error) error { return fn(d) }

func (d *partsDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	rows := &partsRows{}
	if strings.Contains(sql, "-- name: VulnImageGradeCounts ") {
		names, tags := args[len(args)-2].([]string), args[len(args)-1].([]string)
		d.asked = append(d.asked, len(tags))
		for i := range tags {
			rows.rows = append(rows.rows, []any{int64(12), names[i], tags[i], "critical", int64(1), int64(0)})
		}
	}
	return rows, nil
}

type partsRows struct {
	pgx.Rows
	rows [][]any
	at   int
}

func (r *partsRows) Next() bool { r.at++; return r.at <= len(r.rows) }
func (r *partsRows) Scan(dest ...any) error {
	for i, v := range r.rows[r.at-1] {
		reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(v))
	}
	return nil
}
func (*partsRows) Err() error { return nil }
func (*partsRows) Close()     {}

// partsImages answers one scanned manifest per tag asked and repository; asked counts the tags of each call.
type partsImages struct {
	ImageReader
	asked []int
}

func (i *partsImages) GradeScans(_ context.Context, repos []int64, pairs []store.NameVersion) ([]store.TagManifest, error) {
	i.asked = append(i.asked, len(pairs))
	at := time.Unix(1_800_000_000, 0)
	var out []store.TagManifest
	for _, r := range repos {
		for _, p := range pairs {
			out = append(out, store.TagManifest{Name: p.Name, Tag: p.Version, ImageManifest: store.ImageManifest{
				RepoID: r, State: store.ImageScanScanned, Detected: true, Kind: store.ImageKindImage, Packages: 1, ScannedAt: &at,
			}})
		}
	}
	return out, nil
}

// R-VULN-039, Q-VULN-94670: the grades of 2,500 tags are read in three rounds, none above gradePart, in the order of the holders and with
// the answer of one round; a tag that two repositories hold, whose rows fall into two rounds, has the worse grade. Unit, milliseconds, a
// database that counts.
func TestR_VULN_039_TheGradesOfAPackageAreReadInParts(t *testing.T) {
	sn := newSnapshot([]repository.Repository{
		{ID: "11", Name: qr("clean"), Class: repository.Local, Format: imageFormat}, {ID: "12", Name: qr("critical"), Class: repository.Local, Format: imageFormat},
	})
	var holders []store.Candidate
	for _, id := range []int64{11, 12} {
		for i := range 1250 {
			holders = append(holders, store.Candidate{RepoID: id, Package: "library/app", Version: fmt.Sprintf("1.%d", i)})
		}
	}
	type row struct {
		k holderKey
		g VersionGrade
	}
	grade := func(run func(*grading, func(holderKey, VersionGrade)) error) ([]row, *partsDB, *partsImages) {
		t.Helper()
		db, images := &partsDB{}, &partsImages{}
		s := &Service{st: store.NewAPI(db), images: images, now: time.Now}
		checked := covered{vuln.EvaluationEvaluated, vuln.CheckChecked}
		g := &grading{
			s: s, sc: Scope{snap: sn}, format: imageFormat, scanners: &presenceOnce{},
			evals: map[nameIn]covered{{11, "library/app", false}: checked, {12, "library/app", false}: checked},
		}
		var out []row
		if err := run(g, func(k holderKey, v VersionGrade) { out = append(out, row{k, v}) }); err != nil {
			t.Fatal(err)
		}
		return out, db, images
	}
	parts, db, images := grade(func(g *grading, fn func(holderKey, VersionGrade)) error { return g.each(t.Context(), holders, fn) })
	whole, _, _ := grade(func(g *grading, fn func(holderKey, VersionGrade)) error { return g.part(t.Context(), holders, fn) })
	// The last part holds 500 tags, the first 1,000 and the middle one 250 of the first repository and 750 of the second, no tag twice.
	if want := []int{1000, 1000, 500}; !reflect.DeepEqual(db.asked, want) || !reflect.DeepEqual(images.asked, want) {
		t.Errorf("the counts asked for %v tags and the scans for %v, want %v", db.asked, images.asked, want)
	}
	if len(parts) != len(holders) || !reflect.DeepEqual(parts, whole) {
		t.Errorf("%d grades in parts differ from the %d of one round", len(parts), len(whole))
	}
	for i, r := range parts {
		if r.k.repo != holders[i].RepoID || r.k.Version != holders[i].Version {
			t.Fatalf("grade %d is of %+v, want the holders' order", i, r.k)
		}
	}
	// 1.5 stands in the first repository in the first part and in the second one in the middle part.
	if g := worst(parts[5].g, parts[1255].g); parts[5].g.Grade != GradeS || g.Grade != GradeD || g.Repository != "it/critical" {
		t.Errorf("the tag of two repositories: %s in the first, %s of %s together, want S and D of it/critical", parts[5].g.Grade, g.Grade, g.Repository)
	}
}
