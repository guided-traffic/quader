//go:build integration

package mavenremote

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/mavenstub"
)

// streamCase is Q-MVN-63's: a main JAR reaches the client that leads its fetch while it arrives. The stub sends a JAR of 160 KiB of
// incompressible bytes but its last 32 KiB and holds those until the client has its first byte, at most 10 s; the client then gets the
// whole JAR, which is stored with its row. Held whole, as before Q-MVN-63, the client gets no byte before the upstream's last one.
func streamCase(t *testing.T, e *tenv) {
	t.Run("a main JAR reaches its client while it arrives, its last bytes once the upstream sent them", func(t *testing.T) {
		e := e.at(t)
		jar := mavenstub.Path(group, "large", "1.0", "1.0", "jar")
		r := rand.New(rand.NewPCG(63, 63)) //nolint:gosec // G404: filler bytes of a test file
		body := []byte("PK\x03\x04")
		for len(body) < 160<<10 {
			body = append(body, byte(r.Uint32()))
		}
		e.stub.Put(jar, body)
		release := e.stub.Hold(jar, 32<<10)
		defer release()

		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
			e.st.Origin(e.r.Addr("default"))+"/api/maven/"+project+"/maven-remote/"+jar, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = testenv.DefaultHost
		req.Header.Set("Authorization", "Bearer "+e.admin)
		type answer struct {
			status int
			body   []byte
			err    error
		}
		start, first, done := time.Now(), make(chan time.Duration, 1), make(chan answer, 1)
		go func() {
			res, err := testenv.Client.Do(req)
			if err != nil {
				done <- answer{err: err}
				return
			}
			defer res.Body.Close()
			head := make([]byte, 1)
			if _, err := io.ReadFull(res.Body, head); err != nil {
				done <- answer{status: res.StatusCode, err: err}
				return
			}
			first <- time.Since(start)
			rest, err := io.ReadAll(res.Body)
			done <- answer{status: res.StatusCode, body: append(head, rest...), err: err}
		}()
		select {
		case d := <-first:
			t.Logf("the first byte after %v, the upstream's last 32 KiB held", d.Round(time.Millisecond))
		case a := <-done:
			t.Fatalf("the answer ended while the upstream held its tail: %d, %v", a.status, a.err)
		case <-time.After(10 * time.Second):
			t.Errorf("no byte within 10 s while the upstream held the JAR's last 32 KiB")
		}
		release()
		a := <-done
		if a.err != nil || a.status != http.StatusOK || !bytes.Equal(a.body, body) {
			t.Fatalf("the JAR: %d, %d of %d bytes, %v", a.status, len(a.body), len(body), a.err)
		}
		t.Logf("the whole JAR after %v", time.Since(start).Round(time.Millisecond))
		if f := e.files("maven-remote"); !strings.Contains(f, jar) {
			t.Errorf("files %q, want the streamed JAR's row", f)
		}
	})
}
