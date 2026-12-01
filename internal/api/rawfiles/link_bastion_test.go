package rawfiles

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/downloadlinks"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
)

// decidingObserver records what the marking stage learns of a request: the route and whether a decision allowed it.
type decidingObserver struct {
	matched []bastionmain.RouteMatch
	decided []bastionmain.RouteDecision
}

func (o *decidingObserver) Matched(_ http.ResponseWriter, _ *http.Request, m bastionmain.RouteMatch) (bool, error) {
	o.matched = append(o.matched, m)
	return false, nil
}

func (o *decidingObserver) Decided(_ *http.Request, d bastionmain.RouteDecision) {
	o.decided = append(o.decided, d)
}

// TestR_BAS_139_TheLinkRouteTellsTheMarkingItsFile: a Bastion's forward of a link tells the marking stage the link's repository and a
// download once the link subject's read was allowed, so the answer is marked artifact with the repository, counted, and, for a forward
// that offered, handed over (R-STOR-095): the file's 200 without its bytes and the value noted, which the marking makes the class
// handover. A link that opens nothing tells the observer nothing.
func TestR_BAS_139_TheLinkRouteTellsTheMarkingItsFile(t *testing.T) {
	const bastionID = "0192f1c4-0000-7000-8000-0000000000b1"
	m := blobtest.New()
	p := "quader"
	conns, err := blob.NewConnections(blob.NewConnection(
		config.StorageConnection{ID: "default", Bucket: "blobs", Prefix: &p, Endpoint: "https://" + blobtest.PresignHost, ForcePathStyle: true},
		blob.NewGuard(m, config.StorageS3Breaker{FailureThreshold: 1, OpenDuration: time.Minute})))
	if err != nil {
		t.Fatal(err)
	}
	dl := downloadlinks.New(downloadlinks.Options{Connections: conns, Rule: downloadlinks.HostRuleOf([]string{"quader.example.com"}), Handovers: switchOn(bastionID), Replica: "r1"})
	set := downloadlinks.Defaults()
	set.MinSize = 0
	dl.SetSettings(set)
	dl.RunLinkChecks(context.Background())
	body := []byte("abc")
	var sum blob.Digest
	sum[0] = 9
	key := blob.Key("quader", sum)
	m.Set(key, body, time.Now())
	file := items.Item{
		ID: 42, RepoID: 5, Repository: qr("generic-local"), Path: linkPath, Kind: items.KindFile, Size: 3, Digest: sum, SHA512: make([]byte, 64),
		ContentStatus: blob.StatusOK, ModifiedAt: time.Now(),
		Copies: []blob.Copy{{Connection: "default", ObjectKey: key, StoredSize: 3, State: blob.CopyPresent}}, CopiesRead: true,
	}
	serve := func(t *testing.T, p httpserver.Principal, offered bool) (*httptest.ResponseRecorder, *decidingObserver, *bastionmain.Absence) {
		t.Helper()
		st := &counted{tree: tree{store: store{body: body}, at: map[string]items.Item{linkPath: file}}}
		svc, err := files.New(files.Options{Items: st, Repos: repos{}})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, LinkPrefix+linkSecret+"/installer-2.4.1.msi", nil)
		rec := bastionmain.Recognition{Bastion: "dmz", BastionID: bastionID, Interface: iface.InterfaceVersion}
		if offered {
			rec.Offer, rec.Offered = iface.HandoverOffer{MaxSize: 1 << 20}, true
		}
		o := &decidingObserver{}
		ctx := bastionmain.WithObserver(bastionmain.WithRecognition(r.Context(), rec), o)
		ctx, a := bastionmain.WithAbsence(ctx)
		ctx = httpserver.WithPrincipal(limits.WithCharge(ctx, &limits.Charge{}), p)
		w := httptest.NewRecorder()
		New(Options{Service: svc, Decider: linkDecider{}, Links: dl}).ServeHTTP(w, r.WithContext(ctx))
		return w, o, a
	}
	t.Run("a forward without the offer: a download of the link's repository, counted", func(t *testing.T) {
		w, o, a := serve(t, linkPrincipal("", 42, linkPath), false)
		if w.Code != http.StatusOK || w.Body.String() != "abc" {
			t.Fatalf("%d %q", w.Code, w.Body)
		}
		if len(o.matched) != 1 || o.matched[0].Kind != bastionmain.KindDownload || o.matched[0].Repo != qr("generic-local") || o.matched[0].Action != authz.Read {
			t.Fatalf("matched %+v", o.matched)
		}
		if len(o.decided) != 1 || o.decided[0].Subject.Link == nil || !a.Counted() || a.Handover() != "" {
			t.Fatalf("decided %+v, counted %v, handover %q", o.decided, a.Counted(), a.Handover())
		}
	})
	t.Run("a forward that offered: the file's 200 without its bytes and the handover noted", func(t *testing.T) {
		w, _, a := serve(t, linkPrincipal("", 42, linkPath), true)
		if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%d, %d bytes, %v", w.Code, w.Body.Len(), w.Header())
		}
		v, err := iface.DecodeHandover(a.Handover())
		if err != nil || v.SHA256 != sum.Hex() {
			t.Fatalf("the handover %+v: %v", v, err)
		}
	})
	t.Run("a link that opens nothing tells the observer nothing", func(t *testing.T) {
		w, o, a := serve(t, linkPrincipal("unknown", 0, ""), true)
		if w.Code != http.StatusNotFound || len(o.matched) != 0 || len(o.decided) != 0 || a.Handover() != "" {
			t.Fatalf("%d, matched %v, decided %v", w.Code, o.matched, o.decided)
		}
	})
}
