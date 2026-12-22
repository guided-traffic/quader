package repository

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// privateCatalog is remoteCatalog with pathfmt, a remote-capable format without package names whose protocol is /files/, the
// facts of the fixture format testformat.Files.
func privateCatalog() *catalog.Registry {
	r := remoteCatalog()
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "pathfmt", Classes: []Class{Local, Remote, Virtual}, Layout: "pathfmt", ProtocolBasePath: catalog.FilesBasePath,
		PatternSubject: SubjectPath,
	}})
	return r
}

// privateDoc validates a remote document of format with the remote section and returns it with its validation.
func privateDoc(t *testing.T, format, remote string) (Document, *validation) {
	t.Helper()
	d, err := DecodeDocument([]byte(`{"key":"files-remote","class":"remote","format":"` + format + `","remote":` + remote + `}`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	_, v := validate(privateCatalog(), &d, true)
	return d, v
}

// A remote of a format without package names reaches the private ranges only with remote.privateAddresses, false by default;
// another format's remote has no such member (formats/generic.md R-GENERIC-033).
func TestR_GENERIC_033_PrivateAddressesIsAMemberOfAFormatWithoutPackageNames(t *testing.T) {
	const url = `"url":"https://files.example.test/"`
	for _, c := range []struct {
		name, format, remote string
		want                 *bool
		code                 string
	}{
		{"R-GENERIC-033 omitted, it is stored false", "pathfmt", `{` + url + `}`, new(false), ""},
		{"R-GENERIC-033 an administrator's true is stored", "pathfmt", `{` + url + `,"privateAddresses":true}`, new(true), ""},
		{"R-GENERIC-033 a format with package names stores null", "npmlike", `{` + url + `}`, nil, ""},
		{"R-GENERIC-033 a format with package names refuses the member", "npmlike", `{` + url + `,"privateAddresses":false}`, nil, errs.ReasonNotForKind.String()},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, v := privateDoc(t, c.format, c.remote)
			want := map[string]string{}
			if c.code != "" {
				want["/remote/privateAddresses"] = c.code
			}
			if got := fieldCodes(v); len(got) != len(want) || got["/remote/privateAddresses"] != c.code {
				t.Fatalf("fields %v, want %v", got, want)
			}
			if c.code != "" {
				return
			}
			s := settingsOf(t, d)
			if (s.PrivateAddresses == nil) != (c.want == nil) || (c.want != nil && *s.PrivateAddresses != *c.want) {
				t.Fatalf("privateAddresses = %v, want %v", s.PrivateAddresses, c.want)
			}
			if denied := c.want != nil && !*c.want; s.PrivateAddressesDenied() != denied {
				t.Fatalf("PrivateAddressesDenied() = %v, want %v", s.PrivateAddressesDenied(), denied)
			}
		})
	}
}

// Only a holder of repositories:write-config sets privateAddresses: a project's Owner creates, tests and writes with false and
// keeps a stored true only while url and extraHosts stay, as Q-REPO-128 rules sourceNetwork (formats/generic.md R-GENERIC-033).
func TestR_GENERIC_033_OnlyAnAdministratorSetsPrivateAddresses(t *testing.T) {
	const (
		on      = `{"url":"https://files.example.test/","privateAddresses":true}`
		off     = `{"url":"https://files.example.test/","privateAddresses":false}`
		movedOn = `{"url":"https://other.example.test/","privateAddresses":true}`
		hostOn  = `{"url":"https://files.example.test/","privateAddresses":true,"extraHosts":[{"pattern":"cdn.example.test"}]}`
	)
	restricted := func(t *testing.T, c Caller, stored, next string) map[string]string {
		t.Helper()
		var cur *Document
		if stored != "" {
			d, v := privateDoc(t, "pathfmt", stored)
			if err := v.err(); err != nil {
				t.Fatalf("stored: %v", err)
			}
			cur = &d
		}
		nd, v := privateDoc(t, "pathfmt", next)
		if err := v.err(); err != nil {
			t.Fatalf("next: %v", err)
		}
		remoteWriteRules(v, c, cur, &nd)
		return fieldCodes(v)
	}
	owner := Caller{Restricted: true}
	for _, c := range []struct {
		name, stored, next string
		caller             Caller
		refused            bool
	}{
		{"R-GENERIC-033 an Owner's create with true", "", on, owner, true},
		{"R-GENERIC-033 an Owner's create with false", "", off, owner, false},
		{"R-GENERIC-033 an Owner's write that keeps a stored true and the url", on, on, owner, false},
		{"R-GENERIC-033 the same write with another url", on, movedOn, owner, true},
		{"R-GENERIC-033 the same write with another extra host", on, hostOn, owner, true},
		{"R-GENERIC-033 an Owner's write that turns a stored false on", off, on, owner, true},
		{"R-GENERIC-033 an Owner turns it off", on, off, owner, false},
		{"R-GENERIC-033 a holder of repositories:write-config creates with true", "", on, Caller{}, false},
		{"R-GENERIC-033 a holder of repositories:write-config moves the url with true", on, movedOn, Caller{}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := restricted(t, c.caller, c.stored, c.next)
			want := map[string]string{}
			if c.refused {
				want["/remote/privateAddresses"] = errs.ReasonAdminOnly.String()
			}
			if len(got) != len(want) || got["/remote/privateAddresses"] != want["/remote/privateAddresses"] {
				t.Fatalf("fields %v, want %v", got, want)
			}
		})
	}
	t.Run("R-GENERIC-033 the refusal answers 422 outbound_path_restricted", func(t *testing.T) {
		nd, v := privateDoc(t, "pathfmt", on)
		remoteWriteRules(v, owner, nil, &nd)
		e, ok := errs.As(v.err())
		if !ok || e.Code != errs.CodeOutboundPathRestricted || e.Status() != 422 {
			t.Fatalf("%v", v.err())
		}
	})
}
