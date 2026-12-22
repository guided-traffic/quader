//go:build integration

package oci

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/layersweep"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_OCI_058_ATagsEarlierImageStandsWithItUntilTheRetentionRemovesIt: a tag pushed again records the manifest it named before, and
// the tag's version page lists it with its pusher, its size, its platform and the day the untagged retention keeps it until; a tag that
// returns to an image renews its record, and the image the tag names is not listed. The sweep, with a clock past the retention, removes
// the manifest and the record with it, and the page lists none. One replica, four pushes of two images of two blobs of bytes, two
// sweeps; about 2 s with the replica's start.
func TestR_OCI_058_ATagsEarlierImageStandsWithItUntilTheRetentionRemovesIt(t *testing.T) {
	p := newProto(t, protoOptions{replicas: 1})
	first, second := newImage("earlier-1"), newImage("earlier-2")
	// Moved, back, and moved again: the first image's record is renewed, and the second's, which the tag names now, is not listed.
	for _, img := range []image{first, second, first} {
		want(t, p.putManifestOf(img), http.StatusCreated, "")
	}
	pushed := time.Now()
	want(t, p.putManifestOf(second), http.StatusCreated, "")

	metadata := func() map[string]any {
		t.Helper()
		a := p.st.Do(p.reps[0], http.MethodGet, "/api/v1/packages/"+view.ID("oci", "history/app")+"/versions/1", p.admin, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the version: %d %s", a.Status, a.Body)
		}
		md, _ := a.JSON(t)["metadata"].(map[string]any)
		return md
	}
	md := metadata()
	earlier, _ := md["earlier"].([]any)
	if len(earlier) != 1 || md["earlierCount"] != float64(1) {
		t.Fatalf("the earlier images: %v (count %v), want the first push", md["earlier"], md["earlierCount"])
	}
	e, _ := earlier[0].(map[string]any)
	if e["digest"] != first.digest() || e["replacedBy"] != "mover" {
		t.Errorf("the earlier image: %v, want %s replaced by mover", e, first.digest())
	}
	if size, _ := e["size"].(float64); size <= 0 {
		t.Errorf("the earlier image's size: %v", e["size"])
	}
	if ps, _ := e["platforms"].([]any); len(ps) != 1 || ps[0] != "linux/amd64" {
		t.Errorf("the earlier image's platforms: %v", e["platforms"])
	}
	kept, err := time.Parse(time.RFC3339, asString(e["keptUntil"]))
	if err != nil || kept.Before(pushed.Add(89*24*time.Hour)) || kept.After(time.Now().Add(91*24*time.Hour)) {
		t.Errorf("kept until %v (%v), want about 90 days after the move", e["keptUntil"], err)
	}

	// The sweep marks the untagged manifest; a sweep past the retention removes it, and its record goes with its row.
	ctx := context.Background()
	db, err := postgres.Open(ctx, p.st.DatabaseConfig(), "oci-history", "web", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	store, err := ocidata.New(ocidata.Options{DB: db, Recorder: nopRecorder{}})
	if err != nil {
		t.Fatal(err)
	}
	sweep := func(now func() time.Time) ocidata.SweepResult {
		t.Helper()
		sw, err := ocidata.NewSweeper(ocidata.SweepOptions{
			Store: store, DB: db, Grace: 24 * time.Hour, Now: now,
			Items: func() layersweep.Remover { return p.reps[0].App.Items() },
			Retention: func(context.Context) (ocidata.UntaggedRetention, error) {
				return ocidata.UntaggedRetention{Days: 90}, nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		res, err := sw.Sweep(ctx, ocidata.SweepArgs{})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := sweep(time.Now); res.ManifestsMarked != 1 || res.ManifestsRemoved != 0 {
		t.Fatalf("the first sweep %+v: want the earlier image marked and kept", res)
	}
	if res := sweep(func() time.Time { return time.Now().Add(91 * 24 * time.Hour) }); res.ManifestsRemoved != 1 {
		t.Fatalf("the sweep past the retention %+v: want the earlier image removed", res)
	}
	if n := p.count(`SELECT count(*) FROM oci_tag_history h JOIN repositories r ON r.id = h.repo_id WHERE r.key = $1 AND h.digest = decode($2, 'hex')`,
		repoLocal, strings.TrimPrefix(first.digest(), "sha256:")); n != 0 {
		t.Errorf("%d records of the removed image left, want none", n)
	}
	md = metadata()
	if _, ok := md["earlier"]; ok || md["earlierCount"] != nil {
		t.Errorf("the page still lists earlier images: %v (count %v)", md["earlier"], md["earlierCount"])
	}
	if md["digest"] != second.digest() {
		t.Errorf("the tag names %v, want the second push", md["digest"])
	}
}

// putManifestOf pushes the image as history/app:1 in the local repository as the person who may move a tag.
func (p *proto) putManifestOf(img image) testenv.Answer {
	p.t.Helper()
	return p.pushImage(p.as("mover"), repoLocal, "history/app", "1", img)
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
