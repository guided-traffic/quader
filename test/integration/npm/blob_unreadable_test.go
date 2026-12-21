//go:build integration

package npm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
)

// A file whose every stored copy is damaged (storage.md R-STOR-055, Q-STOR-846 to Q-STOR-848, repositories-and-proxy.md Q-REPO-701):
// a local repository answers 500 blob_unreadable in npm's error shape, whose sentence says why and names the request ID; a remote
// fetches the file again from its upstream and writes its copy over the damaged one. The integration stack has one connection, so
// the object of a blob is its only copy.

// unreadableAnswer checks a local file's answer for damaged copies: 500 blob_unreadable, the sentence with the X-Request-Id of the
// answer, no Retry-After, and nothing of the storage's connection.
func unreadableAnswer(t *testing.T, what string, a testenv.Answer) {
	t.Helper()
	var b struct{ Error, Message, Code string }
	_ = json.Unmarshal(a.Body, &b)
	id := a.Header.Get("X-Request-Id")
	if a.Status != http.StatusInternalServerError || b.Code != "blob_unreadable" || id == "" ||
		!strings.HasPrefix(b.Message, "Every stored copy of this file is damaged in Quader's storage") ||
		!strings.HasSuffix(b.Message, "(request ID "+id+").") || a.Header.Get("Retry-After") != "" || strings.Contains(b.Message, "sha256/") {
		t.Fatalf("%s: %d %q X-Request-Id %q Retry-After %q: %.400s", what, a.Status, b.Code, id, a.Header.Get("Retry-After"), a.Body)
	}
}

// copyState is the state of the one copy of a blob.
func (r *renv) copyState(d []byte) string {
	r.t.Helper()
	return r.st.Text(`SELECT state FROM blob_copies WHERE sha256 = $1`, d)
}

// cutRead is a read of a route whose transfer may be cut: the status, the bytes read and the client's error, which a cut read has.
func (r *renv) cutRead(rep *testenv.Replica, route string) (status, n int, err error) {
	r.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, r.st.Origin(rep.Addr("default"))+route, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	req.Header.Set("Authorization", "Bearer "+r.tokA)
	res, err := testenv.Client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res.StatusCode, len(b), err
}

// damage replaces the object of a blob with other bytes: of its length (found only at the end of a read, after its first byte) or
// shorter (found by its size before the first byte).
func (r *renv) damage(d []byte, sameLength bool) {
	r.t.Helper()
	data := r.st.TakeObject(r.t, d)
	if sameLength {
		data[len(data)/2] ^= 0xff
	} else {
		data = data[:len(data)-1]
	}
	r.st.PutObject(r.t, d, data)
}

func TestR_STOR_055_ALocalFileWhoseEveryCopyIsDamagedSaysWhyWithTheRequestID(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	reps := r.start(2)

	t.Run("R-STOR-055 a copy of another size is found before the first byte: 500 blob_unreadable on every replica, the copy and the blob corrupt", func(t *testing.T) {
		r := r.at(t)
		pk := pkg{Name: "damaged-short", Version: "1.0.0"}
		r.publishTo(reps[0], rLocal, r.tokA, pk)
		d := r.itemBlob(rLocal, "damaged-short/-/damaged-short-1.0.0.tgz")
		r.damage(d, false)
		unreadableAnswer(t, "the read that finds it", r.tarball(reps[0], rLocal, pk.Name, pk.Version, r.tokA))
		if c, s := r.copyState(d), r.contentStatus(d); c != "corrupt" || s != "corrupt" {
			t.Fatalf("copy %s, blob %s", c, s)
		}
		unreadableAnswer(t, "the next read, from PostgreSQL", r.tarball(reps[1], rLocal, pk.Name, pk.Version, r.tokA))
	})

	t.Run("R-STOR-013 a copy of its length with other bytes aborts the first read at its end; the next read is 500 blob_unreadable", func(t *testing.T) {
		r := r.at(t)
		pk := pkg{Name: "damaged-late", Version: "1.0.0"}
		r.publishTo(reps[0], rLocal, r.tokA, pk)
		whole := r.tarball(reps[0], rLocal, pk.Name, pk.Version, r.tokA)
		d := r.itemBlob(rLocal, "damaged-late/-/damaged-late-1.0.0.tgz")
		r.damage(d, true)
		// The tarball is smaller than the bytes the verifying reader holds back (storage.download.hold_back): its digest is checked
		// before any byte leaves, and the abort closes the connection before the status line. The client reads no answer at all.
		if status, n, err := r.cutRead(reps[0], tarballRoute(rLocal, pk.Name, pk.Version)); err == nil && n >= len(whole.Body) {
			t.Fatalf("the first read: %d with %d of %d bytes and no error, want a cut transfer", status, n, len(whole.Body))
		} else {
			t.Logf("the first read: status %d, %d of %d bytes, %v", status, n, len(whole.Body), err)
		}
		if c := r.copyState(d); c != "corrupt" {
			t.Fatalf("copy %s", c)
		}
		unreadableAnswer(t, "the next read", r.tarball(reps[1], rLocal, pk.Name, pk.Version, r.tokA))
	})
}

func TestR_REPO_025_ARemoteFileWhoseEveryCopyIsDamagedIsFetchedAgain(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	p := upstreamPackage(t, 2)
	v := p.Versions[0]
	file := corpus.TarballFile(p.Name, v.Version)
	if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
		t.Fatalf("document: %d %s", a.Status, a.Body)
	}
	if a := r.tarball(rep, rRemote, p.Name, v.Version, r.tokA); a.Status != 200 {
		t.Fatalf("tarball: %d", a.Status)
	}
	d := r.entryBlob(rRemote, "artifact", p.Name+"/-/"+file)
	tarballs := func() int { return r.stub.Counts().Tarball(p.Name, file) }

	t.Run("R-REPO-025 a damaged copy found before the first byte is fetched again in the same request, verified and written over the corrupt row", func(t *testing.T) {
		r := r.at(t)
		r.damage(d, false)
		before := tarballs()
		a := r.tarball(rep, rRemote, p.Name, v.Version, r.tokA)
		if a.Status != 200 || integrityOf(a.Body) != v.Dist.Integrity {
			t.Fatalf("%d %.300s", a.Status, a.Body)
		}
		if got := tarballs(); got != before+1 {
			t.Errorf("%d upstream requests, want 1", got-before)
		}
		if c, s := r.copyState(d), r.contentStatus(d); c != "present" || s != "ok" {
			t.Fatalf("copy %s, blob %s after the refetch", c, s)
		}
		if a := r.tarball(rep, rRemote, p.Name, v.Version, r.tokA); a.Status != 200 || tarballs() != before+1 {
			t.Fatalf("the next request: %d, %d upstream requests", a.Status, tarballs()-before)
		}
	})

	t.Run("R-REPO-025 while the upstream fails the answer says the copies are damaged and whose the failure was, and the download queue names the cause", func(t *testing.T) {
		r := r.at(t)
		r.damage(d, false)
		if err := r.stub.SetMode(npmstub.Mode{Down: npmstub.DownUnavailable}); err != nil {
			t.Fatal(err)
		}
		a := r.tarball(rep, rRemote, p.Name, v.Version, r.tokA)
		var b struct{ Message, Code string }
		_ = json.Unmarshal(a.Body, &b)
		id := a.Header.Get("X-Request-Id")
		if a.Status != http.StatusServiceUnavailable || b.Code != "content_unavailable" || a.Header.Get("Retry-After") == "" ||
			!strings.HasPrefix(b.Message, "Every stored copy of this file is damaged in Quader's storage and fetching it again from the upstream failed on the upstream's side") ||
			!strings.HasSuffix(b.Message, "(request ID "+id+").") {
			t.Fatalf("%d %q Retry-After %q: %.400s", a.Status, b.Code, a.Header.Get("Retry-After"), a.Body)
		}
		const q = `SELECT coalesce(max(d.failure->>'detail'), '') FROM remote_download d JOIN repositories r ON r.id = d.repo_id
			WHERE r.key = $1 AND d.origin = 'client'`
		testenv.WaitFor(t, "the client's failed fetch is recorded", 10*time.Second, func() bool { return r.st.Text(q, rRemote) != "" })
		if got := r.st.Text(q, rRemote); !strings.HasPrefix(got, "Quader fetched this file again because every stored copy of it is damaged. ") {
			t.Fatalf("the client's failure: %q", got)
		}
		if err := r.stub.SetMode(npmstub.Mode{}); err != nil {
			t.Fatal(err)
		}
		if a := r.tarball(rep, rRemote, p.Name, v.Version, r.tokA); a.Status != 200 || integrityOf(a.Body) != v.Dist.Integrity {
			t.Fatalf("after the upstream returned: %d %.300s", a.Status, a.Body)
		}
	})
}
