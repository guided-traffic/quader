package terraform

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// periodRemote is the remote engine inside its metadata period: a stored document is served without asking the upstream unless the caller
// wants a newer answer (MetadataSince), and an archive is fetched from the location its gate read; one that refused names fails
// as the engine fails a source's 401 (ReadRefusal).
type periodRemote struct {
	*storedRemote
	refused func(url string) bool
	fetched []string
}

func (p *periodRemote) Metadata(ctx context.Context, rq *formats.Request, path formats.Path, variant string) (*formats.RemoteDocument, error) {
	p.mu.Lock()
	b, ok := p.stored[path.Path]
	p.mu.Unlock()
	if !ok || rq.CacheView {
		return p.storedRemote.Metadata(ctx, rq, path, variant)
	}
	return &formats.RemoteDocument{Size: int64(len(b)), Bytes: func(context.Context) ([]byte, error) { return bytes.Clone(b), nil }}, nil
}

func (p *periodRemote) MetadataSince(ctx context.Context, rq *formats.Request, path formats.Path, variant string, _ time.Time) (*formats.RemoteDocument, error) {
	return p.storedRemote.Metadata(ctx, rq, path, variant)
}

func (p *periodRemote) Artifact(ctx context.Context, rq *formats.Request, path formats.Path, d formats.Digests, w http.ResponseWriter) error {
	if _, err := (remoteAdapter{}).BeforeArtifact(ctx, rq.Host, rq, path); err != nil {
		return err
	}
	src, err := moduleSourceOf(ctx, rq.Host, rq, moduleUpstreamPkg, moduleGitHub)
	if err != nil {
		return err
	}
	p.fetched = append(p.fetched, src.URL)
	if p.refused(src.URL) {
		return (remoteAdapter{}).ReadRefusal(path, http.StatusUnauthorized, nil).Err
	}
	return p.storedRemote.Artifact(ctx, rq, path, d, w)
}

// TestR_TF_017_ALocationThatRefusesTheFetchIsAskedForOnceMore: a stored location that answers 401 or 403 is asked of the upstream again
// inside the metadata period, and the archive is fetched from the new one; one the upstream still names, one whose credential the request
// read again, and an SSH address answer terraform_module_source_refused after one fetch, and a new location that refuses too is the last
// one tried (Q-TF-15410). Unit over the kit's fake upstream; microseconds, an archive of a few hundred bytes.
func TestR_TF_017_ALocationThatRefusesTheFetchIsAskedForOnceMore(t *testing.T) {
	const old, fresh = "https://cdn.example.com/a1/net.tar.gz", "https://cdn.example.com/b2/net.tar.gz"
	const sshOld, sshNew = "git::ssh://git@git.example.com/net.git?ref=v1", "git::ssh://git@git.example.com/new.git?ref=v1"
	always := func(string) bool { return true }
	location := LocationPath(moduleUpstreamPkg, moduleGitHub)
	for _, tc := range []struct {
		name, stored, now string
		refused           func(string) bool
		code              int
		// asks are the download answers asked of the upstream by the archive request, fetches the locations it fetched from.
		asks, fetches int
	}{
		{"a location that works", old, fresh, func(string) bool { return false }, http.StatusOK, 0, 1},
		{"a location that ended, and the upstream names another", old, fresh, func(u string) bool { return u == old }, http.StatusOK, 1, 2},
		{"a location the upstream still names", old, old, always, http.StatusBadGateway, 1, 1},
		{"another location that refuses too", old, fresh, always, http.StatusBadGateway, 1, 2},
		{"a location whose credential was read again", old + "?token=t1", old + "?token=t2", always, http.StatusBadGateway, 1, 1},
		{"an SSH address", sshOld, sshNew, always, http.StatusBadGateway, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			m := moduleUpstream()
			pr := &periodRemote{refused: tc.refused}
			h, sr := moduleRemoteStore(m, func(o *formattest.HostOptions) {
				pr.storedRemote = o.Remote.(*storedRemote)
				o.Remote = pr
			})
			sr.stored[location] = storedLocation(tc.stored)
			sr.stored[RefsPath(moduleUpstreamPkg, moduleGitHub)], _ = json.Marshal(refsDocument{Refs: []gitRef{{Name: "refs/tags/v1", OID: strings.Repeat("ab", 20)}}})
			m.Docs[location] = locationDoc(tc.now)
			m.Docs[UpstreamDiscoveryPath] = []byte(`{"modules.v1":"/v1/modules/"}`)
			m.Exchanges = func(context.Context, *formats.Request, formats.Exchange) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{"X-Terraform-Get": {tc.now}}, Body: http.NoBody}, nil
			}

			r, err := h.Serve(ctx, http.MethodGet, "v1/modules/"+moduleUpstreamPkg+"/"+moduleGitHub+"/archive.tar.gz", nil, false)
			if err != nil || r.Code != tc.code {
				t.Fatalf("the archive: %d %s %v, want %d", r.Code, r.Body, err, tc.code)
			}
			if tc.code != http.StatusOK && !strings.Contains(r.Body.String(), errs.CodeTerraformModuleSourceRefused) {
				t.Errorf("the refusal: %s, want %s", r.Body, errs.CodeTerraformModuleSourceRefused)
			}
			asks := 0
			for _, a := range m.Asked() {
				if a == "metadata "+location || strings.HasPrefix(a, "exchange ") {
					asks++
				}
			}
			if asks != tc.asks || len(pr.fetched) != tc.fetches {
				t.Errorf("asked for the location %d times and fetched from %v, want %d and %d fetches", asks, pr.fetched, tc.asks, tc.fetches)
			}
		})
	}
}

// TestR_TF_017_ADownloadWithoutAClientStartsFromTheUpstreamsLocation: a fill no client's archive request makes (the download queue, a
// mirror, a sync) reads a location older than a minute again before it fetches, and one that carries a credential is fetched with the
// credential the upstream gave for this fill, which the stored answer does not hold (Q-TF-108, Q-TF-15410). Unit over the kit's fake
// upstream; microseconds, no archive.
func TestR_TF_017_ADownloadWithoutAClientStartsFromTheUpstreamsLocation(t *testing.T) {
	const old, fresh = "https://cdn.example.com/a1/net.tar.gz", "https://cdn.example.com/b2/net.tar.gz"
	location := LocationPath(moduleUpstreamPkg, moduleGitHub)
	for _, tc := range []struct{ name, stored, now, want string }{
		{"a location the upstream has changed", old, fresh, fresh},
		{"a location with a credential", old + "?token=t1", fresh + "?token=t2", fresh + "?token=t2"},
		{"a location that carries a credential now", old, fresh + "?token=t2", fresh + "?token=t2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			m := moduleUpstream()
			pr := &periodRemote{}
			h, sr := moduleRemoteStore(m, func(o *formattest.HostOptions) {
				pr.storedRemote = o.Remote.(*storedRemote)
				o.Remote = pr
			})
			sr.stored[location] = storedLocation(tc.stored)
			m.Docs[location] = storedLocation(tc.now)
			m.Docs[UpstreamDiscoveryPath] = []byte(`{"modules.v1":"/v1/modules/"}`)
			m.Exchanges = func(context.Context, *formats.Request, formats.Exchange) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{"X-Terraform-Get": {tc.now}}, Body: http.NoBody}, nil
			}
			p := formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}
			rq, err := h.NewRequest(ctx, http.MethodGet, protocolV1+p.Path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := (remoteAdapter{}).BeforeArtifact(ctx, h, rq, p); err != nil {
				t.Fatalf("the gate: %v", err)
			}
			rc := fillContext(h)
			rc.Upstream = &url.URL{Scheme: "https", Host: "registry.upstream.test"}
			req, err := (remoteAdapter{}).UpstreamRequest(ctx, rc, p, "")
			if err != nil || req.URL.String() != tc.want {
				t.Fatalf("the request: %v %v, want %s", req, err, tc.want)
			}
			if strings.Contains(string(sr.stored[location]), "token") {
				t.Errorf("stored %s, want no credential", sr.stored[location])
			}
		})
	}
}

// TestR_TF_017_ADownloadWithoutRoomForItsLocationWaits: a fill no client's archive request makes whose location carries a credential does not
// start while the replica holds as many of them as it may; the refusal is Quader's own, which makes a background fill wait, and never a
// failure of the upstream (Q-TF-36010). Unit over the kit's fake upstream; microseconds, no archive.
func TestR_TF_017_ADownloadWithoutRoomForItsLocationWaits(t *testing.T) {
	ctx := context.Background()
	m := moduleUpstream()
	h, sr := moduleRemoteStore(m, func(o *formattest.HostOptions) { o.Data.(*memStore).noLocations = true })
	location := LocationPath(moduleUpstreamPkg, moduleGitHub)
	sr.stored[location] = storedLocation("https://cdn.example.com/net.tar.gz?token=t1")
	m.Docs[location] = sr.stored[location]
	m.Docs[UpstreamDiscoveryPath] = []byte(`{"modules.v1":"/v1/modules/"}`)
	m.Exchanges = func(context.Context, *formats.Request, formats.Exchange) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{"X-Terraform-Get": {"https://cdn.example.com/net.tar.gz?token=t2"}}, Body: http.NoBody}, nil
	}
	p := formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}
	rq, err := h.NewRequest(ctx, http.MethodGet, protocolV1+p.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = (remoteAdapter{}).BeforeArtifact(ctx, h, rq, p)
	if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable || e.Code != errs.CodeServerBusy || e.RetryAfter <= 0 {
		t.Errorf("the gate: %v, want %s with a time to retry after", err, errs.CodeServerBusy)
	}
}

// storedLocation is a stored download answer of the location as the fill writes it.
func storedLocation(loc string) []byte {
	stripped, had := stripLocationSecrets(loc)
	doc, _ := json.Marshal(locationDocument{Location: stripped, Credentials: had})
	return doc
}
