package config

import "testing"

func TestAPISection(t *testing.T) {
	load := func(extra ...string) (*Loaded, error) {
		return Load(Options{Environ: servableEnv(extra...), Command: CommandServe, ReadFile: fakeFS(nil)})
	}
	t.Run("R-API-010 R-API-014 R-API-016 R-API-017 the defaults of the specification", func(t *testing.T) {
		l, err := load()
		if err != nil {
			t.Fatal(err)
		}
		a := l.Config.API
		if a.PageSizeDefault != 50 || a.PageSizeMax != 500 || a.IdempotencyRetention.Hours() != 24 ||
			a.MaxRequestBodyBytes != MiB || a.MaxConfigurationBodyBytes != 4*MiB || len(a.CORS.AllowedOrigins) != 0 {
			t.Fatalf("%+v", a)
		}
		rl := a.RateLimits
		if !rl.Enabled || rl.ExemptAdmins ||
			rl.Read.RequestsPerSecond != 50 || rl.Read.Burst != 200 ||
			rl.Write.RequestsPerSecond != 10 || rl.Write.Burst != 50 ||
			rl.Anonymous.RequestsPerSecond != 5 || rl.Anonymous.Burst != 20 ||
			rl.PackageWrite.RequestsPerSecond != 10 || rl.PackageWrite.Burst != 1600 {
			t.Fatalf("%+v", rl)
		}
	})
	t.Run("R-API-016 the default burst of package_write holds a hundred pushes of an image on four platforms at once", func(t *testing.T) {
		l, err := load()
		if err != nil {
			t.Fatal(err)
		}
		// R-LIM-005: the class counts what publishes, a manifest per platform and the index, whatever the number of layers.
		const pushes, platforms = 100, 4
		if b := l.Config.API.RateLimits.PackageWrite.Burst; b < pushes*(platforms+1) {
			t.Fatalf("the burst %d does not hold %d pushes of an index of %d platforms", b, pushes, platforms)
		}
	})
	t.Run("R-API-018 allowed_origins must be exact origins", func(t *testing.T) {
		_, err := load(`QUADER_API_CORS_ALLOWED_ORIGINS=["https://ok.example","*","https://x.example/path","ftp://x"]`)
		msgs := issuesOf(t, err)
		if len(msgs) != 3 {
			t.Fatalf("%d issues: %v", len(msgs), msgs)
		}
		containsAll(t, msgs, "api.cors.allowed_origins")
	})
	t.Run("R-API-017 handler_timeout is 25 s by default and at least a second", func(t *testing.T) {
		l, err := load()
		if err != nil {
			t.Fatal(err)
		}
		if d := l.Config.API.HandlerTimeout; d.Seconds() != 25 {
			t.Fatalf("handler_timeout %s", d)
		}
		_, err = load("QUADER_API_HANDLER_TIMEOUT=500ms")
		containsAll(t, issuesOf(t, err), "api.handler_timeout")
	})
	t.Run("R-API-010 page_size_default must not exceed page_size_max", func(t *testing.T) {
		_, err := load("QUADER_API_PAGE_SIZE_DEFAULT=600")
		containsAll(t, issuesOf(t, err), "api.page_size_default")
	})
}
