package formathost

import (
	"context"
	"encoding/hex"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_STOR_015_ADownloadIsCountedForACallerWhoMayDownload: a document served on a route that is no Download, and a download the format
// records itself there, count for a caller who may read the item as an artifact, and for a caller who reads metadata alone they count
// nothing: no statistics, no event, no counted note for a Bastion. The question keeps the package and the version of the read the
// request was allowed, writes no decision of its own, and a Download asks none (R-STOR-015, R-API-079, Q-AUTHZ-42960). Unit tier,
// milliseconds; an item of a few bytes in memory.
func TestR_STOR_015_ADownloadIsCountedForACallerWhoMayDownload(t *testing.T) {
	for _, kind := range []formats.RouteKind{formats.Download, formats.Metadata, formats.Computed, formats.Volatile} {
		for _, record := range []bool{false, true} {
			for _, metadataOnly := range []bool{false, true} {
				if metadataOnly && kind == formats.Download {
					continue // refused before anything is served
				}
				var note *bastionmain.Absence
				l := newLinkServe(t)
				l.format, l.route, l.row.Path, l.record = testformat.New(), formats.Route{Name: "probe.read", Kind: kind}, "left-pad", record
				l.decide = &fakeDecider{noArtifacts: metadataOnly}
				l.ctx = func(ctx context.Context) context.Context {
					ctx, note = bastionmain.WithAbsence(bastionmain.WithRecognition(ctx, bastionmain.Recognition{Bastion: "partners"}))
					return ctx
				}
				rec := l.serve()
				want := 1
				if metadataOnly {
					want = 0
				}
				if rec.Code != http.StatusOK || !record && rec.Body.Len() == 0 || len(l.items.served) != want || note.Counted() != (want == 1) {
					t.Errorf("%s route, recorded by the format %v, metadata alone %v: %d, counted %d times (noted %v), want %d",
						kind, record, metadataOnly, rec.Code, len(l.items.served), note.Counted(), want)
				}
				asked := l.decide.asked
				if kind == formats.Download && len(asked) != 0 || kind != formats.Download && (len(asked) != 1 || asked[0].Kind != authz.KindArtifact || asked[0].Path != "left-pad") {
					t.Errorf("%s route: the questions %+v", kind, asked)
				}
			}
		}
	}
}

// TestR_REPO_065_AProbeIsAskedAsTheReadOfItsFirstFile: the populate check of a probe on a metadata route, whose first file is content, is
// asked as an artifact, so a caller who reads metadata alone starts no background download (R-REPO-065, R-AUTHZ-008). Unit tier,
// milliseconds, no data.
func TestR_REPO_065_AProbeIsAskedAsTheReadOfItsFirstFile(t *testing.T) {
	repo, err := repository.Build(7, 1, qr("hub"), repository.Remote, "oci", []byte(`{"remote":{"url":"https://registry.example.org/","downloadOnProbe":true}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	digest := "sha256:" + hex.EncodeToString(make([]byte, 32))
	p := formats.Probe{Name: "acme/app", Version: "1.0", Files: []formats.Path{{Path: oci.ManifestPath("acme/app", digest)}}}
	for _, c := range []struct {
		d    authz.Decider
		out  string
		rows int
	}{{&populateDecider{}, ProbeStarted, 1}, {&metadataFill{}, ProbeNotAdmitted, 0}} {
		q := &queueFake{}
		h := &Host{o: Options{
			Decider: c.d, Downloads: q, Refusal: &refuser{}, Bindings: NewBindings(),
			Formats: func(string) (formats.Format, bool) { return oci.New(), true },
		}}
		rq := testRequest(formats.Metadata)
		rq.Repo = &repo
		if out, err := (&remote{h: h, e: emptyCache{}}).decide(t.Context(), rq, p, nil); err != nil || out != c.out || len(q.rows) != c.rows {
			t.Errorf("%T: the outcome %q (%v), %d rows; want %q and %d", c.d, out, err, len(q.rows), c.out, c.rows)
		}
	}
}

// metadataFill decides that the caller may fill what it reads as metadata alone.
type metadataFill struct{ populateDecider }

func (d *metadataFill) MayPopulateOn(ctx context.Context, idx *authz.Index, sub authz.Subject, c authz.Coordinate) authz.Decision {
	if c.Kind == authz.KindArtifact {
		return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonPopulate}
	}
	return d.populateDecider.MayPopulateOn(ctx, idx, sub, c)
}
