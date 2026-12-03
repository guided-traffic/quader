package webui

import (
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// slottedFS is a build whose documents hold the head slot, as web/src/index.html does.
func slottedFS() fstest.MapFS {
	m := builtFS()
	for _, l := range []string{"en", "de"} {
		m[l+"/index.html"].Data = []byte(strings.Replace(string(m[l+"/index.html"].Data), "<head>", "<head>"+HeadSlot, 1))
	}
	return m
}

func TestR_UI_213_EveryDocumentNamesItsBuild(t *testing.T) {
	t.Run("a build is named by its files and their contents", func(t *testing.T) {
		build := BuildOf(slottedFS())
		if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(build) {
			t.Fatalf("BuildOf = %q, want 16 hexadecimal characters", build)
		}
		if again := BuildOf(slottedFS()); again != build {
			t.Fatalf("the same tree is named %q and %q", build, again)
		}
		// A translation changes a file's content and keeps its hashed name (hashed.go): another build all the same.
		translated := slottedFS()
		translated["de/main-ABCD1234.js"].Data = []byte("console.log(2)")
		if BuildOf(translated) == build {
			t.Fatal("a changed translation keeps the build's name")
		}
	})

	t.Run("a binary without the web build names none", func(t *testing.T) {
		placeholder := fstest.MapFS{"index.html": {Data: []byte(`<style nonce="QUADER_CSP_NONCE"></style>`)}}
		if got := BuildOf(placeholder); got != "" {
			t.Fatalf("BuildOf(placeholder) = %q", got)
		}
		if got := BuildOf(nil); got != "" {
			t.Fatalf("BuildOf(nil) = %q", got)
		}
	})

	t.Run("every document carries the build in its head, the files do not", func(t *testing.T) {
		h := newHandler(t, slottedFS(), func(o *Options) { o.Build = "0123456789abcdef" })
		for _, target := range []string{"/ui/en/", "/ui/de/projects/acme/repositories"} {
			body := do(h, "GET", target).Body.String()
			if !strings.Contains(body, `<head><meta name="quader-build" content="0123456789abcdef">`) {
				t.Fatalf("%s: no build in the head: %s", target, body)
			}
		}
		if body := do(h, "GET", "/ui/en/main-ABCD1234.js").Body.String(); body != "console.log(1)" {
			t.Fatalf("a script was changed: %q", body)
		}
	})

	t.Run("without a build the slot stays the comment it is", func(t *testing.T) {
		body := do(newHandler(t, slottedFS(), nil), "GET", "/ui/en/").Body.String()
		if strings.Contains(body, BuildMeta) || !strings.Contains(body, HeadSlot) {
			t.Fatalf("%s", body)
		}
	})
}
