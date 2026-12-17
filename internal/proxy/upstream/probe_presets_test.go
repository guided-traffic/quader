package upstream

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// presetHost is the host of the test format presetfmt's one preset, dialed at a loopback stub (the test certificate is valid for it).
const presetHost = "example.com"

// presetProbePath is that preset's probe, shaped as Ollama's (formats/ollama.md Q-REPO-629).
const presetProbePath = "v2/library/all-minilm/manifests/latest"

// ollamaManifest has the shape and the size of the manifest registry.ollama.ai answers for all-minilm:latest [V-live 2026-12-17]:
// 707 bytes of a Docker manifest whose layers are Ollama's.
const ollamaManifest = `{"schemaVersion":2,"mediaType":"application/vnd.docker.distribution.manifest.v2+json",` +
	`"config":{"mediaType":"application/vnd.docker.container.image.v1+json","digest":"sha256:` + hex64a + `","size":407},` +
	`"layers":[{"mediaType":"application/vnd.ollama.image.model","digest":"sha256:` + hex64b + `","size":45949216},` +
	`{"mediaType":"application/vnd.ollama.image.license","digest":"sha256:` + hex64c + `","size":11357},` +
	`{"mediaType":"application/vnd.ollama.image.params","digest":"sha256:` + hex64d + `","size":16}]}`

const (
	hex64a = "1111111111111111111111111111111111111111111111111111111111111111"
	hex64b = "2222222222222222222222222222222222222222222222222222222222222222"
	hex64c = "3333333333333333333333333333333333333333333333333333333333333333"
	hex64d = "4444444444444444444444444444444444444444444444444444444444444444"
)

// TestR_REPO_062_APresetsTestAsksWhatItsRegistryAnswers: a registry that answers the format's probe resource with 404, as
// registry.ollama.ai answers /v2/, passes the test of its preset, which asks the preset's probe, a model's manifest; the same
// registry under any other URL asks the format's and fails the stage Format with probe_not_found (R-REPO-024). Milliseconds; the
// stub's answers are a few hundred bytes.
func TestR_REPO_062_APresetsTestAsksWhatItsRegistryAnswers(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+presetProbePath {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("404 page not found\n"))
			return
		}
		w.Header().Set("Content-Type", "application/vnd.docker.distribution.manifest.v2+json")
		_, _ = w.Write([]byte(ollamaManifest))
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{
		servers: []*httptest.Server{srv},
		factory: factoryWith(t, map[string]string{net.JoinHostPort(presetHost, "443"): srv.Listener.Addr().String()}, srv),
	})
	t.Run("R-REPO-062 the preset's URL asks the preset's probe and passes", func(t *testing.T) {
		res := f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{Format: "presetfmt", Settings: settings("https://"+presetHost+"/", repository.AuthNone)}, nil)
		wantPassed(t, res)
		fm := stageOf(t, res, "format")
		if factOf(fm, "probePath") != presetProbePath || factOf(fm, "contentType") != "application/vnd.docker.distribution.manifest.v2+json" {
			t.Fatalf("the stage Format: %+v", fm)
		}
	})
	t.Run("R-REPO-024 another URL of the same registry asks the format's probe and fails at Format", func(t *testing.T) {
		res := f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{Format: "presetfmt", Settings: settings(srv.URL+"/", repository.AuthNone)}, nil)
		if fm := wantFailure(t, res, "format", ReasonProbeNotFound); factOf(fm, "probePath") != "v2/" {
			t.Fatalf("the stage Format: %+v", fm)
		}
	})
}

// TestR_REPO_064_AChallengedAnswerIsTheRegistrysWhateverItsPage: a registry whose /v2/ answers 401 with a Bearer challenge and a
// text/html body, as Quay's does, passes the test without a credential: the challenge is the registry's API, and the format's hint
// does not read the page. A 200 page at /v2/ still gives the hint (ADR-329). Milliseconds; bytes.
func TestR_REPO_064_AChallengedAnswerIsTheRegistrysWhateverItsPage(t *testing.T) {
	var site bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if site {
			_, _ = w.Write([]byte("<!doctype html><title>Welcome</title>"))
			return
		}
		w.Header().Set("Www-Authenticate", `Bearer realm="https://`+r.Host+`/v2/auth",service="registry.test"`)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("true"))
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	unsaved := func() repository.UnsavedProbe {
		return repository.UnsavedProbe{Format: "hintregistryfmt", Settings: settings(srv.URL+"/", repository.AuthNone)}
	}

	res := f.clients.TestUnsaved(t.Context(), unsaved(), nil)
	wantPassed(t, res)
	if c := stageOf(t, res, "credential"); factOf(c, "tokenService") == "" {
		t.Fatalf("the stage Credential names no token service: %+v", c)
	}

	site = true
	wantFailure(t, f.clients.TestUnsaved(t.Context(), unsaved(), nil), "format", "hintfmt_api_expected")
}
