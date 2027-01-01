package apk

import (
	"bytes"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_APK_015_R_APK_018_AnUnreadableEntryCostsOnlyItself: an upstream's index of three packages, one with a dependency apk does not
// write, is taken (Q-APK-8170): the fill has the rows of the other two and counts the third in the log, the connection test passes with
// two packages and says that one was left out and why, the remote serves the file as it came and answers 404 for the third package, and a virtual repository's merge lists the
// two in a file written anew, so that its key signs nothing Quader did not read. Quader's own index with such an entry is refused.
// Unit tier, three packages of about 600 bytes, indexes of under 1 KB.
func TestR_APK_015_R_APK_018_AnUnreadableEntryCostsOnlyItself(t *testing.T) {
	foo, bad, tool := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("libbad", "1.0-r0", "x86_64"), newRemotePkg("tool", "2.0-r0", "x86_64")
	bad.info.Depends = []version.Dependency{{Name: "a="}}
	trusted := keyMember(upstreamKey())
	repo := &repository.Repository{ID: "1", Name: qname.Repo{Project: "it", Key: "apk-remote"}}
	docs := map[string][]byte{
		remoteDir + "/" + IndexV2: indexV2("x86_64", upstreamKey(), foo, bad, tool),
		remoteDir + "/" + IndexV3: indexV3(upstreamKey(), foo, bad, tool),
	}
	virtual := virtualOverRemote(t, docs, func(m formats.RepoRef) formats.Resolver { return vresolver{member: m} })
	for path, doc := range docs {
		v3 := strings.HasSuffix(path, IndexV3)
		var log bytes.Buffer
		ctx := observability.ContextWithLogger(t.Context(), slog.New(slog.NewTextHandler(&log, nil)))
		p, err := remoteAdapter{f: New()}.PrepareFill(ctx, formats.RemoteContext{Repo: repo, Settings: trusted}, formats.Path{Path: path}, "", bytes.NewReader(doc), int64(len(doc)))
		if err != nil {
			t.Fatalf("the fill of %s: %v, want the entries that read", path, err)
		}
		fill, _ := p.Data.(*indexFill)
		var names []string
		for _, e := range fill.entries {
			names = append(names, e.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, []string{"libfoo", "tool"}) {
			t.Errorf("the rows of %s are of %q, want libfoo and tool", path, names)
		}
		if s := log.String(); !strings.Contains(s, "level=WARN") || !strings.Contains(s, "repository=it/apk-remote") || !strings.Contains(s, "entries=1") || !strings.Contains(s, path) || !strings.Contains(s, "a=") {
			t.Errorf("the log of the fill of %s: %q", path, s)
		}

		v := remoteAdapter{f: New()}.ProbeVerify(formats.ProbeAnswer{Address: "https://apk.upstream.test/" + path, Status: http.StatusOK, Body: doc}, trusted)
		facts := map[string]string{}
		for _, f := range v.Facts {
			facts[f.Name] = f.Value
		}
		if v.Code != "" || facts[factPackages] != "2" || facts[factLeftOut] != "1" ||
			!strings.HasPrefix(facts[factFirstLeftOut], "entry ") || !strings.Contains(facts[factFirstLeftOut], "a=") {
			t.Errorf("the connection test of %s: %+v", path, v)
		}

		o := remoteHost()
		tw := newTwin()
		if err := tw.PutRemoteIndex(t.Context(), nil, 1, fill.record, fill.entries); err != nil {
			t.Fatal(err)
		}
		o.Data, o.Class, o.RemoteURL = tw, formats.Remote, "https://apk.upstream.test/"
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{path: doc}}
		h := formattest.NewHost(New(), o)
		if r := must(get(h, path)); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), doc) {
			t.Errorf("%s through the remote: %d, want the upstream's bytes", path, r.Code)
		}
		if r := must(get(h, remoteDir+"/"+FileName("libbad", "1.0-r0"))); r.Code != http.StatusNotFound {
			t.Errorf("the package %s names in an entry that does not read: %d %s, want 404", path, r.Code, r.Body.String())
		}

		r := must(get(virtual, path))
		if r.Code != http.StatusOK {
			t.Fatalf("%s through a virtual repository: %d %s", path, r.Code, r.Body.String())
		}
		f, merged := mergedEntries(t, r.Body.Bytes(), v3)
		if len(merged) != 2 || f.skipped().Count != 0 {
			t.Errorf("the merged %s lists %q and holds %d entries that do not read", path, merged, f.skipped().Count)
		}

		_, err = readOwn(doc, v3, nil)
		if e, _ := errs.As(err); e == nil || e.Kind != errs.Internal {
			t.Errorf("an index of Quader's own with such an entry, v3 %t: %v, want Quader's failure", v3, err)
		}
	}
	if r := must(get(virtual, remoteDir+"/"+FileName("libbad", "1.0-r0"))); r.Code != http.StatusNotFound {
		t.Errorf("the package through a virtual repository: %d, want 404", r.Code)
	}
}
