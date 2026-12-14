package bastionmain

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_021_OnlyARecognizedGetAsksForASource: the ask for a route's source (Q-BAS-570) is the Recognition's on a recognized GET
// with a value of the interface's one spelling, and nothing anywhere else: on a HEAD, with another spelling, on an interface route or on
// an ordinary request it is none; no stage behind the recognition sees the header. Headers only.
func TestR_BAS_021_OnlyARecognizedGetAsksForASource(t *testing.T) {
	bst := []string{iface.HeaderAuthorization, "Bearer " + tokValid, iface.HeaderInterface, version()}
	const path = "/api/huggingface/web/hf-local/api/xet/read/acme/tiny/0123456789abcdef0123456789abcdef01234567/xorbs/" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/0"
	head := forwarded(path, append(bst, iface.HeaderSource, "max-size=2048")...)
	head.Method = http.MethodHead
	for name, c := range map[string]struct {
		r    *http.Request
		want int64
	}{
		"a recognized GET":         {forwarded(path, append(bst, iface.HeaderSource, "max-size=2048")...), 2048},
		"a recognized GET without": {forwarded(path, bst...), 0},
		"another spelling":         {forwarded(path, append(bst, iface.HeaderSource, "max-size= 2048")...), 0},
		"a leading zero":           {forwarded(path, append(bst, iface.HeaderSource, "max-size=02048")...), 0},
		"a recognized HEAD":        {head, 0},
		"an interface route":       {forwarded(iface.PathHandshake, "Authorization", "Bearer "+tokValid, iface.HeaderInterface, version(), iface.HeaderSource, "max-size=2048"), 0},
		"an ordinary request":      {forwarded(path, iface.HeaderSource, "max-size=2048"), 0},
	} {
		t.Run(name, func(t *testing.T) {
			w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, c.r)
			if seen == nil {
				t.Fatalf("not served: %d %s", w.Code, w.Body)
			}
			if got := SourceMaxBytes(seen.Context()); got != c.want {
				t.Errorf("SourceMaxBytes = %d, want %d", got, c.want)
			}
			if v := seen.Header.Values(iface.HeaderSource); len(v) != 0 {
				t.Errorf("a stage behind the recognition sees %s: %q", iface.HeaderSource, v)
			}
		})
	}
}

// TestR_BAS_059_ASourceIsNoDownload: the stored file a Bastion asked for as the source of a volatile route's answer is no download, as
// the GET for a HEAD of a document is none (Q-BAS-570): the reconstruction counted it. On a download route, on a document's route and
// before a route is known the ask takes nothing out of the count, so that a Bastion token takes no artifact out of it. Contexts only.
func TestR_BAS_059_ASourceIsNoDownload(t *testing.T) {
	asked := WithRecognition(context.Background(), Recognition{Bastion: "partners", Source: iface.SourceAsk{MaxSize: 1}, Sourced: true})
	plain := WithRecognition(context.Background(), Recognition{Bastion: "partners"})
	for _, c := range []struct {
		kind string
		want bool
	}{{"", false}, {KindDownload, false}, {KindMetadata, false}, {KindComputed, false}, {KindVolatile, true}} {
		ctx, a := WithAbsence(asked)
		if c.kind != "" {
			a.NoteRoute(c.kind)
		}
		if got := NoDownload(ctx); got != c.want {
			t.Errorf("route %q: NoDownload = %v, want %v", c.kind, got, c.want)
		}
		other, b := WithAbsence(plain)
		b.NoteRoute(c.kind)
		if NoDownload(other) {
			t.Errorf("route %q: NoDownload holds without the ask", c.kind)
		}
	}
	stated, a := WithAbsence(WithRecognition(context.Background(), Recognition{Bastion: "partners", ForHead: true}))
	a.NoteRoute(KindMetadata)
	if !NoDownload(stated) {
		t.Error("the GET for a HEAD of a document is a download")
	}
	if NoDownload(context.Background()) {
		t.Error("NoDownload holds on a request that is no Bastion's")
	}
}
