package bastionmain

import (
	"reflect"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// tightenedAnchor is the details TestR_SIG_039_TheEventOfATightenedAnchorSaysSo (internal/signatures/store) holds the writer to.
const tightenedAnchor = `{"after":{"title":"Build CA","enabled":true,"note":"","fingerprints":[{"kind":"sha256","value":"ab12","subject":"CN=Test CA","notAfter":"2031-06-01T12:00:00Z"}],"subjectAltNames":["build.example.com"]},"before":{"title":"Build CA","enabled":true,"note":"","fingerprints":[{"kind":"sha256","value":"ab12","subject":"CN=Test CA","notAfter":"2031-06-01T12:00:00Z"}]},"id":7,"narrows":true}`

// TestR_SIG_075_TheGatesNarrowingsAreContentEntries: a withdrawn release is the content of its repository (and the virtual ones above it);
// a removed anchor, a block, a new anchor or a change of one that narrows, the switch of project anchors either way and a refresh of the public trust roots that
// took something away, or whose details do not read, are the content of every repository whose gate is on when the feed is read; an
// anchor's event that says it does not narrow yields none; with no gated repository the entry is dropped
// (R-SIG-075, Q-SIG-94). Unit, milliseconds.
func TestR_SIG_075_TheGatesNarrowingsAreContentEntries(t *testing.T) {
	gated := []rawEntry{{kind: iface.FeedContent, gated: true}}
	if got := mapEvent(FeedEvent{Action: audit.EventSignatureReleaseWithdrawn, Repository: "web/files-internal"}, "default"); !reflect.DeepEqual(got,
		[]rawEntry{{kind: iface.FeedContent, repository: "web/files-internal"}}) {
		t.Errorf("a withdrawn release = %+v", got)
	}
	for _, c := range []struct {
		name    string
		action  string
		details string
		want    []rawEntry
	}{
		{"an anchor removed", audit.EventSignatureAnchorRemoved, `{}`, gated},
		{"a signer blocked", audit.EventSignatureSignerBlocked, `{}`, gated},
		{"an anchor's change that narrows", audit.EventSignatureAnchorUpdated, `{"id":7,"before":{"enabled":true},"after":{"enabled":true},"narrows":true}`, gated},
		{"an anchor that got a restriction", audit.EventSignatureAnchorUpdated, tightenedAnchor, gated},
		{"an anchor's change that does not narrow", audit.EventSignatureAnchorUpdated, `{"id":7,"before":{"enabled":true},"after":{"enabled":false},"narrows":false}`, nil},
		{"an anchor's change that does not say it", audit.EventSignatureAnchorUpdated, `{"id":7,"before":{"enabled":true},"after":{"enabled":true}}`, gated},
		{"an anchor's change that says null", audit.EventSignatureAnchorUpdated, `{"narrows":null}`, gated},
		{"an anchor's change that says it in another way", audit.EventSignatureAnchorUpdated, `{"narrows":"false"}`, gated},
		{"an anchor's change that does not read", audit.EventSignatureAnchorUpdated, `{"narrows":false`, gated},
		{"an anchor's change without details", audit.EventSignatureAnchorUpdated, ``, gated},
		{"a new anchor that narrows", audit.EventSignatureAnchorCreated, `{"id":7,"kind":"ca","narrows":true}`, gated},
		{"a new anchor that does not narrow", audit.EventSignatureAnchorCreated, `{"id":7,"kind":"ca","narrows":false}`, nil},
		{"a new anchor that does not say it", audit.EventSignatureAnchorCreated, `{"id":7,"kind":"ca"}`, gated},
		{"project anchors off", audit.EventSignatureSettingsChanged, `{"before":{"projectAnchors":true},"after":{"projectAnchors":false}}`, gated},
		{"project anchors on", audit.EventSignatureSettingsChanged, `{"before":{"projectAnchors":false},"after":{"projectAnchors":true}}`, gated},
		{"a refresh that took a log from the public root", audit.EventSignatureTrustRootUpdated, `{"source":"refreshed","tufVersion":13,"targets":["trusted_root.json"],"narrowed":["trusted_root.json"]}`, gated},
		{"a refresh that only added", audit.EventSignatureTrustRootUpdated, `{"source":"refreshed","tufVersion":13,"targets":["trusted_root.json"]}`, nil},
		{"a refresh whose narrowed is no list", audit.EventSignatureTrustRootUpdated, `{"narrowed":"trusted_root.json"}`, gated},
		{"an upgrade that took a key from npm's", audit.EventSignatureTrustRootUpdated, `{"source":"release","tufVersion":13,"targets":["trusted_root.json"],"narrowed":["registry.npmjs.org/keys.json"]}`, gated},
		{"a refresh without details", audit.EventSignatureTrustRootUpdated, ``, gated},
	} {
		if got := mapEvent(FeedEvent{Action: c.action, Details: []byte(c.details)}, "default"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s = %+v", c.name, got)
		}
	}
	at := time.Unix(1, 0).UTC()
	l := lookups{gated: []string{"web/files-internal", "web/files-all"}}
	want := []iface.FeedEntry{{ID: "e1", At: at, Kind: iface.FeedContent, Repositories: []string{"web/files-internal", "web/files-all"}}}
	if got := l.entries(FeedEvent{ID: "e1", At: at}, gated); !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %+v", got)
	}
	if got := (lookups{}).entries(FeedEvent{ID: "e2", At: at}, gated); len(got) != 0 {
		t.Errorf("no gated repository = %+v", got)
	}
}
