package outbound

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// headServer answers every request with the headers set adds, over HTTP/1.1 or HTTP/2.
func headServer(t *testing.T, http2 bool, set func(http.Header)) (*http.Client, string) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		set(w.Header())
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	cfg := allowLoopback()
	if !http2 {
		srv.Start()
		return New(cfg).Client(PurposeRemote), srv.URL
	}
	srv.EnableHTTP2 = true
	srv.StartTLS()
	cfg.TLS.CAFiles = []string{writeCert(t, srv)}
	return New(cfg).Client(PurposeRemote), srv.URL
}

// TestR_ARCH_028_TheHeadOfAnAnswerIsBounded: an answer whose head is larger than 256 KiB fails the request. Where the transport names the
// cause the error is ErrResponseHeadTooLarge: always over HTTP/1.1, over HTTP/2 when a field of the head's last frame crosses the bound.
// One HTTP/2 value longer than the bound ends as a broken connection, which cannot be told from a real one. About 1 MiB over loopback a
// case, milliseconds.
func TestR_ARCH_028_TheHeadOfAnAnswerIsBounded(t *testing.T) {
	oneValue := func(h http.Header) { h.Set("ETag", `"`+strings.Repeat("e", 1<<20)+`"`) }
	for name, c := range map[string]struct {
		http2 bool
		set   func(http.Header)
		named bool
		ok    bool
	}{
		"HTTP/1.1, a value of 1 MiB":        {set: oneValue, named: true},
		"HTTP/1.1, many fields":             {set: fields(3000), named: true},
		"HTTP/1.1, a presigned address":     {set: func(h http.Header) { h.Set("Link", strings.Repeat("l", 128<<10)) }, ok: true},
		"HTTP/2, a value of 1 MiB":          {http2: true, set: oneValue},
		"HTTP/2, the last field crosses it": {http2: true, set: fields(1850), named: true},
		"HTTP/2, a head of half the bound":  {http2: true, set: fields(900), ok: true},
	} {
		t.Run(name, func(t *testing.T) {
			client, u := headServer(t, c.http2, c.set)
			resp, err := get(t, client, u)
			if resp != nil {
				_ = resp.Body.Close()
				if c.http2 != (resp.ProtoMajor == 2) {
					t.Fatalf("answered over %s", resp.Proto)
				}
			}
			if (err == nil) != c.ok || errors.Is(err, ErrResponseHeadTooLarge) != c.named {
				t.Errorf("err = %v, want one: %v, naming the head: %v", err, !c.ok, c.named)
			}
		})
	}
}

// TestR_ARCH_028_AServersWordsAreNoBoundOfQuader: the transport quotes what a server sent in its errors, so an answer that holds the
// transport's own words of the bound is a request that failed, not one Quader refused. Two connections over loopback, milliseconds.
func TestR_ARCH_028_AServersWordsAreNoBoundOfQuader(t *testing.T) {
	for _, line := range []string{
		"net/http: server response headers exceeded 262144 bytes; aborted",
		"stream error: http2: response header list larger than advertised limit",
	} {
		l, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // loopback
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })
		go func() {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = c.Read(make([]byte, 4<<10))
			_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\n "+line+"\r\n\r\n")
			_ = c.Close()
		}()
		resp, err := get(t, New(allowLoopback()).Client(PurposeRemote), "http://"+l.Addr().String())
		if resp != nil {
			_ = resp.Body.Close()
		}
		if !strings.Contains(fmt.Sprint(err), line) {
			t.Fatalf("the error does not quote the server: %v", err)
		}
		if got := FailureReason(err); got != ReasonRequestFailed || errors.Is(err, ErrResponseHeadTooLarge) {
			t.Errorf("%v: %s, want %s", err, got, ReasonRequestFailed)
		}
	}
}

// TestR_ARCH_038_TheHeadOfALinksAnswerIsBounded: a link between the installation's pods holds the same bound. About 1 MiB over loopback,
// milliseconds.
func TestR_ARCH_038_TheHeadOfALinksAnswerIsBounded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Long", strings.Repeat("v", 1<<20))
	}))
	t.Cleanup(srv.Close)
	resp, err := get(t, LinkClient(LinkOptions{}), srv.URL)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err == nil {
		t.Error("R-ARCH-038 an answer with a head of 1 MiB was read")
	}
}

// fields sets n header fields of about 144 bytes as HTTP/2 counts them (name, value and 32 bytes of overhead).
func fields(n int) func(http.Header) {
	return func(h http.Header) {
		for i := range n {
			h.Set(fmt.Sprintf("X-Field-%05d", i), strings.Repeat("v", 100))
		}
	}
}
