package cargo

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// remoteHost is a remote repository over the fake upstream, with the twin as its data port.
func remoteHost(up *formattest.MemRemote) *formattest.Host {
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	return formattest.NewHost(New(), o)
}

// twinOf is the twin a host's data port is.
func twinOf(t *testing.T, h *formattest.Host) *twin {
	t.Helper()
	tw, ok := h.FormatData(ID).(*twin)
	if !ok {
		t.Fatal("the host's data port is no twin")
	}
	return tw
}

// TestR_CARGO_015_ACrateIsAddressedByTheUpstreamsDl: config.json is read into its dl, its api and its auth-required, and a .crate's
// address is dl expanded as Cargo expands it: crates.io's dl without a marker gets /{crate}/{version}/download, a template with markers
// takes the name, the version, the prefixes in their case and in lower case and the line's cksum. Unit, documents of a few bytes.
func TestR_CARGO_015_ACrateIsAddressedByTheUpstreamsDl(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	for _, c := range []struct {
		name, config, crate, version, want, api string
		auth                                    bool
	}{
		{
			name: "crates.io", config: `{"dl":"https://static.crates.io/crates","api":"https://crates.io/"}`, crate: "log", version: "0.4.35",
			want: "https://static.crates.io/crates/log/0.4.35/download", api: "https://crates.io",
		},
		{
			name: "every marker", config: `{"dl":"https://dl.example.com/{prefix}/{lowerprefix}/{crate}-{version}.crate?sum={sha256-checksum}","auth-required":true}`,
			crate: "Acme_Core", version: "1.0.0+build.7", auth: true,
			want: "https://dl.example.com/Ac/me/ac/me/Acme_Core-1.0.0+build.7.crate?sum=" + sum,
		},
		{
			name: "another Quader", config: `{"dl":"https://q.example.com/api/cargo/acme/all/crates/{crate}/{crate}-{version}.crate","api":"https://q.example.com/api/cargo/acme/all","auth-required":true}`,
			crate: "a", version: "0.1.0", auth: true, want: "https://q.example.com/api/cargo/acme/all/crates/a/a-0.1.0.crate",
			api: "https://q.example.com/api/cargo/acme/all",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := parseConfig([]byte(c.config))
			if err != nil {
				t.Fatal(err)
			}
			if got := expandDL(cfg.dl, c.crate, c.version, sum); got != c.want {
				t.Errorf("the address is %s, want %s", got, c.want)
			}
			if api := ""; cfg.api != nil {
				if api = cfg.api.String(); api != c.api {
					t.Errorf("the api is %s, want %s", api, c.api)
				}
			} else if c.api != "" {
				t.Errorf("no api, want %s", c.api)
			}
			if cfg.authRequired != c.auth {
				t.Errorf("auth-required %v, want %v", cfg.authRequired, c.auth)
			}
		})
	}
	t.Run("the request of a .crate", func(t *testing.T) {
		up, _ := url.Parse(kitUpstream)
		cfg, _ := parseConfig(kitConfig)
		req, err := remoteAdapter{}.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: up, Discovery: cfg},
			formats.Path{Path: names.CratePath(kitCrate, kitKept)}, "")
		if err != nil || req.URL.String() != "https://static.kit.test/crates/kit-core/1.2.0/download" {
			t.Fatalf("the request is %v, %v", req, err)
		}
		req, err = remoteAdapter{}.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: up},
			formats.Path{Path: names.IndexPath(kitCrate)}, "")
		if err != nil || req.URL.String() != "https://index.kit.test/ki/t-/kit-core" {
			t.Fatalf("the request of the index file is %v, %v", req, err)
		}
	})
}

// TestR_CARGO_016_AnUnreadableLineCostsOnlyItsVersion: a fetched index file keeps every line that is one of the crate, with a version
// and a SHA-256 as its cksum; a line that is not is left out alone, and only a file of which no line is read answers 502, so the stored
// file stays. Unit, files of a few hundred bytes.
func TestR_CARGO_016_AnUnreadableLineCostsOnlyItsVersion(t *testing.T) {
	good := cargotest.Line(kitCrate, kitKept, kitCrateFile(kitKept), false)
	with := func(bad []byte) []byte { return append(append([]byte{}, bad...), good...) }
	for _, c := range []struct {
		name string
		doc  []byte
		want []string // the versions read; nil with a 502
		ok   bool
	}{
		{
			"two lines", append(append([]byte{}, good...), cargotest.Line("Kit-Core", kitRefused, kitCrateFile(kitRefused), true)...),
			[]string{kitKept, kitRefused},
			true,
		},
		{"no line", nil, nil, true},
		{"a line of another crate", with(cargotest.Line("kit-other", "1.0.0", kitCrateFile("1.0.0"), false)), []string{kitKept}, true},
		{"the other spelling", with(cargotest.Line("kit_core", "1.0.0", kitCrateFile("1.0.0"), false)), []string{kitKept}, true},
		{"no version", with(bytes.Replace(good, []byte(`"1.2.0"`), []byte(`"1.2"`), 1)), []string{kitKept}, true},
		{"no SHA-256", with(bytes.Replace(good, []byte(`"cksum":"`), []byte(`"cksum":"x`), 1)), []string{kitKept}, true},
		{"no JSON", append(append([]byte{}, good...), []byte("<html>\n")...), []string{kitKept}, true},
		// As Cargo reads a line: a member by its exact name, one named twice not at all (Q-CARGO-740).
		{"a member named twice", with(bytes.Replace(good, []byte(`"vers":"1.2.0"`), []byte(`"vers":"9.0.0","vers":"1.1.0"`), 1)), []string{kitKept}, true},
		{"another spelling of a member", bytes.Replace(good, []byte(`"vers":"1.2.0"`), []byte(`"vers":"2.0.0","Vers":"1.0.0"`), 1), []string{"2.0.0"}, true},
		{"no line read", []byte("<html>\n<body>\n"), nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			prep, err := remoteAdapter{}.PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: names.IndexPath(kitCrate)}, "",
				bytes.NewReader(c.doc), int64(len(c.doc)))
			if e, _ := errs.As(err); c.ok != (err == nil) || err != nil && e.Kind != errs.UpstreamFailed {
				t.Fatalf("PrepareFill: %v, want ok %v or a 502", err, c.ok)
			}
			var got []string
			if fill, ok := prep.Data.(indexFill); ok {
				for _, l := range fill.lines {
					got = append(got, l.vers)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("versions read %v, want %v", got, c.want)
			}
		})
	}
}

// TestR_CARGO_016_HeldLinesStayInTheIndexFile: a remote serves the upstream's lines as they came and appends the line of a version it
// holds that the upstream no longer lists (R-REPO-079); a version of the other spelling is not appended. A fill that lists a held version
// yanked records the yank on its row, and the next fill that lists it unyanked clears it; a fill older than the stored file changes
// nothing. In-memory host, lines of a few hundred bytes.
func TestR_CARGO_016_HeldLinesStayInTheIndexFile(t *testing.T) {
	ctx := context.Background()
	h := remoteHost(kitRemote(kitKept))
	tw := twinOf(t, h)
	held := cargotest.Line(kitCrate, kitRefused, kitCrateFile(kitRefused), false)
	if err := holdRefused(h); err != nil {
		t.Fatal(err)
	}
	other := heldRow(h.Ref().ID, "0.1.0", cargotest.Line("kit_core", "0.1.0", kitCrateFile("0.1.0"), false))
	other.Name = "kit_core"
	if err := tw.PutVersion(ctx, nil, other); err != nil {
		t.Fatal(err)
	}
	r, err := h.Serve(ctx, http.MethodGet, names.IndexPath(kitCrate), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	want := string(cargotest.Line(kitCrate, kitKept, kitCrateFile(kitKept), false)) + string(held)
	if r.Code != http.StatusOK || r.Body.String() != want {
		t.Fatalf("the index file: %d\n%s\nwant\n%s", r.Code, r.Body.String(), want)
	}

	fill := func(yanked bool, fetched, stored time.Time) {
		t.Helper()
		doc := cargotest.Line(kitCrate, kitRefused, kitCrateFile(kitRefused), yanked)
		ra := remoteAdapter{}
		p := formats.Path{Path: names.IndexPath(kitCrate)}
		prep, err := ra.PrepareFill(ctx, formats.RemoteContext{}, p, "", bytes.NewReader(doc), int64(len(doc)))
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			_, err := ra.OnFill(ctx, tx, formats.FillEvent{
				Repo: h.Ref(), Path: p, Prepared: prep, StoredAt: stored, FetchedAt: fetched, Packages: w, Data: h.FormatData(ID),
			})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	yanked := func() bool {
		t.Helper()
		v, found, err := tw.Version(ctx, nil, h.Ref().ID, names.Canonical(kitCrate), kitRefused)
		if err != nil {
			t.Fatal(err)
		}
		return found && v.State == rows.StateLive && v.Yanked
	}
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	fill(true, now, time.Time{})
	if !yanked() {
		t.Fatal("the upstream's yank is not recorded")
	}
	fill(false, now.Add(-time.Minute), now)
	if !yanked() {
		t.Fatal("a fill older than the stored file unyanked the version")
	}
	fill(false, now.Add(time.Minute), now)
	if yanked() {
		t.Fatal("the upstream's unyank is not recorded")
	}
}

// TestR_REPO_079_AStoredIndexFilesDeletionMarksItsCrate: the upstream's 404 of an index file the remote had stored marks its crate in
// every spelling, while a 404 of a file never stored marks only a name of one spelling, since Cargo asks the others too (Q-CARGO-46).
// Unit, paths only.
func TestR_REPO_079_AStoredIndexFilesDeletionMarksItsCrate(t *testing.T) {
	for _, c := range []struct {
		name         string
		stored, left bool // what DeletedStoredVersions and DeletedVersions answer
	}{
		{"serde", true, true},
		{"serde_json", true, false},
		{"kit-core", true, false},
	} {
		p := formats.Path{Path: names.IndexPath(c.name)}
		pkg, _, stored := remoteAdapter{}.DeletedStoredVersions(p, "")
		_, _, left := remoteAdapter{}.DeletedVersions(p, "")
		if stored != c.stored || left != c.left || pkg != names.Canonical(c.name) {
			t.Fatalf("%s: stored %v %q, never stored %v; want %v, %v", c.name, stored, pkg, left, c.stored, c.left)
		}
	}
	if _, _, ok := (remoteAdapter{}).DeletedStoredVersions(formats.Path{Path: UpstreamDiscoveryPath}, ""); ok {
		t.Fatal("config.json's 404 marks a crate")
	}
}
