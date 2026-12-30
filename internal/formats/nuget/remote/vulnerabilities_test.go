package remote

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_ARCH_028_ANarrowedPageStaysWithinTheBytesOfADocument: an edit can write more than the list it narrows, so the page made is held to
// the bound the upstream's own page is, at the entry that passes it, whatever room the replica has. In process, a page of 100 bytes at
// most, microseconds.
func TestR_ARCH_028_ANarrowedPageStaysWithinTheBytesOfADocument(t *testing.T) {
	const max, offered = 100, 1000
	added := 0
	page, err := VulnPageNarrowed([]byte(`{"a":[{"versions":"(, )"}],"b":[]}`), max, NewMeter(context.Background()), func([]string) (map[string]VulnListEdit, error) {
		return map[string]VulnListEdit{"a": func(_ json.RawMessage, add func([]byte) error) (bool, error) {
			for range offered {
				if err := add([]byte(`"[1.0.0]"`)); err != nil {
					return false, err
				}
				added++
			}
			return true, nil
		}}, nil
	})
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamItemTooLarge || page != nil {
		t.Errorf("a page past its bound is %d bytes, %v; want the refusal of a document that is too large", len(page), err)
	}
	if added >= max/len(`"[1.0.0]"`) {
		t.Errorf("%d entries were taken into a page of %d bytes", added, max)
	}
	// What the refusal says of the bound a page is served with: its value, and that nobody can raise it.
	if e, _ := errs.As(narrowedTooLarge(128<<20, 128<<20+1)); !strings.HasSuffix(e.Detail, "than Quader's limit of documents held in memory (128 MiB), which no setting raises.") {
		t.Errorf("the refusal says %q", e.Detail)
	}
}
