package helm

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// countingBody counts what a request's body was read for.
type countingBody struct {
	r io.Reader
	n int64
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// TestR_HELM_009_AFormIsReadNoFurtherThanAnUploadMayBeLong: a form of parts the upload does not take, none of which holds a byte, is
// refused with 413 where it crosses the upload limit, and before a byte when its length is declared; a form below the limit still
// publishes. Both uploads. Kilobytes, milliseconds.
func TestR_HELM_009_AFormIsReadNoFurtherThanAnUploadMayBeLong(t *testing.T) {
	const buffer = 4 << 10
	form := []byte(strings.Repeat("--b\r\nContent-Disposition: form-data; name=\"x\"\r\n\r\n\r\n", 1200) + "--b--\r\n")
	// Three limits in a row fall into a part's header at different bytes, and into its end.
	for _, limit := range []int64{8 << 10, 8<<10 + 20, 8<<10 + 40} {
		opts := hostOptions()
		opts.MaxUpload = limit
		boundedForms(t, formattest.NewHost(New(), opts), form, limit, buffer)
	}
}

func boundedForms(t *testing.T, h *formattest.Host, form []byte, limit, buffer int64) {
	t.Helper()
	for _, route := range []string{pathUploadCharts, pathUploadProv} {
		for name, c := range map[string]struct{ length, most int64 }{
			"chunked":  {-1, limit + buffer},
			"declared": {int64(len(form)), 0},
		} {
			body := &countingBody{r: bytes.NewReader(form)}
			r, err := h.Serve(context.Background(), http.MethodPost, route, body, false, func(r *http.Request) {
				r.Header.Set("Content-Type", "multipart/form-data; boundary=b")
				r.ContentLength = c.length
			})
			wantAnswer(t, r, err, http.StatusRequestEntityTooLarge, "larger than the limit")
			if body.n > c.most {
				t.Errorf("%s, %s: %d bytes read of %d, want at most %d", route, name, body.n, len(form), c.most)
			}
		}
	}
	r, err := pushForm(h, "nginx-1.0.0.tgz", chartOf("nginx", "1.0.0", "a"))
	wantAnswer(t, r, err, http.StatusCreated, "")
}
