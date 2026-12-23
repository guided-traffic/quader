package proxy

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// acceptingAdapter accepts every response; nothing else of the format is asked before the body.
type acceptingAdapter struct{ Adapter }

func (acceptingAdapter) AcceptResponse(string, *http.Response) error { return nil }

// spoolOptions records the options the engine spools a fill with.
type spoolOptions struct {
	ItemStore
	got items.IngestOptions
}

func (s *spoolOptions) Spool(_ context.Context, _ io.Reader, o items.IngestOptions) (*items.Spooled, error) {
	s.got = o
	return nil, nil
}

func fillSpool(t *testing.T, budget int64) *blob.Spool {
	t.Helper()
	sp, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: config.ByteSize(budget), MemoryThreshold: 1 << 10, WarnPercent: 90},
		blob.WithBudgetSetting("packages.spool.sizeLimit"), blob.WithFreeBytes(func(string) (uint64, error) { return 1 << 50, nil }))
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

// TestR_STOR_114_AFillIsBoundedByItsRemotesLimitAndTheSpool: the engine admits an artifact by the remote's limit and the replica's
// spool, never by storage.upload.max_size; one the spool can never hold is refused before its first byte, and one of unknown length
// as it crosses the budget, both with 502 upstream_item_too_large that names the size, the budget and the chart's value. Sizes are
// declared lengths; the one body is 72 KiB.
func TestR_STOR_114_AFillIsBoundedByItsRemotesLimitAndTheSpool(t *testing.T) {
	const fifty = 50_000_000_000
	rem := testRemote()
	lim := int64(fifty)
	rem.Settings.Limits.MaxArtifactBytes = &lim
	fetcherOn := func(sp *blob.Spool, it ItemStore) *fetcher {
		return &fetcher{target: &url.URL{Scheme: "https", Host: "registry.example.com", Path: "/x"}, e: &Engine{o: Options{Config: hsProxyConfig(t), Spool: sp, Items: it}}, rq: Request{Kind: Artifact, Remote: rem, Adapter: acceptingAdapter{}}}
	}
	admit := func(f *fetcher, length int64) error {
		res, ok := f.admitBody(context.Background(), &http.Response{StatusCode: http.StatusOK, ContentLength: length, Header: http.Header{}})
		if ok {
			return nil
		}
		return res.err
	}

	t.Run("an artifact within the remote's limit and the spool is admitted, larger than upload.max_size", func(t *testing.T) {
		f := fetcherOn(fillSpool(t, 64<<30), nil)
		if err := admit(f, 13_000_000_000); err != nil {
			t.Fatalf("13 GB on a remote's limit of 50 GB and a spool of 64 GiB: %v", err)
		}
		if err := admit(f, fifty); err != nil {
			t.Fatalf("50 GB on a remote's limit of 50 GB: %v", err)
		}
	})
	t.Run("an artifact above the remote's limit answers the limit's refusal", func(t *testing.T) {
		err := admit(fetcherOn(fillSpool(t, 64<<30), nil), fifty+1)
		ee, ok := errs.As(err)
		if !ok || ee.Code != errs.CodeUpstreamItemTooLarge || !strings.Contains(ee.Detail, "limit of web/npm-remote") {
			t.Fatalf("one byte above the remote's limit: %v", err)
		}
	})
	t.Run("an artifact the spool can never hold is refused before its first byte, naming the spool", func(t *testing.T) {
		err := admit(fetcherOn(fillSpool(t, 18<<30), nil), fifty)
		ee, ok := errs.As(err)
		if !ok || ee.Code != errs.CodeUpstreamItemTooLarge || ee.Status() != http.StatusBadGateway || ee.RetryAfter != 0 {
			t.Fatalf("50 GB on a spool of 18 GiB: %v", err)
		}
		for _, want := range []string{"50000000000 bytes", "19327352832 bytes", "packages.spool.sizeLimit", "spool.headroom"} {
			if !strings.Contains(ee.Detail, want) {
				t.Errorf("the refusal %q does not name %q", ee.Detail, want)
			}
		}
	})
	t.Run("a fill of unknown length the spool refuses as it crosses the budget answers 502, not 503", func(t *testing.T) {
		sp := fillSpool(t, 64<<10)
		_, err := sp.Ingest(context.Background(), bytes.NewReader(make([]byte, 72<<10)), blob.IngestOptions{ContentLength: -1})
		var idle atomic.Bool
		for _, bg := range []bool{false, true} {
			f := fetcherOn(sp, nil)
			if bg {
				f.rq.Priority = PriorityBackground
			}
			res := f.bodyFailure(context.Background(), err, &idle)
			ee, ok := errs.As(res.err)
			if !ok || ee.Code != errs.CodeUpstreamItemTooLarge || res.own != nil || !strings.Contains(ee.Detail, "of unknown length") {
				t.Fatalf("background %v: %+v", bg, res)
			}
		}
	})
	t.Run("the engine spools a fill as a fill", func(t *testing.T) {
		it := &spoolOptions{}
		if _, err := fetcherOn(nil, it).spool(context.Background(), bytes.NewReader(nil), 5); err != nil {
			t.Fatal(err)
		}
		if !it.got.Fill || it.got.ContentLength != 5 || it.got.MaxSize != 0 {
			t.Fatalf("spooled with %+v, want a fill of the announced length bounded by the remote's limit only (the body reader)", it.got)
		}
	})
	t.Run("a replica without its spool wired checks nothing before the body", func(t *testing.T) {
		if err := admit(fetcherOn(nil, nil), fifty); err != nil {
			t.Fatal(err)
		}
	})
}
