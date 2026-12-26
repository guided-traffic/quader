package edge

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A file that is still arriving is answered by the rules of a stored one (R-REPO-026); 1,000 bytes in memory.

func TestR_REPO_026_WhatARequestAsksOfAnArrivingFile(t *testing.T) {
	const date = "Wed, 28 Oct 2026 09:14:03 GMT"
	for _, c := range []struct {
		name   string
		method string
		header [2]string
		ask    ArrivingAsk
		ok     bool
	}{
		{"the whole file", "GET", [2]string{}, ArrivingAsk{}, true},
		{"one range", "GET", [2]string{"Range", "bytes=10-19"}, ArrivingAsk{}, true},
		{"the last bytes", "GET", [2]string{"Range", "bytes=-512"}, ArrivingAsk{Suffix: 512}, true},
		{"several ranges", "GET", [2]string{"Range", "bytes=0-1,5-6"}, ArrivingAsk{}, false},
		{"the headers alone", "HEAD", [2]string{}, ArrivingAsk{}, false},
		{"a tag it has", "GET", [2]string{"If-None-Match", `"a"`}, ArrivingAsk{Tagged: true}, true},
		{"a tag it wants", "GET", [2]string{"If-Match", `"a"`}, ArrivingAsk{Tagged: true}, true},
		{"a range of a tag", "GET", [2]string{"If-Range", `"a"`}, ArrivingAsk{Tagged: true}, true},
		{"a range of a date", "GET", [2]string{"If-Range", date}, ArrivingAsk{}, false},
		{"changed since", "GET", [2]string{"If-Modified-Since", date}, ArrivingAsk{}, false},
		{"unchanged since", "GET", [2]string{"If-Unmodified-Since", date}, ArrivingAsk{}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, "/x", nil)
			if c.header[0] != "" {
				r.Header.Set(c.header[0], c.header[1])
			}
			if ask, ok := AsksArriving(r); ask != c.ask || ok != c.ok {
				t.Fatalf("%+v %v, want %+v %v", ask, ok, c.ask, c.ok)
			}
		})
	}
}

func TestR_REPO_026_AnArrivingFileIsAnsweredByTheRulesOfAStoredOne(t *testing.T) {
	it, body := stored()
	serve := func(o *opener, sha []byte, hdr ...string) (*httptest.ResponseRecorder, int, error) {
		r := httptest.NewRequest("GET", "/x", nil)
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		rec, served := httptest.NewRecorder(), 0
		f := ArrivingFile{Path: it.Path, MediaType: "text/plain", Size: it.Size, SHA256: sha}
		err := ServeArriving(rec, r, f, o.open, ServeOptions{Served: func() { served++ }})
		return rec, served, err
	}
	for _, c := range []struct {
		name          string
		sha           []byte
		hdr           []string
		status        int
		rng, etag     string
		bytes, served int
	}{
		{"whole", nil, nil, 200, "", "", 1000, 1},
		{"a part from the first byte", nil, []string{"Range", "bytes=0-99"}, 206, "bytes 0-99/1000", "", 100, 1},
		{"a part from the middle", it.Digest[:], []string{"Range", "bytes=100-"}, 206, "bytes 100-999/1000", it.ETag(), 900, 0},
		{"a part behind the end", nil, []string{"Range", "bytes=1000-"}, 416, "bytes */1000", "", -1, 0},
		{"a tag it has", it.Digest[:], []string{"If-None-Match", it.ETag()}, 304, "", it.ETag(), 0, 0},
		{"a range of another tag", it.Digest[:], []string{"Range", "bytes=0-99", "If-Range", `"b"`}, 200, "", it.ETag(), 1000, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec, served, err := serve(&opener{body: body}, c.sha, c.hdr...)
			h := rec.Header()
			if err != nil || rec.Code != c.status || h.Get("Content-Range") != c.rng || h.Get("ETag") != c.etag || served != c.served {
				t.Fatalf("%v, %d, Content-Range %q, ETag %q, counted %d times; want %+v", err, rec.Code, h.Get("Content-Range"), h.Get("ETag"), served, c)
			}
			if c.bytes >= 0 && rec.Body.Len() != c.bytes {
				t.Fatalf("%d bytes, want %d", rec.Body.Len(), c.bytes)
			}
			if h.Get("Last-Modified") != "" || h.Get("Repr-Digest") != "" {
				t.Fatal("the answer names a time or digests the file has only once it is stored")
			}
		})
	}
	t.Run("a file refused before its first byte is the caller's to answer", func(t *testing.T) {
		refused := errors.New("refused")
		rec, served, err := serve(&opener{err: refused}, nil)
		if !errors.Is(err, refused) || rec.Body.Len() != 0 || served != 0 {
			t.Fatalf("%v, %d bytes written, counted %d times", err, rec.Body.Len(), served)
		}
	})
	t.Run("a file refused after its first byte is cut", func(t *testing.T) {
		defer func() {
			if p := recover(); p != http.ErrAbortHandler { //nolint:errorlint // a panic value
				t.Fatalf("ended with %v, want the response aborted", p)
			}
		}()
		_, _, _ = serve(&opener{body: body, failAt: 500}, nil)
		t.Fatal("the answer ended as if it were whole")
	})
}
