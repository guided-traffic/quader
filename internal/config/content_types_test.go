package config

import "testing"

// TestR_OPS_034_AnOverrideIsASuffixAndAMediaType: content_types.overrides is empty by default, takes a dotted suffix and a media type,
// and stops the start for anything else.
func TestR_OPS_034_AnOverrideIsASuffixAndAMediaType(t *testing.T) {
	load := func(extra ...string) (*Loaded, error) {
		return Load(Options{Environ: servableEnv(extra...), Command: CommandServe, ReadFile: fakeFS(nil)})
	}
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(l.Config.ContentTypes.Overrides); n != 0 {
		t.Fatalf("%d overrides by default", n)
	}
	l, err = load(`QUADER_CONTENT_TYPES_OVERRIDES={".sbom.json":"application/json"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Config.ContentTypes.Overrides[".sbom.json"]; got != "application/json" {
		t.Fatalf("override %q", got)
	}
	_, err = load(`QUADER_CONTENT_TYPES_OVERRIDES={"json":"application/json",".a/b":"text/plain",".x":"not a type"}`)
	msgs := issuesOf(t, err)
	if len(msgs) != 3 {
		t.Fatalf("%d issues: %v", len(msgs), msgs)
	}
	containsAll(t, msgs, "content_types.overrides")
}
