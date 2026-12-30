package terraform

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// arrivingBody is an upstream's body in parts: before runs ahead of every part but the first, and end is what follows the last, io.EOF
// when nil.
type arrivingBody struct {
	parts  [][]byte
	before func()
	end    error
	next   int
}

func (b *arrivingBody) Read(p []byte) (int, error) {
	if b.next == len(b.parts) {
		if b.end != nil {
			return 0, b.end
		}
		return 0, io.EOF
	}
	if b.next > 0 && b.before != nil {
		b.before()
	}
	n := copy(p, b.parts[b.next])
	if b.parts[b.next] = b.parts[b.next][n:]; len(b.parts[b.next]) == 0 {
		b.next++
	}
	return n, nil
}

func (*arrivingBody) Close() error { return nil }

// halves cuts b in two.
func halves(b []byte) [][]byte { return [][]byte{b[:len(b)/2], b[len(b)/2:]} }

var transferPath = formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz)}

// TestR_CUR_034_ATransferThatBreaksOffIsNoRefusalOfTheArchive: every rewrite of a module archive hands the failure of the body it reads on
// as it came, a connection that ended before the announced length included: nothing of it says that Quader refused the archive or that
// the archive is no archive. Microseconds; archives under 1 KiB.
func TestR_CUR_034_ATransferThatBreaksOffIsNoRefusalOfTheArchive(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	var pack bytes.Buffer
	writePkt(&pack, "packfile\n")
	writePkt(&pack, "\x01PACK\x00\x00")
	transcoded := func(packed string) func(io.ReadCloser) (io.ReadCloser, error) {
		return func(body io.ReadCloser) (io.ReadCloser, error) {
			return transcodeArchive(nil, body, packing{packed: packed}, Format{}.Descriptor().Limits, transferPath), nil
		}
	}
	for _, tc := range []struct {
		name    string
		half    []byte
		rewrite func(io.ReadCloser) (io.ReadCloser, error)
	}{
		{"without its top directory", halves(githubArchive())[0], func(body io.ReadCloser) (io.ReadCloser, error) {
			return stripTopDirectory(nil, body, Format{}.Descriptor().Limits, transferPath, nil), nil
		}},
		{"a tar.bz2", halves(fixture("module.tar.bz2"))[0], transcoded(packedBzip2)},
		{"a tar.xz before its first block", []byte("\xfd7zXZ"), transcoded(packedXz)},
		{"a Git commit", pack.Bytes(), func(body io.ReadCloser) (io.ReadCloser, error) {
			req, err := gitRequest(t.Context(), moduleSource{URL: "https://git.example.com/net"}, fetchRequest(commit))
			if err != nil {
				return nil, err
			}
			resp := &http.Response{Body: body, Header: http.Header{}}
			err = acceptGitPack(transferPath, req, resp)
			return resp.Body, err
		}},
	} {
		for _, end := range []error{errors.New("connection reset by peer"), io.ErrUnexpectedEOF} {
			r, err := tc.rewrite(&arrivingBody{parts: [][]byte{bytes.Clone(tc.half)}, end: end})
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			_, err = io.Copy(io.Discard, r)
			if _, typed := errs.As(err); typed || !errors.Is(err, end) {
				t.Errorf("%s, %v: the reader answers %v, want the transfer's own failure", tc.name, end, err)
			}
			if refusal, ok := errs.RefusalOf(err); ok {
				t.Errorf("%s, %v: a refusal of Quader's: %s", tc.name, end, refusal.Detail)
			}
		}
	}
}
