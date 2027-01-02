package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/usage"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
)

// Who pays what the Bastion reads into its cache (R-BAS-096, Q-BAS-182330): the caller that leads the fill, for every byte the fill
// reads, and none starts for a caller whose figure is used up. The site double with the budgets; files of up to 256 KiB, unit tier,
// milliseconds.

// The cold files of these tests, and the size of the first.
const (
	coldFile  = "/api/npm/web/npm-all/cold.tgz"
	otherFile = "/api/npm/web/npm-all/other.tgz"
	coldSize  = 256 << 10
)

// usageOf drains the usage and returns the row of the subject, the zero row when it has none.
func usageOf(use *usage.Buffer, subject string) iface.UsageRow {
	for _, r := range use.Drain().Rows {
		if r.Subject == subject {
			return r
		}
	}
	return iface.UsageRow{}
}

const anonymousCaller = "anonymous:203.0.113.7"

// holdBody makes the double's next 200 to a GET of path answer with the body b.
func holdBody(s *siteHarness, path string, b io.ReadCloser) {
	inner := s.main.doFn
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		r, err := inner(f)
		if err == nil && b != nil && r.Status == http.StatusOK && f.Request.Method == http.MethodGet && f.Request.URL.Path == path {
			r.Body, b = b, nil
		}
		return r, err
	}
}

// leave sends an anonymous GET of path whose client goes away at the first byte of the body, and returns once the request ended.
func leave(t *testing.T, s *siteHarness, path string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "https://packages.example.com"+path, nil).WithContext(ctx)
	req.RemoteAddr = "203.0.113.7:4711"
	s.e.ServeHTTP(&leavingClient{ResponseRecorder: httptest.NewRecorder(), leave: cancel}, req)
}

// leavingClient is a client that is gone once the body begins.
type leavingClient struct {
	*httptest.ResponseRecorder
	leave func()
}

func (c *leavingClient) Write([]byte) (int, error) {
	c.leave()
	return 0, errors.New("the client is gone")
}

// TestR_BAS_096_TheLeaderOfAFillPaysWhatItReadsAlsoAfterItLeft: a caller asks for a cold file of 256 KiB and is gone at its first byte;
// the fill reads the file to its end, and the caller's usage, its uncached hour and its day hold all of it: its next cold file is refused.
// A document read into memory is paid the same way.
func TestR_BAS_096_TheLeaderOfAFillPaysWhatItReadsAlsoAfterItLeft(t *testing.T) {
	for figure, f := range map[string]iface.Figures{
		budget.FigureUncachedBytesPerHour: {UncachedBytesPerHour: limitOf(coldSize)},
		budget.FigureBytesPerDay:          {BytesPerDay: limitOf(coldSize)},
	} {
		for _, document := range []bool{false, true} {
			t.Run(figure+", document "+strconv.FormatBool(document), func(t *testing.T) {
				s, use := budgetSite(t, f, iface.ModeEnforce)
				file := payload(coldSize)
				s.site.artifacts[otherFile] = payload(64)
				if document {
					s.site.docs[coldFile] = string(file)
					leave(t, s, coldFile)
				} else {
					s.site.artifacts[coldFile] = file
					gb := newGatedBody(file, 100<<10)
					holdBody(s, coldFile, gb)
					leave(t, s, coldFile)
					close(gb.gate)
				}
				s.e.wg.Wait()
				if row := usageOf(use, anonymousCaller); row.UncachedBytes != coldSize || row.CachedBytes != 0 || s.cache.entryCount() == 0 {
					t.Errorf("the usage of the caller that left %+v with %d entries, want the file's %d uncached bytes and the file kept", row, s.cache.entryCount(), coldSize)
				}
				if w := s.get(otherFile); w.Code != http.StatusTooManyRequests {
					t.Errorf("the next cold file: %d, want 429: the figure is used up", w.Code)
				}
			})
		}
	}
}

// watchedBody counts what is read of a body and whether it was closed.
type watchedBody struct {
	r      io.Reader
	read   int
	closed bool
}

func (b *watchedBody) Read(p []byte) (int, error) { n, err := b.r.Read(p); b.read += n; return n, err }
func (b *watchedBody) Close() error               { b.closed = true; return nil }

// TestR_BAS_096_ACallerWhoseBytesAreUsedUpStartsNoFill: a caller past the uncached bytes of its hour, or the bytes of its day, is refused
// a cold download before a byte of it is read: the body is closed unread, no fill runs and nothing is kept, whatever answers it. In Audit
// it is served and counted, and the figure reports one refusal it would have made. A document that is no download is served and counted.
func TestR_BAS_096_ACallerWhoseBytesAreUsedUpStartsNoFill(t *testing.T) {
	spool := func(s *siteHarness) { s.e.docMemory = 512 }
	memory := func(*siteHarness) {}
	for name, c := range map[string]struct {
		path     string
		file     movingFile
		prepare  func(*siteHarness)
		document bool
	}{
		"an artifact":                       {path: otherFile, file: movingFile{class: iface.ClassArtifact, read: iface.ReadFull}, prepare: memory},
		"a file of a document's route":      {path: npmDoc, file: movingFile{class: iface.ClassShared, read: iface.ReadFull, transfer: true}, prepare: memory},
		"the same through the spool":        {path: npmDoc, file: movingFile{class: iface.ClassShared, read: iface.ReadFull, transfer: true}, prepare: spool},
		"the same for the caller alone":     {path: npmDoc, file: movingFile{class: iface.ClassPrivate, read: iface.ReadPartial, transfer: true}, prepare: memory},
		"a file below /files/":              {path: "/files/web/npm-all/w.bin", file: movingFile{class: iface.ClassShared, read: iface.ReadFull}, prepare: spool},
		"a document":                        {path: npmDoc, file: movingFile{class: iface.ClassShared, read: iface.ReadFull}, prepare: memory, document: true},
		"a document spooled for its length": {path: npmDoc, file: movingFile{class: iface.ClassShared, read: iface.ReadFull}, prepare: spool, document: true},
	} {
		for figure, f := range map[string]iface.Figures{
			budget.FigureUncachedBytesPerHour: {UncachedBytesPerHour: limitOf(64)},
			budget.FigureBytesPerDay:          {BytesPerDay: limitOf(64)},
		} {
			for _, mode := range []iface.LimitsMode{iface.ModeEnforce, iface.ModeAudit} {
				t.Run(name+", "+figure+", "+string(mode), func(t *testing.T) {
					s, use := budgetSite(t, f, mode)
					c.prepare(s)
					if w := s.get("/api/npm/web/npm-all/p.tgz"); w.Code != http.StatusOK {
						t.Fatalf("the download that uses the figure up: %d %s", w.Code, w.Body)
					}
					s.e.wg.Wait()
					_ = use.Drain()
					entries, filled := s.cache.entryCount(), s.fillBytes()
					file := c.file
					file.body = string(payload(1 << 10))
					body := &watchedBody{r: bytes.NewReader([]byte(file.body))}
					s.main.doFn = file.answer(iface.Subject{Kind: iface.SubjectAnonymous})
					holdBody(s, c.path, body)
					w := s.get(c.path)
					s.e.wg.Wait()
					row := usageOf(use, anonymousCaller)
					if mode == iface.ModeAudit || c.document {
						would := int64(1)
						if c.document {
							would = 0
						}
						if w.Code != http.StatusOK || w.Body.String() != file.body || row.UncachedBytes != 1<<10 || row.WouldLimit[figure] != would || len(row.Limited) != 0 {
							t.Errorf("served: %d with %d bytes, usage %+v, want the file, its bytes and %d would-be refusals", w.Code, w.Body.Len(), row, would)
						}
						return
					}
					if w.Code != http.StatusTooManyRequests || row.Limited[figure] != 1 || row.UncachedBytes != 0 {
						t.Errorf("past the figure: %d, usage %+v, want 429, one refusal and no bytes", w.Code, row)
					}
					if !body.closed || body.read != 0 || s.cache.entryCount() != entries || s.fillBytes() != filled {
						t.Errorf("the refused download: closed %v, %d bytes read, %d entries (%d before), %v bytes filled (%v before)",
							body.closed, body.read, s.cache.entryCount(), entries, s.fillBytes(), filled)
					}
				})
			}
		}
	}
}

// fillBytes is what the fills read from the main installation and the object store.
func (h *harness) fillBytes() (n float64) {
	for _, source := range []string{metrics.SourceMain, metrics.SourceStore} {
		for _, class := range []string{metrics.BudgetAuthenticated, metrics.BudgetAnonymous} {
			n += readCounter(h.m.FillBytes.WithLabelValues(source, class))
		}
	}
	return n
}

// TestR_BAS_096_AFillIsPaidOnceByItsLeader: a caller that stays to the end is charged the file once, whatever it takes of it: the whole
// file, a range of 1 KiB, or a 304 of a document it holds. A caller whose name the main installation's answer brings pays too
// (Q-BAS-471), and a fill that fails is paid for what it read.
func TestR_BAS_096_AFillIsPaidOnceByItsLeader(t *testing.T) {
	file := payload(coldSize)
	cut := func(s *siteHarness) {
		holdBody(s, coldFile, io.NopCloser(io.MultiReader(bytes.NewReader(file[:100<<10]), brokenReader{})))
	}
	for name, c := range map[string]struct {
		hdr      []string
		document bool
		prepare  func(*siteHarness)
		subject  string
		status   int
		aborted  bool
		want     int64
	}{
		"the whole file":                 {status: http.StatusOK, want: coldSize},
		"a range of it":                  {hdr: []string{"Range", "bytes=0-1023"}, status: http.StatusPartialContent, want: coldSize},
		"a document":                     {document: true, status: http.StatusOK, want: coldSize},
		"a document the caller holds":    {document: true, hdr: []string{"If-None-Match", `"d0"`}, status: http.StatusNotModified, want: coldSize},
		"a document above the memory":    {document: true, prepare: spoolDocument, status: http.StatusOK, want: coldSize},
		"a caller the answer names":      {hdr: []string{"Authorization", ""}, subject: "user:p-full", status: http.StatusOK, want: coldSize},
		"a document of a partial reader": {document: true, hdr: []string{"Authorization", "part"}, subject: "user:p-part", status: http.StatusOK, want: coldSize + int64(len("filtered:"))},
		"bytes that are not the file's":  {prepare: func(s *siteHarness) { s.site.corrupt[coldFile] = true }, status: http.StatusOK, aborted: true, want: coldSize},
		"a body that breaks off":         {prepare: cut, status: http.StatusOK, aborted: true, want: 100 << 10},
	} {
		t.Run(name, func(t *testing.T) {
			s, use := budgetSite(t, iface.Figures{}, iface.ModeEnforce)
			if c.document {
				s.site.docs[coldFile] = string(file)
			} else {
				s.site.artifacts[coldFile] = file
			}
			if c.prepare != nil {
				c.prepare(s)
			}
			hdr := append([]string(nil), c.hdr...)
			if len(hdr) > 0 && hdr[0] == "Authorization" {
				hdr[1] = bearer(map[string]string{"": s.full, "part": s.part}[c.hdr[1]])
			}
			w, done := serveAsync(s.harness, coldFile, hdr...)
			aborted := waitDone(t, done)
			s.e.wg.Wait()
			if status, _ := w.got(); status != c.status || aborted != c.aborted {
				t.Errorf("the answer: %d, cut %v, want %d and %v", status, aborted, c.status, c.aborted)
			}
			subject := c.subject
			if subject == "" {
				subject = anonymousCaller
			}
			if row := usageOf(use, subject); row.UncachedBytes != c.want || row.CachedBytes != 0 {
				t.Errorf("the usage of %s: %+v, want %d uncached bytes", subject, row, c.want)
			}
		})
	}
}

// spoolDocument answers a document by its content address and lowers the memory bound, so that it is filled through the spool.
func spoolDocument(s *siteHarness) {
	s.e.docMemory = 512
	m := movingFile{class: iface.ClassShared, read: iface.ReadFull, body: s.site.docs[coldFile]}
	s.main.doFn = m.answer(iface.Subject{Kind: iface.SubjectAnonymous})
}

// brokenReader is a source that breaks off.
type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// TestR_BAS_096_ADocumentSpooledForAHeadIsPaidOnce: a HEAD revalidates its kept document with a GET; the document has grown past the
// memory bound and is filled through the spool, and the caller of the HEAD pays what the fill reads, once.
func TestR_BAS_096_ADocumentSpooledForAHeadIsPaidOnce(t *testing.T) {
	s, use := budgetSite(t, iface.Figures{}, iface.ModeEnforce)
	m := &movingFile{class: iface.ClassShared, read: iface.ReadFull, body: "small"}
	s.main.doFn = m.answer(iface.Subject{Kind: iface.SubjectAnonymous})
	s.e.docMemory = 512
	if w := s.get(npmDoc); w.Code != http.StatusOK {
		t.Fatalf("the small document: %d", w.Code)
	}
	_ = use.Drain()
	m.body = string(payload(coldSize))
	s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
	if w := s.do(http.MethodHead, npmDoc, nil); w.Code != http.StatusOK || w.Header().Get("Content-Length") != strconv.Itoa(coldSize) {
		t.Fatalf("the HEAD: %d %v", w.Code, w.Header())
	}
	s.e.wg.Wait()
	if row := usageOf(use, anonymousCaller); row.UncachedBytes != coldSize || row.CachedBytes != 0 {
		t.Errorf("the usage %+v, want the document's %d uncached bytes", row, coldSize)
	}
}

// TestR_BAS_096_AFollowerOfAFillPaysCachedBytes: a second caller of a running fill is charged cached bytes for what it received and no
// uncached byte; the leader pays the file.
func TestR_BAS_096_AFollowerOfAFillPaysCachedBytes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, use := budgetSite(t, iface.Figures{}, iface.ModeEnforce)
		file := payload(coldSize)
		s.site.artifacts[coldFile] = file
		gb := newGatedBody(file, 100<<10)
		holdBody(s, coldFile, gb)
		_, leader := serveAsync(s.harness, coldFile)
		synctest.Wait()
		_, follower := serveAsync(s.harness, coldFile, "Authorization", bearer(s.full), "Range", "bytes=0-199999")
		synctest.Wait()
		close(gb.gate)
		synctest.Wait()
		if !ended(leader) || !ended(follower) {
			t.Fatal("the fill did not serve both callers")
		}
		rows := map[string]iface.UsageRow{}
		for _, r := range use.Drain().Rows {
			rows[r.Subject] = r
		}
		if l, f := rows[anonymousCaller], rows["user:p-full"]; l.UncachedBytes != coldSize || l.CachedBytes != 0 || f.UncachedBytes != 0 || f.CachedBytes != 200000 {
			t.Errorf("the leader's usage %+v and the follower's %+v, want %d uncached and 200000 cached bytes", l, f, coldSize)
		}
	})
}

// gatedSite is a site with the cold file and the figure of 64 uncached bytes an hour. Every request to the main installation waits for a
// step: came are the credentials of those that came, answers counts the answers with the cold file.
type gatedSite struct {
	*siteHarness
	use  *usage.Buffer
	step chan struct{}
	file []byte

	mu      sync.Mutex
	came    []string
	answers int
}

// newGatedSite builds the site. The anonymous caller has used its figure up, the full reader when fullSpent is set.
func newGatedSite(t *testing.T, fullSpent bool) *gatedSite {
	t.Helper()
	s, use := budgetSite(t, iface.Figures{UncachedBytesPerHour: limitOf(64)}, iface.ModeEnforce)
	g := &gatedSite{siteHarness: s, use: use, step: make(chan struct{}), file: payload(coldSize)}
	spent := []string{""}
	if fullSpent {
		spent = append(spent, s.full)
	}
	for i, tok := range spent {
		path := fmt.Sprintf("/api/npm/web/npm-all/p%d.tgz", i)
		s.site.artifacts[path] = payload(64)
		if w := s.get(path, as(tok)...); w.Code != http.StatusOK {
			t.Fatalf("the download that uses the figure up: %d", w.Code)
		}
	}
	s.e.wg.Wait()
	_ = use.Drain()
	s.site.artifacts[coldFile] = g.file
	inner := s.main.doFn
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		tok := tokenOf(f.Request.Header)
		g.mu.Lock()
		g.came = append(g.came, tok)
		g.mu.Unlock()
		<-g.step
		r, err := inner(f)
		if err == nil && r.Status == http.StatusOK && f.Request.URL.Path == coldFile {
			g.mu.Lock()
			g.answers++
			g.mu.Unlock()
		}
		return r, err
	}
	return g
}

// as is the header of a caller with the credential tok, none for the anonymous one.
func as(tok string) []string {
	if tok == "" {
		return nil
	}
	return []string{"Authorization", bearer(tok)}
}

// last is the credential of the last request that came to the main installation.
func (g *gatedSite) last() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.came[len(g.came)-1]
}

// another adds a full reader of its own name and returns its credential.
func (g *gatedSite) another(t *testing.T, id string) string {
	tok := newToken(t, "pat")
	g.site.addReader(tok, &reader{id: id, read: iface.ReadFull})
	return tok
}

// TestR_BAS_096_TheWaitersOfARefusedLeaderShareOneFetch: a caller past its figure is refused the fill it would have led; of the two
// callers that waited for it, with room of their own, one leads a new fill and pays it, and the other follows it for cached bytes.
func TestR_BAS_096_TheWaitersOfARefusedLeaderShareOneFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newGatedSite(t, false)
		second, filled := g.another(t, "second"), g.fillBytes()
		leader, led := serveAsync(g.harness, coldFile)
		synctest.Wait()
		one, oneDone := serveAsync(g.harness, coldFile, as(g.full)...)
		two, twoDone := serveAsync(g.harness, coldFile, as(second)...)
		synctest.Wait()
		close(g.step)
		synctest.Wait()
		if !ended(led) || !ended(oneDone) || !ended(twoDone) {
			t.Fatal("a caller is still waiting")
		}
		if status, _ := leader.got(); status != http.StatusTooManyRequests {
			t.Errorf("the leader past its figure: %d, want 429", status)
		}
		for _, w := range []*liveWriter{one, two} {
			if status, got := w.got(); status != http.StatusOK || !bytes.Equal(got, g.file) {
				t.Errorf("a caller that waited: %d with %d bytes, want the file", status, len(got))
			}
		}
		if n := g.fillBytes() - filled; g.answers != 2 || n != coldSize {
			t.Errorf("the main installation answered with the file %d times and the fills read %v bytes, want the refused leader's answer, one more, and %d bytes", g.answers, n, coldSize)
		}
		rows := map[string]iface.UsageRow{}
		for _, r := range g.use.Drain().Rows {
			rows[r.Subject] = r
		}
		payer, follower := rows["user:p-full"], rows["user:p-second"]
		if payer.UncachedBytes == 0 {
			payer, follower = follower, payer
		}
		if payer.UncachedBytes != coldSize || payer.CachedBytes != 0 || follower.UncachedBytes != 0 || follower.CachedBytes != coldSize {
			t.Errorf("the usage of the callers that waited %+v and %+v, want one with %d uncached bytes and one with as many cached", payer, follower, coldSize)
		}
	})
}

// TestR_BAS_096_ASecondRefusedLeaderLeavesNoWaiterWaiting: the caller that leads the new fetch is past its figure too. The one that
// waited through both asks for itself, a caller that joined meanwhile leads the next fetch and is served, and nobody is left waiting.
func TestR_BAS_096_ASecondRefusedLeaderLeavesNoWaiterWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newGatedSite(t, true)
		roomy, filled := g.another(t, "second"), g.fillBytes()
		_, led := serveAsync(g.harness, coldFile)
		synctest.Wait()
		one, oneDone := serveAsync(g.harness, coldFile, as(g.full)...)
		two, twoDone := serveAsync(g.harness, coldFile, as(g.full)...)
		synctest.Wait()
		g.step <- struct{}{} // the leader's answer: it is refused, and one of the two asks anew
		synctest.Wait()
		late, lateDone := serveAsync(g.harness, coldFile, as(roomy)...)
		synctest.Wait()
		if !ended(led) || ended(oneDone) || ended(twoDone) || len(g.came) != 2 {
			t.Errorf("after the first refusal: %d requests, want the refused leader's and one more, and both waiters there", len(g.came))
		}
		g.step <- struct{}{} // the second leader is refused too; the one that waited twice and the one that waited once ask
		synctest.Wait()
		if len(g.came) != 4 {
			t.Errorf("after the second refusal: %d requests, want one more of each caller that waited", len(g.came))
		}
		close(g.step)
		synctest.Wait()
		if !ended(oneDone) || !ended(twoDone) || !ended(lateDone) {
			t.Fatal("a caller is still waiting")
		}
		for _, w := range []*liveWriter{one, two} {
			if status, _ := w.got(); status != http.StatusTooManyRequests {
				t.Errorf("a waiter past its figure: %d, want 429", status)
			}
		}
		if status, got := late.got(); status != http.StatusOK || !bytes.Equal(got, g.file) {
			t.Errorf("the waiter with room: %d with %d bytes, want the file", status, len(got))
		}
		if n := g.fillBytes() - filled; n != coldSize {
			t.Errorf("the fills read %v bytes, want the file once, %d", n, coldSize)
		}
	})
}

// TestR_BAS_096_AWaiterThatLeavesEndsNothingForTheRest: one of the callers that share the new fetch of a refused leader goes away while
// it waits; its request ends at once, and the others get the file of the one fetch.
func TestR_BAS_096_AWaiterThatLeavesEndsNothingForTheRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newGatedSite(t, false)
		filled := g.fillBytes()
		_, led := serveAsync(g.harness, coldFile)
		synctest.Wait()
		type waiter struct {
			w     *liveWriter
			done  <-chan bool
			leave context.CancelFunc
		}
		waiters := map[string]waiter{}
		for _, tok := range []string{g.full, g.another(t, "second"), g.another(t, "third")} {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			w, done := serveAsyncUntil(ctx, g.harness, coldFile, as(tok)...)
			waiters[tok] = waiter{w, done, cancel}
		}
		synctest.Wait()
		g.step <- struct{}{} // the leader's answer: it is refused, and one of the three asks anew
		synctest.Wait()
		if !ended(led) {
			t.Error("the refused leader is still waiting")
		}
		leading := g.last()
		for tok, w := range waiters {
			if tok == leading {
				continue
			}
			w.leave()
			synctest.Wait()
			if !ended(w.done) {
				t.Error("the caller that left is still waiting")
			}
			delete(waiters, tok)
			break
		}
		close(g.step)
		synctest.Wait()
		for tok, w := range waiters {
			if !ended(w.done) {
				t.Fatal("a caller is still waiting")
			}
			if status, got := w.w.got(); status != http.StatusOK || !bytes.Equal(got, g.file) {
				t.Errorf("a caller that stayed (leading %v): %d with %d bytes, want the file", tok == leading, status, len(got))
			}
		}
		if n := g.fillBytes() - filled; len(waiters) != 2 || g.answers != 2 || n != coldSize {
			t.Errorf("%d callers stayed, %d answers with the file, %v bytes filled, want 2, 2 and %d", len(waiters), g.answers, n, coldSize)
		}
	})
}

// TestR_BAS_096_BytesPaidAheadStayWithinTheirBound: bytes paid ahead add up, and those of a fill's leader, which has every byte paid,
// stay every byte when more is added.
func TestR_BAS_096_BytesPaidAheadStayWithinTheirBound(t *testing.T) {
	var p prepaid
	p.add(100)
	p.add(50)
	if due := p.due(200); due != 50 || p != 0 {
		t.Errorf("of 200 bytes with 150 paid: %d due and %d left, want 50 and 0", due, p)
	}
	p = everyByte
	p.add(coldSize)
	if due := p.due(coldSize); due != 0 || p != everyByte-coldSize {
		t.Errorf("of a leader's bytes after more was added: %d due and %d left, want none due", due, p)
	}
}

// TestR_BAS_096_ADirectReadIsPaidByItsLeader: the bytes a handover's direct read brings from the object store are the leader's uncached
// bytes, those of its continuation from the main installation included; a caller whose figure is used up between the offer and its
// answer, here by another download of the same caller, starts no read, the handed key is destroyed, and the handover counts abandoned.
func TestR_BAS_096_ADirectReadIsPaidByItsLeader(t *testing.T) {
	o, use := budgetOptions(t)
	x := newHandoverRig(t, o)
	setFigures(t, x.siteHarness, iface.Figures{UncachedBytesPerHour: limitOf(coldSize)}, iface.ModeEnforce)
	x.hand(t, coldFile, payload(coldSize), true)
	x.hand(t, otherFile, payload(128<<10), true)
	via := x.main.doFn
	x.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if f.Request.URL.Path == otherFile {
			if w := x.get(coldFile); w.Code != http.StatusOK || w.Body.Len() != coldSize {
				t.Errorf("the handed file: %d with %d bytes", w.Code, w.Body.Len())
			}
		}
		return via(f)
	}
	w := x.get(otherFile)
	x.e.wg.Wait()
	if row := usageOf(use, anonymousCaller); x.handovers(metrics.HandoverRead) != 1 || row.UncachedBytes != coldSize {
		t.Errorf("%v direct reads, usage %+v, want one and the first file's %d uncached bytes", x.handovers(metrics.HandoverRead), row, coldSize)
	}
	if w.Code != http.StatusTooManyRequests || x.harness.fillBytes() != coldSize || x.main.count() != 2 || x.keysLeft() != 0 || x.handovers(metrics.HandoverAbandoned) != 1 {
		t.Errorf("used up after the offer: %d, %v bytes read, %d requests, %d keys left, %v abandoned", w.Code, x.harness.fillBytes(),
			x.main.count(), x.keysLeft(), x.handovers(metrics.HandoverAbandoned))
	}
}

// TestR_BAS_072_NoHandoverIsOfferedForACallerWhoseBytesAreUsedUp: a caller whose uncached bytes of the hour or bytes of the day have no
// room is refused through the main installation's stream, without an offer and so without a handover that is abandoned; in Audit, which
// refuses nothing, its download is offered and read from the store.
func TestR_BAS_072_NoHandoverIsOfferedForACallerWhoseBytesAreUsedUp(t *testing.T) {
	for name, tc := range map[string]struct {
		figures iface.Figures
		mode    iface.LimitsMode
		refused string // the code of the second download, "" for one that is served
	}{
		"the hour's uncached bytes": {iface.Figures{UncachedBytesPerHour: limitOf(64)}, iface.ModeEnforce, budget.CodeUpstreamLimitReached},
		"the day's bytes":           {iface.Figures{BytesPerDay: limitOf(64)}, iface.ModeEnforce, budget.CodeDownloadLimitReached},
		"Audit":                     {iface.Figures{UncachedBytesPerHour: limitOf(64), BytesPerDay: limitOf(64)}, iface.ModeAudit, ""},
	} {
		t.Run(name, func(t *testing.T) {
			o, _ := budgetOptions(t)
			x := newHandoverRig(t, o)
			setFigures(t, x.siteHarness, tc.figures, tc.mode)
			x.hand(t, coldFile, payload(64), false)
			x.hand(t, otherFile, payload(65), false)
			if w := x.get(coldFile); w.Code != http.StatusOK || x.lastForward(t).Offer.MaxSize == 0 {
				t.Fatalf("with room: %d, offer %+v", w.Code, x.lastForward(t).Offer)
			}
			x.e.wg.Wait()
			w := x.get(otherFile)
			x.e.wg.Wait()
			if offered := x.lastForward(t).Offer.MaxSize != 0; offered != (tc.refused == "") {
				t.Errorf("without room: offered %v", offered)
			}
			if n := x.handovers(metrics.HandoverAbandoned); n != 0 {
				t.Errorf("%v handovers abandoned, want none", n)
			}
			if tc.refused == "" {
				if w.Code != http.StatusOK || x.handovers(metrics.HandoverRead) != 2 {
					t.Errorf("%d, %v direct reads, want the file by a second one", w.Code, x.handovers(metrics.HandoverRead))
				}
				return
			}
			if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), tc.refused) || x.harness.fillBytes() != 64 {
				t.Errorf("%d %s, %v bytes read in all, want 429 %s and the first file's 64", w.Code, w.Body, x.harness.fillBytes(), tc.refused)
			}
		})
	}
}

// TestR_BAS_096_AXorbOfAPassedFilePaysWhatIsReadForIt: a xorb's range is cut from a file the temporary storage has no room for; the caller
// pays the bytes of the file before its range, which are read and not passed on, and the bytes it receives.
func TestR_BAS_096_AXorbOfAPassedFilePaysWhatIsReadForIt(t *testing.T) {
	s, use := budgetSite(t, iface.Figures{}, iface.ModeEnforce, smallSpool)
	file := payload(coldSize)
	other, err := s.cache.NewFill(cache.EntryArtifact, s.cache.SpoolRoom())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Abort()
	sub, _, _ := s.site.subject(s.full)
	s.main.doFn = func(mainclient.Forward) (*mainclient.Response, error) {
		return resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, xetRepo, sub), http.Header{"Etag": {`"` + sha(file) + `"`}}, string(file)), nil
	}
	const first, last = 200_000, 200_099
	w := s.get(xetBase()+"xorbs/"+sha(file)+"/0?"+grantQuery(epoch.Add(time.Hour)), "Range", fmt.Sprintf("bytes=%d-%d", first, last))
	if w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), xorbOfFile(t, file, 0, first, last)) {
		t.Fatalf("the xorb's range: %d with %d bytes", w.Code, w.Body.Len())
	}
	before, _ := xet.SynthFileRange(coldSize, 0, first, last)
	if row := usageOf(use, "user:p-full"); before == 0 || row.UncachedBytes != before+100 || row.CachedBytes != 0 {
		t.Errorf("the usage %+v, want the %d bytes before the range and its 100", row, before)
	}
}
