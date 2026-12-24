package ansible

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// endless repeats a text without an end and counts what is read of it.
type endless struct {
	text string
	n    int64
}

func (e *endless) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		n += copy(p[n:], e.text[int(e.n+int64(n))%len(e.text):])
	}
	e.n += int64(n)
	return n, nil
}

// TestR_ANS_008_AFormIsReadNoFurtherThanItsArchiveAllows: the multipart body of a publish ends at twice the archive limit and 1 MiB,
// whatever it is made of: parts nobody asked for, empty or not, and a base64 file part of line breaks alone, which holds no archive byte;
// a declared length beyond it is refused before a byte. About 1 MiB is generated, not stored; milliseconds.
func TestR_ANS_008_AFormIsReadNoFurtherThanItsArchiveAllows(t *testing.T) {
	const archiveLimit, buffer = 16 << 10, 4 << 10
	const most = 2*archiveLimit + 1<<20 + buffer
	f := New()
	h := formattest.NewHost(f, hostOptions())
	f.Bind(h, &config.Config{Ansible: config.Ansible{
		MaxArchiveBytes: archiveLimit, RoleArchiveMaxBytes: 256 << 20, ImportTaskKeep: 720 * time.Hour,
	}}, nil)
	serve := func(t *testing.T, body io.Reader, length int64) *formattest.Response {
		t.Helper()
		r, err := h.Serve(context.Background(), http.MethodPost, "v3/artifacts/collections/", body, false, func(r *http.Request) {
			r.Header.Set("Content-Type", "multipart/form-data; boundary=b")
			r.ContentLength = length
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	const other = "--b\r\nContent-Disposition: form-data; name=\"x\"\r\n\r\n"
	for _, c := range []struct {
		name, head, repeated string
		length, most         int64
	}{
		{"empty parts nobody asked for", "", other + "\r\n", -1, most},
		{"empty parts, the bound inside a part's header", strings.Replace(other, "x", strings.Repeat("x", 20), 1) + "\r\n", other + "\r\n", -1, most},
		{"one long part nobody asked for", other, "aaaaaaaa", -1, most},
		{
			"a base64 file part of line breaks", "--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a\"\r\nContent-Transfer-Encoding: base64\r\n\r\n",
			"\r\n", -1, most,
		},
		{"a declared length", "", other + "\r\n", most, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := &endless{text: c.repeated}
			// The bound of the test itself, so that a handler without one fails instead of running on.
			r := serve(t, io.MultiReader(strings.NewReader(c.head), io.LimitReader(body, 4*most)), c.length)
			if r.Code != http.StatusRequestEntityTooLarge || errorCode(t, r) != "payload_too_large" {
				t.Errorf("status %d: %s, want 413 payload_too_large", r.Code, r.Body.String())
			}
			if body.n > c.most {
				t.Errorf("%d bytes read, want at most %d", body.n, c.most)
			}
		})
	}
	t.Run("a second sha256 is refused", func(t *testing.T) {
		sha := "--b\r\nContent-Disposition: form-data; name=\"sha256\"\r\n\r\n" + strings.Repeat("a", 64) + "\r\n"
		if r := serve(t, strings.NewReader(sha+sha+"--b--\r\n"), -1); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "sha256 twice") {
			t.Errorf("status %d: %s, want 400 naming the second part", r.Code, r.Body.String())
		}
	})
	t.Run("a publish below the bound is accepted", func(t *testing.T) {
		if r, err := publish(h, collectiontest.Build(collectionSpec("1.0.0")), true, ""); err != nil || r.Code != http.StatusAccepted {
			t.Fatalf("%v %v", r, err)
		}
	})
}
