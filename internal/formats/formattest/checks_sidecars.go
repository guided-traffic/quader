package formattest

import (
	"bytes"
	"context"
	"crypto/md5"  //nolint:gosec // the checksum files of R-STOR-010 name MD5 and SHA-1 digests; nothing here relies on them for security
	"crypto/sha1" //nolint:gosec // see above
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// CheckSidecars is check 26 (storage.md R-STOR-010): a format that declares catalog.Facts.ChecksumSidecars answers a read of
// `<file>.sha256`, `.sha512`, `.sha1` and `.md5` with the digest Quader computed of the file, in lowercase hex as text/plain, and puts
// the checksum file at its file's coordinate, so that a caller who may read the file reads its checksums. A format that does not
// declare it gives no sidecar cases. In process, bytes, milliseconds; a format that opts in adds nothing but its cases.
const CheckSidecars Check = 26

// SidecarCase is one stored file whose checksum files check 26 reads through the format's routes, for a format whose protocol is its
// own (a format whose protocol is /files/ is answered by the generic layer and needs none).
type SidecarCase struct {
	Name string
	// Seed stores the file and whatever its route reads.
	Seed func(h *Host) error
	// Request is the escaped protocol path a client fetches the file at; the case reads Request plus each algorithm's suffix.
	Request string
	// File is the canonical path of the stored file, whose digests the answers must carry.
	File string
}

// sidecarSample is the file check 26 stores for a format whose protocol is /files/: tiny, as every case of the kit.
const sidecarSample = "kit/checksum/tool.bin"

// sidecars is check 26.
func (r *run) sidecars() {
	if !r.d.ChecksumSidecars {
		if len(r.fx.Sidecars) > 0 {
			r.failf("the fixture has %d sidecar cases and the format does not declare ChecksumSidecars: declare it, or drop the cases", len(r.fx.Sidecars))
		}
		return
	}
	r.sidecarCoordinates()
	if r.d.ProtocolBasePath == rawFilesProtocol {
		r.sidecarShared()
		return
	}
	if len(r.fx.Sidecars) == 0 {
		r.failf("the format declares ChecksumSidecars and has a protocol of its own (%s), and the fixture has no sidecar cases: give one per route that serves a file", r.d.ProtocolBasePath)
	}
	for _, c := range r.fx.Sidecars {
		r.sidecarCase(c)
	}
}

// rawFilesProtocol is the protocol base path of a format whose protocol is /files/ itself (the generic format, R-GENERIC-002).
const rawFilesProtocol = "/files/{project}/{key}/"

// sidecarCoordinates holds a checksum file to its file's coordinate: Classify says Content of it, with the file's package and
// version, for every content path the fixture names and the sample.
func (r *run) sidecarCoordinates() {
	paths := []string{sidecarSample}
	for _, p := range r.fx.Paths {
		if p.Want.Kind == formats.Content && !strings.HasSuffix(p.Path, "/") {
			paths = append(paths, p.Path)
		}
	}
	for _, p := range paths {
		file := r.f.Classify(formats.Path{Path: p})
		for _, alg := range sidecar.Algorithms {
			got := r.f.Classify(formats.Path{Path: p + alg.Suffix()})
			if got.Kind != formats.Content || got.Package != file.Package || got.Version != file.Version {
				r.failf("Classify(%q) = %+v; a checksum file is content at its file's coordinate %+v (R-STOR-010), so that whoever reads the file reads its checksums", p+alg.Suffix(), got, file)
			}
		}
	}
}

// sidecarShared runs the functions the generic layer answers /files/ with against a file the Host stored: the path splits back to the
// file, the answer is the file's digest in hex, an uploaded answer parses back to it, and one that differs is 409 checksum_mismatch.
func (r *run) sidecarShared() {
	h := r.host("")
	body := []byte("bytes of the checksum check")
	h.PutItem(sidecarSample, "application/octet-stream", body)
	stored := h.storedDigests(sidecarSample)
	want := independentDigests(body)
	for _, alg := range sidecar.Algorithms {
		file, got, ok := sidecar.Split(sidecarSample + alg.Suffix())
		if !ok || file != sidecarSample || got != alg {
			r.failf("sidecar.Split(%q) = %q, %q, %v", sidecarSample+alg.Suffix(), file, got, ok)
			continue
		}
		answer := sidecar.Body(alg, stored)
		if string(answer) != want[alg] {
			r.failf("the %s checksum of the stored file is %q, its content's is %q", alg, answer, want[alg])
		}
		parsed, err := sidecar.Parse(alg, file, append(answer, []byte("  tool.bin\n")...))
		if err != nil || hex.EncodeToString(parsed) != want[alg] {
			r.failf("an uploaded %s checksum in sha256sum's form parses to %x, %v", alg, parsed, err)
		}
		wrong := bytes.Repeat([]byte{0xab}, alg.Size())
		var e *errs.Error
		if err := sidecar.Mismatch(alg, file, wrong, stored.Of(alg), false); !errors.As(err, &e) || e.Code != errs.CodeChecksumMismatch {
			r.failf("a %s checksum that differs is refused with %v, not 409 checksum_mismatch", alg, err)
		}
	}
}

// sidecarCase reads the checksum files of one stored file through the format's routes.
func (r *run) sidecarCase(c SidecarCase) {
	for _, alg := range sidecar.Algorithms {
		h := r.host("")
		if c.Seed != nil {
			if err := c.Seed(h); err != nil {
				r.failf("sidecar case %q: the seed fails: %v", c.Name, err)
				return
			}
		}
		stored := h.storedDigests(c.File)
		if stored.SHA256 == nil {
			r.failf("sidecar case %q: the seed stores no file at %q", c.Name, c.File)
			return
		}
		resp, err := h.Serve(context.Background(), http.MethodGet, c.Request+alg.Suffix(), nil, false)
		if err != nil {
			r.failf("sidecar case %q (%s): %v", c.Name, alg, err)
			continue
		}
		if resp.Code != http.StatusOK || !strings.HasPrefix(resp.Result().Header.Get("Content-Type"), "text/plain") ||
			resp.Body.String() != string(sidecar.Body(alg, stored)) {
			r.failf("sidecar case %q: GET %s answers %d %q %q, want 200 text/plain %q", c.Name, c.Request+alg.Suffix(), resp.Code,
				resp.Result().Header.Get("Content-Type"), resp.Body.String(), sidecar.Body(alg, stored))
		}
	}
}

// storedDigests are the digests of the stored item at a path, the zero set for no item there.
func (h *Host) storedDigests(p string) sidecar.Digests {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec, ok := h.items[p]
	if !ok {
		return sidecar.Digests{}
	}
	d := rec.digests
	return sidecar.Digests{SHA256: d.SHA256, SHA512: d.SHA512, SHA1: d.SHA1, MD5: d.MD5}
}

// independentDigests computes the four digests of b in hex, apart from the Host.
func independentDigests(b []byte) map[sidecar.Algorithm]string {
	s256, s512, s1, m5 := sha256.Sum256(b), sha512.Sum512(b), sha1.Sum(b), md5.Sum(b) //nolint:gosec // see the imports
	return map[sidecar.Algorithm]string{
		sidecar.SHA256: hex.EncodeToString(s256[:]), sidecar.SHA512: hex.EncodeToString(s512[:]),
		sidecar.SHA1: hex.EncodeToString(s1[:]), sidecar.MD5: hex.EncodeToString(m5[:]),
	}
}
