package gostub

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"

	"golang.org/x/mod/sumdb"
	"golang.org/x/mod/sumdb/dirhash"
	"golang.org/x/mod/sumdb/note"
)

// The stub's checksum database (formats/go.md R-GO-012, R-GO-014): a test database of x/mod (sumdb.TestServer) at SumHost, signed with
// a key the test makes, whose records are the h1: hashes of the stub's own modules. Nothing reaches sum.golang.org.
//
//	GET https://sum.go.localhost/latest, /lookup/<emodule>@<ever>, /tile/…  ─▶ the database
//	GET https://sum.go.localhost/tampered/…                                ─▶ the same answers, each note's signature broken
//	GET https://sum.go.localhost/down/…                                    ─▶ 503, a database that cannot be reached
//
// A version with NotInSumDB is absent from the database (404); one with SumLie is recorded with the hashes of other files, as a database
// that disagrees with the proxy.

// SumHost is the host of the stub's checksum database.
const SumHost = "sum.go.localhost"

// Kinds of the counted requests of the database.
const (
	KindSumLatest = "sumdb-latest"
	KindSumLookup = "sumdb-lookup"
	KindSumTile   = "sumdb-tile"
)

// The prefixes of the database's misbehaving copies.
const (
	sumTampered = "/tampered"
	sumDown     = "/down"
)

// EnableSumDB serves the checksum database signed with the signer key (note.GenerateKey's first value): its records are the stub's
// modules as they are set when a version is first looked up.
func (s *Server) EnableSumDB(signer string) {
	s.mu.Lock()
	s.sumdb = sumdb.NewServer(sumdb.NewTestServer(signer, s.gosum))
	s.mu.Unlock()
}

// GenerateSumDB makes a key of the database name, serves the database signed with it (EnableSumDB) and returns its verifier, the value
// a go command's GOSUMDB names the database with; the control API answers it (control.go).
func (s *Server) GenerateSumDB(name string) (verifier string, err error) {
	signer, verifier, err := note.GenerateKey(rand.Reader, name)
	if err != nil {
		return "", err
	}
	s.EnableSumDB(signer)
	s.mu.Lock()
	s.verifier = verifier
	s.mu.Unlock()
	return verifier, nil
}

// SumURL is the URL of the stub's database: "https://sum.go.localhost:<port>/".
func (r *Running) SumURL() string { return "https://" + net.JoinHostPort(r.s.sumHost, r.port) + "/" }

// TamperedSumURL is the URL of a copy of the database whose notes do not verify.
func (r *Running) TamperedSumURL() string {
	return r.SumURL() + strings.TrimPrefix(sumTampered, "/") + "/"
}

// DownSumURL is the URL of a database that answers 503 to every request.
func (r *Running) DownSumURL() string { return r.SumURL() + strings.TrimPrefix(sumDown, "/") + "/" }

// SumHashes are the h1: hashes of a version's files and of its go.mod, as the database records them for a version without SumLie.
func SumHashes(path, v string) (zipHash, modHash string) {
	return hashZip(Zip(path, v)), hash1("go.mod", Mod(path))
}

// hashZip is dirhash.HashZip of a zip in memory: every entry counts, a folder's as an empty file.
func hashZip(data []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		panic(err)
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	h, err := dirhash.Hash1(slices.Collect(maps.Keys(files)), func(name string) (io.ReadCloser, error) { return files[name].Open() })
	if err != nil {
		panic(err)
	}
	return h
}

func hash1(name string, data []byte) string {
	h, err := dirhash.Hash1([]string{name}, func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil })
	if err != nil {
		panic(err)
	}
	return h
}

// gosum is the database's record of a version: its two go.sum lines, os.ErrNotExist for a version it does not hold.
func (s *Server) gosum(path, v string) ([]byte, error) {
	s.mu.Lock()
	m, found := s.modules[path]
	s.mu.Unlock()
	x, ok := versionOf(m, v)
	if !found || m.Status != 0 || !ok || x.NotInSumDB {
		return nil, os.ErrNotExist
	}
	zipHash, modHash := hashZip(ZipOf(path, x)), hash1("go.mod", Mod(path))
	if x.SumLie {
		lie := append(Mod(path), "// other bytes\n"...)
		zipHash, modHash = hash1(path+"@"+v+"/go.mod", lie), hash1("go.mod", lie)
	}
	return []byte(path + " " + v + " " + zipHash + "\n" + path + " " + v + "/go.mod " + modHash + "\n"), nil
}

// sumKind is the counted kind of a path of the database.
func sumKind(p string) string {
	p = strings.TrimPrefix(strings.TrimPrefix(p, sumTampered), sumDown)
	switch {
	case p == "/latest":
		return KindSumLatest
	case strings.HasPrefix(p, "/lookup/"):
		return KindSumLookup
	case strings.HasPrefix(p, "/tile/"):
		return KindSumTile
	}
	return "other"
}

// serveSumDB answers a request of SumHost.
func (s *Server) serveSumDB(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	db := s.sumdb
	s.mu.Unlock()
	p := r.URL.Path
	switch {
	case db == nil:
		text(w, r, http.StatusNotFound, "not found")
		return
	case strings.HasPrefix(p, sumDown+"/"):
		text(w, r, http.StatusServiceUnavailable, "the checksum database is down")
		return
	}
	tampered := strings.HasPrefix(p, sumTampered+"/")
	if !tampered {
		db.ServeHTTP(w, r)
		return
	}
	r2 := r.Clone(r.Context())
	r2.URL.Path = strings.TrimPrefix(p, sumTampered)
	rec := httptest.NewRecorder()
	db.ServeHTTP(rec, r2)
	b := rec.Body.Bytes()
	if rec.Code == http.StatusOK && !strings.HasPrefix(r2.URL.Path, "/tile/") {
		b = breakSignature(b)
	}
	for k, vs := range rec.Header() {
		w.Header()[k] = vs
	}
	w.WriteHeader(rec.Code)
	if r.Method != http.MethodHead {
		_, _ = w.Write(b)
	}
}

// breakSignature changes one byte of the base64 of every signature line of a signed note (`— <name> <base64>`), so that the line
// still names the key and no longer verifies.
func breakSignature(b []byte) []byte {
	lines := bytes.Split(b, []byte("\n"))
	for i, l := range lines {
		if !bytes.HasPrefix(l, []byte("— ")) || len(l) < 16 {
			continue
		}
		l = bytes.Clone(l)
		j := len(l) - 8
		if l[j] == 'A' {
			l[j] = 'B'
		} else {
			l[j] = 'A'
		}
		lines[i] = l
	}
	return bytes.Join(lines, []byte("\n"))
}
