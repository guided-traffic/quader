package apk

import (
	"context"
	"net/http"
	"slices"
	"testing"
)

// TestR_APK_009_EveryChangeOfALivePackageMarksItsDirectory follows a package file through its upload, the trash and its restore: each
// write marks the file's architecture directory, the unit whose indexes the build renders again, and no other.
func TestR_APK_009_EveryChangeOfALivePackageMarksItsDirectory(t *testing.T) {
	h := newHost(t)
	ctx := context.Background()
	const x86, arm = "v3.25/main/x86_64", "v3.25/main/aarch64"
	if err := uploaded(x86, "hello", "1.0-r0", "x86_64")(h); err != nil {
		t.Fatal(err)
	}
	if err := uploaded(arm, "hello", "1.0-r0", "aarch64")(h); err != nil {
		t.Fatal(err)
	}
	path := x86 + "/" + FileName("hello", "1.0-r0")
	rq, err := h.NewRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, rq, "trash", path); err != nil {
		t.Fatal(err)
	}
	if err := h.Restore(ctx, nil, path); err != nil {
		t.Fatal(err)
	}
	if got, want := twinOf(h).changed, []string{x86, arm, x86, x86}; !slices.Equal(got, want) {
		t.Errorf("marked %v, want %v", got, want)
	}
}

// TestR_APK_011_TheKeyListNamesTheKeyFilesAndAKeyIsItsPEM reads -/keys/ and the file it names: one name per line, the PEM public key
// with its SHA-256 as the ETag, and 304 for a client that holds it.
func TestR_APK_011_TheKeyListNamesTheKeyFilesAndAKeyIsItsPEM(t *testing.T) {
	h := newHost(t)
	tw := twinOf(h)
	tw.keys = append(tw.keys, testKeyFile())
	tw.keys[1].Name = "alpine-local-00000000.rsa.pub"
	list, err := get(h, "-/keys/")
	if err != nil {
		t.Fatal(err)
	}
	if list.Code != http.StatusOK || list.Body.String() != testKeyName+"\nalpine-local-00000000.rsa.pub\n" {
		t.Fatalf("list = %d %q", list.Code, list.Body.String())
	}
	key, err := get(h, "-/keys/"+testKeyName)
	if err != nil {
		t.Fatal(err)
	}
	hdr := key.Header()
	if key.Code != http.StatusOK || hdr.Get("Content-Type") != KeyContentType || key.Body.String() != tw.keys[0].Public || hdr.Get("ETag") == "" {
		t.Fatalf("key = %d %v", key.Code, hdr)
	}
	again, err := h.Serve(context.Background(), http.MethodGet, "-/keys/"+testKeyName, nil, false, func(r *http.Request) {
		r.Header.Set("If-None-Match", hdr.Get("ETag"))
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.Code != http.StatusNotModified {
		t.Errorf("a key the client holds = %d, want 304", again.Code)
	}
}
