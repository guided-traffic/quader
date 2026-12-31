package repository

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// TestR_REPO_062_TheSectionsARemoteIsCreatedWith: a create takes the sections it delivers from remote.delivery.allowSections, or from the
// preset whose URL it names when it says nothing of the delivery; they never stand in the stored section. Every other write refuses the
// member, and so does one that leaves the mode open. Unit tier, no I/O.
func TestR_REPO_062_TheSectionsARemoteIsCreatedWith(t *testing.T) {
	const preset, folder = `"url":"https://storage.example.test/"`, `"url":"https://storage.example.test/bucket/"`
	reg := remoteCatalog()
	reg.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "fileslike", Classes: []Class{Local, Remote}, Layout: "fileslike", ProtocolBasePath: "/files/{project}/{key}/",
		PatternSubject: SubjectPath, DefaultMetadataTTLSeconds: intp(3600), DefaultNotFoundTTLSeconds: intp(1800),
		UpstreamPresets: []catalog.UpstreamPreset{{ID: "sdk", DisplayName: "SDK", URL: "https://storage.example.test/", Default: true, DeliverOnly: []string{"sdk/**", "tools/**"}}},
	}})
	type write struct{ create, probe bool }
	check := func(format, remote string, w write) (Document, map[string]string) {
		t.Helper()
		d, err := DecodeDocument([]byte(`{"key":"a-remote","class":"remote","format":"` + format + `","remote":{` + remote + `}}`))
		if err != nil {
			t.Fatalf("decode %s: %v", remote, err)
		}
		d.probeOnly = w.probe
		_, v := validate(reg, &d, w.create)
		return d, fieldCodes(v)
	}
	create := write{create: true}
	for name, c := range map[string]struct {
		format, remote string
		w              write
		mode, sections string
	}{
		"the preset's address alone":       {"fileslike", preset, create, "onlyAllowed", "sdk/** tools/**"},
		"the address in another spelling":  {"fileslike", `"url":"https://Storage.Example.test:443"`, create, "onlyAllowed", "sdk/** tools/**"},
		"a folder of the preset's host":    {"fileslike", folder, create, "allExceptBlocked", ""},
		"the preset's address, mode named": {"fileslike", preset + `,"delivery":{"mode":"allExceptBlocked"}`, create, "allExceptBlocked", ""},
		"a closed remote at the address":   {"fileslike", preset + `,"delivery":{"mode":"onlyAllowed"}`, create, "onlyAllowed", ""},
		"no section at the address":        {"fileslike", preset + `,"delivery":{"mode":"onlyAllowed","allowSections":[]}`, create, "onlyAllowed", ""},
		"sections of the caller's own":     {"fileslike", preset + `,"delivery":{"mode":"onlyAllowed","allowSections":["a/**","b/c.zip"]}`, create, "onlyAllowed", "a/** b/c.zip"},
		"sections of names, folded":        {"npmlike", `"url":"https://registry.example.com/","delivery":{"mode":"onlyAllowed","allowSections":["Acme-*"]}`, create, "onlyAllowed", "acme-*"},
		"the test of an unsaved remote":    {"fileslike", preset + `,"delivery":{"mode":"onlyAllowed","allowSections":["a/**"]}`, write{probe: true}, "onlyAllowed", "a/**"},
		"an update to the preset's":        {"fileslike", preset, write{}, "allExceptBlocked", ""},
	} {
		d, got := check(c.format, c.remote, c.w)
		if len(got) != 0 {
			t.Errorf("%s: refused: %v", name, got)
			continue
		}
		if mode := settingsOf(t, d).Delivery.Mode; mode != c.mode || strings.Join(d.sections, " ") != c.sections {
			t.Errorf("%s: mode %s with %v, want %s with [%s]", name, mode, d.sections, c.mode, c.sections)
		}
		if strings.Contains(string(d.Remote), "allowSections") {
			t.Errorf("%s: the stored section names the member: %s", name, d.Remote)
		}
	}
	many := `"` + strings.Repeat(`a","`, rules.MaxSections) + `a"`
	for name, c := range map[string]struct {
		delivery string
		w        write
		want     map[string]string
	}{
		"an update":                {`"mode":"onlyAllowed","allowSections":["a/**"]`, write{}, map[string]string{"": "not_for_kind"}},
		"an update without one":    {`"mode":"onlyAllowed","allowSections":[]`, write{}, map[string]string{"": "not_for_kind"}},
		"the mode left out":        {`"allowSections":["a/**"]`, create, map[string]string{"": "needs_other"}},
		"the open mode":            {`"mode":"allExceptBlocked","allowSections":["a/**"]`, create, map[string]string{"": "needs_other"}},
		"a pattern refused":        {`"mode":"onlyAllowed","allowSections":["a/**","a//b"]`, create, map[string]string{"/1": "pattern"}},
		"an empty pattern":         {`"mode":"onlyAllowed","allowSections":[""]`, create, map[string]string{"/0": "pattern"}},
		"a section twice":          {`"mode":"onlyAllowed","allowSections":["a/**","b/**","a/**"]`, create, map[string]string{"/2": "duplicate"}},
		"more than a remote holds": {`"mode":"onlyAllowed","allowSections":[` + many + `]`, create, map[string]string{"": "out_of_range"}},
	} {
		want := map[string]string{}
		for at, code := range c.want {
			want[fieldAllowSections+at] = code
		}
		if d, got := check("fileslike", folder+`,"delivery":{`+c.delivery+`}`, c.w); !maps.Equal(got, want) {
			t.Errorf("%s: %v, want %v (%s)", name, got, want, d.Remote)
		}
	}
}

// TestR_REPO_062_ARefusedSectionNamesItsPlaceInTheCreate: the rules of a create's sections are written in their order; a refusal of the
// rule store is the create's 422 at the section, any other failure goes through as it is, and a create that brings a section fails where
// no store is bound. Unit tier, no I/O.
func TestR_REPO_062_ARefusedSectionNamesItsPlaceInTheCreate(t *testing.T) {
	s := &Service{}
	write := func(sections ...string) error {
		return s.writeSections(context.Background(), meta.Tx(nil), Caller{}, Repository{}, sections)
	}
	if err := write(); err != nil {
		t.Errorf("no section: %v", err)
	}
	if err := write("a/**"); err == nil {
		t.Error("a section without a store is written nowhere and the create goes on")
	}
	down := errors.New("the database is gone")
	var got []string
	s.BindSectionAllower(func(_ context.Context, _ meta.Tx, _ Caller, _ Repository, p string) error {
		got = append(got, p)
		switch p {
		case "refused":
			return errs.E(errs.Unprocessable, errs.CodeTooManyRules, "the repository holds its most rules")
		case "down":
			return fmt.Errorf("write: %w", down)
		}
		return nil
	})
	if err := write("b/**", "a/**"); err != nil || !slices.Equal(got, []string{"b/**", "a/**"}) {
		t.Errorf("two sections: %v, %v", got, err)
	}
	e, ok := errs.As(write("a/**", "refused", "b/**"))
	if !ok || e.Kind != errs.Unprocessable || e.Code != errs.CodeTooManyRules || len(e.Fields) != 1 || e.Fields[0].Pointer != fieldAllowSections+"/1" {
		t.Errorf("a refused section: %+v", e)
	}
	if err := write("down"); !errors.Is(err, down) {
		t.Errorf("a failed write: %v", err)
	}
}
