package proxy

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// TestR_REPO_040_TheSmallestLimitOfADocumentAppliesAndIsNamed: a document is bounded by the smallest of the repository's, the
// installation's and the format's limit, an artifact by the repository's, else the installation's; the refusal names the limit that
// applied, its value and who raises it, and a document's carries the mark the screens word. Microseconds, no body.
func TestR_REPO_040_TheSmallestLimitOfADocumentAppliesAndIsNamed(t *testing.T) {
	const kib = int64(1 << 10)
	conf := hsProxyConfig(t)
	conf.MaxMetadataBytes, conf.MaxArtifactBytes = config.ByteSize(100*kib), config.ByteSize(100*kib)
	for name, c := range map[string]struct {
		kind         Kind
		repo, format int64 // 0 is none
		limit        int64
		key          string // of the bound's mark, "" for none
		says         []string
	}{
		"the installation's alone":             {kind: Metadata, limit: 100 * kib, key: "installation_document_bytes", says: []string{"102400 bytes", "proxy.max_metadata_bytes", "an operator raises"}},
		"the repository's below it":            {kind: Metadata, repo: 10 * kib, format: 50 * kib, limit: 10 * kib, key: "repository_document_bytes", says: []string{"10240 bytes", "limits.maxMetadataBytes", "a Maintainer or Owner"}},
		"the repository's above it":            {kind: Metadata, repo: 500 * kib, limit: 100 * kib, key: "installation_document_bytes", says: []string{"proxy.max_metadata_bytes"}},
		"the repository's at it":               {kind: Metadata, repo: 100 * kib, limit: 100 * kib, key: "installation_document_bytes", says: []string{"proxy.max_metadata_bytes"}},
		"the format's below both":              {kind: Metadata, repo: 500 * kib, format: 5 * kib, limit: 5 * kib, key: "upstream_document_bytes", says: []string{"5120 bytes", "no setting raises"}},
		"the format's above both":              {kind: Metadata, repo: 10 * kib, format: 500 * kib, limit: 10 * kib, key: "repository_document_bytes", says: []string{"limits.maxMetadataBytes"}},
		"an artifact: the installation's":      {kind: Artifact, format: 5 * kib, limit: 100 * kib, says: []string{"102400 bytes", "proxy.max_artifact_bytes", "limits.maxArtifactBytes overrides"}},
		"an artifact: the repository's, above": {kind: Artifact, repo: 500 * kib, format: 5 * kib, limit: 500 * kib, says: []string{"512000 bytes", "limits.maxArtifactBytes", "a Maintainer or Owner"}},
	} {
		t.Run(name, func(t *testing.T) {
			rem := testRemote()
			if c.repo > 0 {
				rem.Settings.Limits.MaxMetadataBytes, rem.Settings.Limits.MaxArtifactBytes = &c.repo, &c.repo
			}
			f := &fetcher{
				e: &Engine{o: Options{Config: conf}}, target: &url.URL{Scheme: "https", Host: "r.example.com", Path: "/doc"},
				rq: Request{Kind: c.kind, Remote: rem, MaxBytes: c.format, Adapter: acceptingAdapter{}},
			}
			if got := f.limit(); got != c.limit {
				t.Fatalf("the limit is %d, want %d", got, c.limit)
			}
			// The answer announced its length, and one that crossed the limit while it was read.
			res, ok := f.admitBody(context.Background(), &http.Response{StatusCode: http.StatusOK, ContentLength: c.limit + 7, Header: http.Header{}})
			if ok {
				t.Fatal("an item above the limit is admitted")
			}
			for value, err := range map[int64]error{c.limit + 7: res.err, c.limit + 1: f.tooLarge(-1)} {
				ee, ok := errs.As(err)
				if !ok || ee.Code != errs.CodeUpstreamItemTooLarge || !strings.Contains(ee.Detail, "limit of web/npm-remote: ") {
					t.Fatalf("the refusal: %v", err)
				}
				for _, s := range c.says {
					if !strings.Contains(ee.Detail, s) {
						t.Errorf("the refusal %q does not say %q", ee.Detail, s)
					}
				}
				failure := Describe(context.Background(), err)
				if failure.Class != remotecuration.ClassBound || failure.Step != remotecuration.StepBody || failure.Address != "https://r.example.com/doc" {
					t.Errorf("the failure: %+v", failure)
				}
				if c.key == "" {
					if failure.Bound != nil {
						t.Errorf("an artifact's refusal carries the bound %+v", failure.Bound)
					}
					continue
				}
				if b := failure.Bound; b == nil || b.Key != c.key || b.Limit != c.limit || b.Value != value {
					t.Errorf("the bound: %+v, want %s %d of %d", b, c.key, value, c.limit)
				}
			}
		})
	}
}
