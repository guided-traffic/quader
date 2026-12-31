package oci

import (
	"context"
	"crypto/sha256"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signing/statement"
)

// rowGraph is the twin whose exposure reads the graph of the rows the commits wrote, as the store reads it.
type rowGraph struct{ *twin }

func (g rowGraph) ExposureGraph(_ context.Context, repoID int64, name string, _ bool, _ int) (rows.Graph, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out rows.Graph
	for k, m := range g.manifests {
		if k.repo != repoID || k.name != name {
			continue
		}
		out.Manifests = append(out.Manifests, rows.GraphManifest{Digest: k.digest, Subject: m.Subject, Receipt: m.Receipt})
		for _, r := range g.refs[k] {
			out.Edges = append(out.Edges, rows.GraphEdge{From: k.digest, To: r.Target, Kind: r.Kind})
		}
	}
	for tag, d := range g.l().tags[name] {
		out.Tags = append(out.Tags, rows.GraphTag{Tag: tag, Digest: d})
	}
	return out, nil
}

// memberWriter writes the package rows of a member into the Host's one store.
type memberWriter struct {
	formats.PackageWriter
	host formats.RepoRef
}

func (w memberWriter) EnsureLocked(ctx context.Context, _ formats.RepoRef, name, display string) (formats.PackageRef, bool, error) {
	return w.PackageWriter.EnsureLocked(ctx, w.host, name, display)
}

// attestedImage is app:1.0 in the repository, an image with a publisher's referrer, and what Quader's receipt adds to it (attest).
type attestedImage struct {
	*fixture
	repo                  formats.RepoRef
	image                 [32]byte
	body                  []byte
	publishers            string // the publisher's referrer
	receipt, receiptLayer string // Quader's referrer and its bundle, once attest ran
}

// newAttestedImage is the image in the repository of the host, or in its member of the id 2 where the host is a virtual repository.
func newAttestedImage(t *testing.T, o formattest.HostOptions) *attestedImage {
	t.Helper()
	tw := newTwin()
	o.Data = rowGraph{tw}
	if o.Resolver == nil {
		o.Resolver = proceedResolver{}
	}
	f := New()
	a := &attestedImage{fixture: &fixture{t: t, f: f, h: formattest.NewHost(f, o), twin: tw}}
	tw.host, a.repo = a.h, a.h.Ref()
	for _, m := range o.Members {
		a.repo = formats.RepoRef{ID: m.NumericID(), Name: m.Name, Class: m.Class, Format: ID}
	}
	cfg := a.blob("app", []byte("{}"))
	a.body = imageManifestBytes(cfg)
	a.image = sha256.Sum256(a.body)
	c, _ := digestFromText(cfg)
	a.record(a.body, rows.Manifest{Digest: a.image}, c)
	signature := []byte(`{"signature":true}`)
	s, _ := digestFromText(sha(signature))
	a.publishers = digestText(s)
	a.record(signature, rows.Manifest{Digest: s, Subject: &a.image}, c)
	tw.putTag("app", "1.0", a.image)
	a.h.PutItem(TagPath("app", "1.0"), ctImage, a.body)
	return a
}

// record stores a manifest of app with its row and the blob it names.
func (a *attestedImage) record(body []byte, m rows.Manifest, blob [32]byte) {
	a.t.Helper()
	m.RepoID, m.Name, m.MediaType, m.Size = a.repo.ID, "app", ctImage, int64(len(body))
	a.h.PutItem(ManifestPath("app", digestText(m.Digest)), ctImage, body)
	in := rows.ManifestInput{Manifest: m, References: []rows.Reference{{Target: blob, Kind: rows.KindBlob}}}
	if err := a.twin.PutManifest(a.t.Context(), nil, in); err != nil {
		a.t.Fatal(err)
	}
}

// attest stores Quader's receipt of the image as the job signing does: the files of the referrer, and the manifest's commit through the hook.
func (a *attestedImage) attest() {
	a.t.Helper()
	if err := a.attested(); err != nil {
		a.t.Fatal(err)
	}
}

// attested is attest with the answer of the manifest's commit.
func (a *attestedImage) attested() error {
	a.t.Helper()
	files, sum, err := a.f.AttestationReferrer(formats.AttestationSubject{MediaType: ctImage},
		formats.AttestationItem{Path: ManifestPath("app", digestText(a.image)), Blob: a.image, Size: int64(len(a.body))},
		[]byte(`{"bundle":true}`), statement.PredicateType, time.Unix(1, 0))
	if err != nil {
		a.t.Fatal(err)
	}
	a.receipt = digestText(sum)
	for _, file := range files {
		item := a.h.PutItem(file.Path, file.MediaType, file.Body)
		if file.MediaType == mediaTypeBundle {
			a.receiptLayer = sha(file.Body)
		}
		if file.Payload == nil {
			continue
		}
		err := a.h.Write(a.t.Context(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return a.f.OnCommit(a.t.Context(), tx, formats.CommitEvent{
				Origin: formats.OriginUpload, Repo: a.repo, Item: item, Path: formats.Path{Path: file.Path}, Digests: formats.Digests{SHA256: sum[:]},
				Payload: file.Payload, Packages: memberWriter{w, a.h.Ref()}, Data: a.twin,
			})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// onCustomers makes the requests come through the endpoint customers with the rule that exposes app at 1.0.
func (a *attestedImage) onCustomers() {
	a.h.UseEndpoint(a.t, formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp"}, appAt1)
}

// wantReceipt asserts that Quader's receipt is served, or not, in every way a client reads it, and the publisher's referrer always: in the
// referrers list, by the digest of its manifest and of its bundle, with GET and HEAD, and as a stored file.
func (a *attestedImage) wantReceipt(served bool) {
	a.t.Helper()
	list := a.get("app/referrers/" + digestText(a.image))
	a.wantStatus(list, http.StatusOK, "")
	if got := strings.Contains(list.Body.String(), a.receipt); got != served || !strings.Contains(list.Body.String(), a.publishers) {
		a.t.Errorf("the referrers list holds Quader's referrer: %v, want %v, beside the publisher's: %s", got, served, list.Body)
	}
	code := map[bool]int{true: http.StatusOK, false: http.StatusNotFound}
	for path, want := range map[string]int{
		"app/manifests/" + a.publishers: http.StatusOK, "app/manifests/" + a.receipt: code[served], "app/blobs/" + a.receiptLayer: code[served],
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			if resp := a.request(method, path, nil, ""); resp.Code != want {
				a.t.Errorf("%s %s: %d, want %d: %s", method, path, resp.Code, want, resp.Body)
			}
		}
	}
	rq, err := a.h.NewRequest(a.t.Context(), http.MethodGet, "app/tags/list", nil)
	if err != nil {
		a.t.Fatal(err)
	}
	if members := rq.Repo.Members(); len(members) > 0 {
		if rq, err = rq.Member(&members[0]); err != nil {
			a.t.Fatal(err)
		}
	}
	if v := viewOf(rq); v.q.View != nil {
		hidden, err := a.f.Unexposed(a.t.Context(), a.h, v.q, []string{ManifestPath("app", a.publishers), ManifestPath("app", a.receipt), BlobPath("app", a.receiptLayer)})
		if err != nil || hidden[0] || hidden[1] == served || hidden[2] == served {
			a.t.Errorf("the stored files of the publisher's referrer, Quader's and its bundle are hidden: %v (%v), want Quader's %v", hidden, err, !served)
		}
	}
}

// TestR_EP_018_AVirtualRepositoryServesNoReceiptOfAMemberWithoutARule: Quader's receipt of an image a local member holds names the member in
// what it signs, so a virtual repository on an endpoint with rules serves it, in the referrers list, by digest and as a file, only where a
// rule of the endpoint is on the member too; a publisher's referrer is served in every case, and so is the receipt on an endpoint without
// rules (R-SIG-054). Unit, the kit's in-memory host, manifests of some hundred bytes; milliseconds.
func TestR_EP_018_AVirtualRepositoryServesNoReceiptOfAMemberWithoutARule(t *testing.T) {
	cat := catalog.NewRegistry()
	cat.Register(formats.CatalogEntry(New()))
	name := qname.Repo{Project: "it", Key: "docker-own"}
	member, err := repository.Build(2, 1, name, repository.Local, string(ID), []byte(`{}`), cat)
	if err != nil {
		t.Fatal(err)
	}
	member.ID, member.Lifecycle = strconv.Itoa(2), repository.Active
	for _, c := range []struct {
		name   string
		rules  bool
		ruled  []qname.Repo
		served bool
	}{
		{"a rule on the virtual repository alone", true, nil, false},
		{"a rule on the member too", true, []qname.Repo{name}, true},
		{"no rules", false, nil, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newAttestedImage(t, formattest.HostOptions{
				Class: formats.Virtual, RepoKey: "docker-all", Resolver: plannedMembers{}, Members: []repository.Repository{member}, RuledMembers: c.ruled,
			})
			a.attest()
			if c.rules {
				a.onCustomers()
			}
			a.wantReceipt(c.served)
		})
	}
}

// TestR_OCI_057_AReceiptWrittenAfterANamesFirstReadIsExposed: the repository that holds the image serves its receipt on an endpoint with
// rules as soon as it is stored, also where the image was read there before: the commit of Quader's referrer raises the name's revision,
// under which what the endpoint exposes of the name is kept. Unit, the kit's in-memory host, manifests of some hundred bytes; milliseconds.
func TestR_OCI_057_AReceiptWrittenAfterANamesFirstReadIsExposed(t *testing.T) {
	a := newAttestedImage(t, formattest.HostOptions{Class: formats.Local})
	// The package row that a push of the image made.
	if err := a.h.Write(t.Context(), nil, func(_ formats.Tx, w formats.PackageWriter) error {
		_, _, err := w.EnsureLocked(t.Context(), a.repo, "app", "app")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a.onCustomers()
	a.wantStatus(a.get("app/manifests/"+digestText(a.image)), http.StatusOK, "")
	a.attest()
	a.wantReceipt(true)
}

// TestR_SIG_054_AReceiptWhoseRowIsWrittenAgainKeepsItsMark: RecordStored knows Quader's receipt by the bytes it stores and marks its row as
// the commit did, so what an endpoint exposes of it stays; a publisher's bundle with another predicate gets no mark, and neither does a
// receipt a remote repository caches, which its upstream wrote. Unit, two manifests of some hundred bytes; milliseconds.
func TestR_SIG_054_AReceiptWhoseRowIsWrittenAgainKeepsItsMark(t *testing.T) {
	a := newAttestedImage(t, formattest.HostOptions{Class: formats.Local})
	a.attest()
	again := func(class formats.Class, digest string) bool {
		t.Helper()
		repo := a.repo
		repo.Class = class
		d, _ := digestFromText(digest)
		k, body := mkey{a.repo.ID, "app", d}, a.get("app/manifests/"+digest).Body.Bytes()
		delete(a.twin.manifests, k)
		err := a.f.RecordStored(t.Context(), repo, ManifestPath("app", digest), a.twin,
			func(context.Context, string, int64) ([]byte, string, bool, error) { return body, ctImage, true, nil },
			func(ctx context.Context, fn func(formats.Tx, formats.PackageWriter) error) error {
				return a.h.Write(ctx, nil, fn)
			})
		if err != nil {
			t.Fatal(err)
		}
		m, ok := a.twin.manifests[k]
		if !ok {
			t.Fatalf("the row of %s was not written", digest)
		}
		return m.Receipt
	}
	if !again(formats.Local, a.receipt) {
		t.Error("the row of Quader's receipt lost its mark")
	}
	if again(formats.Remote, a.receipt) {
		t.Error("the row of a receipt a remote caches is marked as this installation's")
	}
	layer := a.blob("app", []byte(`{"bundle":"a publisher's"}`))
	body := []byte(`{"schemaVersion":2,"mediaType":"` + ctImage + `","artifactType":"` + mediaTypeBundle + `","config":{"mediaType":"` + mediaTypeEmpty + `","digest":"` + emptyConfigDigest +
		`","size":2},"layers":[{"mediaType":"` + mediaTypeBundle + `","digest":"` + layer + `","size":` + strconv.Itoa(sizeOf(layer, 0)) + `}],"subject":{"mediaType":"` + ctImage +
		`","digest":"` + digestText(a.image) + `","size":` + strconv.Itoa(len(a.body)) + `},"annotations":{"dev.sigstore.bundle.predicateType":"https://slsa.dev/provenance/v1"}}`)
	l, _ := digestFromText(layer)
	a.record(body, rows.Manifest{Digest: sha256.Sum256(body), Subject: &a.image}, l)
	if again(formats.Local, sha(body)) {
		t.Error("the row of a publisher's attestation is marked as Quader's")
	}
}

// TestR_SIG_054_NoReceiptIsStoredForAnImageThatIsGone: the image can be deleted or moved between the job's read of it and the commit of its
// receipt; the commit is refused then, so no referrer without its image and no package row of the name stay. Unit, bytes; milliseconds.
func TestR_SIG_054_NoReceiptIsStoredForAnImageThatIsGone(t *testing.T) {
	a := newAttestedImage(t, formattest.HostOptions{Class: formats.Local})
	a.twin.hideInTx = map[string]bool{ManifestPath("app", digestText(a.image)): true}
	if err := a.attested(); errs.KindOf(err) != errs.NotFound {
		t.Errorf("the commit of a receipt whose image is gone: %v, want it refused as not found", err)
	}
	d, _ := digestFromText(a.receipt)
	if _, ok := a.twin.manifests[mkey{a.repo.ID, "app", d}]; ok {
		t.Error("the receipt of an image that is gone is recorded")
	}
}

// TestR_OCI_057_TheReachLeavesAReceiptOut: a manifest marked as Quader's receipt is reached, and its bundle with it, only where the
// endpoint tells who holds the image; its empty config stays where a publisher's referrer names it too, the publisher's referrer always,
// and a receipt nothing tags or attaches is reached by neither road. Unit, a graph of three manifests; microseconds.
func TestR_OCI_057_TheReachLeavesAReceiptOut(t *testing.T) {
	image, publishers, receipt := digestN(1), digestN(2), digestN(3)
	config, bundle, signature := digestN(4), digestN(5), digestN(6)
	graph := func(tags ...rows.GraphTag) rows.Graph {
		return rows.Graph{
			Manifests: []rows.GraphManifest{{Digest: image}, {Digest: publishers, Subject: &image}, {Digest: receipt, Subject: &image, Receipt: true}},
			Edges: []rows.GraphEdge{
				{From: publishers, To: config, Kind: rows.KindBlob},
				{From: publishers, To: signature, Kind: rows.KindBlob},
				{From: receipt, To: config, Kind: rows.KindBlob},
				{From: receipt, To: bundle, Kind: rows.KindBlob},
			},
			Tags: append(tags, rows.GraphTag{Tag: "1.0", Digest: image}),
		}
	}
	attached := rows.GraphTag{Tag: strings.Replace(digestText(image), ":", "-", 1), Digest: receipt}
	for _, c := range []struct {
		name     string
		graph    rows.Graph
		receipts bool
	}{
		{"told", graph(), true}, {"not told", graph(), false}, {"not told, named by a tag", graph(attached), false},
	} {
		r := reachOf(c.graph, c.receipts, func(string) bool { return true })
		for _, d := range [][32]byte{image, publishers, config, signature} {
			if !r.has(d) {
				t.Errorf("%s: %x is not reached", c.name, d[:2])
			}
		}
		if r.has(receipt) != c.receipts || r.has(bundle) != c.receipts {
			t.Errorf("%s: the receipt is reached: %v, its bundle: %v", c.name, r.has(receipt), r.has(bundle))
		}
	}
}
