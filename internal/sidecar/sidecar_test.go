package sidecar

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_010_Split: a checksum file's path names its file and the algorithm; a bare suffix, a folder and other names are none.
// Strings only, milliseconds.
func TestR_STOR_010_Split(t *testing.T) {
	for _, tc := range []struct {
		in   string
		file string
		alg  Algorithm
		ok   bool
	}{
		{"tools/w.bin.sha256", "tools/w.bin", SHA256, true},
		{"tools/w.bin.sha512", "tools/w.bin", SHA512, true},
		{"w.jar.sha1", "w.jar", SHA1, true},
		{"w.jar.md5", "w.jar", MD5, true},
		{"w.jar.sha1.md5", "w.jar.sha1", MD5, true},
		{".sha1", "", "", false},
		{"dir/.md5", "", "", false},
		{"w.jar.sha1/", "", "", false},
		{"w.jar.SHA1", "", "", false},
		{"w.jar.sha384", "", "", false},
		{"w.jar", "", "", false},
	} {
		file, alg, ok := Split(tc.in)
		if file != tc.file || alg != tc.alg || ok != tc.ok {
			t.Errorf("Split(%q) = %q, %q, %v; want %q, %q, %v", tc.in, file, alg, ok, tc.file, tc.alg, tc.ok)
		}
	}
}

// TestR_STOR_010_Parse: the first word is the digest in hex of the algorithm's length, upper or lower case, with sha256sum's file
// name after it; anything else is 400 checksum_invalid naming the file and the algorithm.
func TestR_STOR_010_Parse(t *testing.T) {
	sha1hex := "da39a3ee5e6b4b0d3255bfef95601890afd80709"
	for _, body := range []string{sha1hex, sha1hex + "\n", strings.ToUpper(sha1hex), sha1hex + "  w.jar\n", "  " + sha1hex} {
		got, err := Parse(SHA1, "w.jar", []byte(body))
		if err != nil || len(got) != 20 || got[0] != 0xda {
			t.Errorf("Parse(%q) = %x, %v", body, got, err)
		}
	}
	for _, body := range []string{"", "   ", sha1hex[:39], sha1hex + "0", "zz" + sha1hex[2:], "sha1:" + sha1hex} {
		_, err := Parse(SHA1, "w.jar", []byte(body))
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != errs.CodeChecksumInvalid || e.Kind != errs.Invalid || !strings.Contains(e.Detail, "w.jar") {
			t.Errorf("Parse(%q) = %v, want 400 checksum_invalid", body, err)
		}
	}
}

// TestR_STOR_010_Answers: the answer is the lowercase hex of the digest and nothing else; a mismatch is 409 with both digests; the
// bound of pending declarations is 429 with its Retry-After.
func TestR_STOR_010_Answers(t *testing.T) {
	d := Digests{SHA1: bytes.Repeat([]byte{0xAB}, 20), MD5: bytes.Repeat([]byte{0x01}, 16)}
	if got := string(Body(SHA1, d)); got != strings.Repeat("ab", 20) {
		t.Errorf("Body = %q", got)
	}
	if d.With(SHA256, []byte{1}).Of(SHA256)[0] != 1 || d.Of(SHA512) != nil {
		t.Error("With and Of disagree")
	}
	for _, alg := range Algorithms {
		if alg.Size() == 0 || Algorithm("crc32").Size() != 0 {
			t.Errorf("%s has no size", alg)
		}
	}
	var e *errs.Error
	err := Mismatch(MD5, "w.jar", bytes.Repeat([]byte{2}, 16), d.MD5, true)
	if !errors.As(err, &e) || e.Code != errs.CodeChecksumMismatch || e.Kind != errs.Conflict ||
		e.Extensions["declared"] != strings.Repeat("02", 16) || e.Extensions["computed"] != strings.Repeat("01", 16) ||
		e.Extensions["path"] != "w.jar" || e.Extensions["algorithm"] != "md5" || !strings.Contains(e.Detail, "before the file") {
		t.Errorf("Mismatch = %+v", err)
	}
	err = PendingLimit("w.jar", 90*time.Second)
	if !errors.As(err, &e) || e.Code != errs.CodePendingChecksumsLimit || e.RetryAfter != 90*time.Second || e.Extensions["limit"] != MaxPending {
		t.Errorf("PendingLimit = %+v", err)
	}
}
