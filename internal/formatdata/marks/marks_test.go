package marks_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	_ "github.com/guided-traffic/quader/internal/formatdata/ansible"
	_ "github.com/guided-traffic/quader/internal/formatdata/cargo"
	_ "github.com/guided-traffic/quader/internal/formatdata/composer"
	_ "github.com/guided-traffic/quader/internal/formatdata/helm"
	_ "github.com/guided-traffic/quader/internal/formatdata/hex"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	_ "github.com/guided-traffic/quader/internal/formatdata/nuget"
	_ "github.com/guided-traffic/quader/internal/formatdata/pub"
	_ "github.com/guided-traffic/quader/internal/formatdata/pypi"
	_ "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	"github.com/guided-traffic/quader/internal/journal"
)

// usable replays an entry without a database: one the replay can act on fails at the transaction it does not have, any other is skipped
// before it asks for one.
func usable(t *testing.T, entry string) (bool, string) {
	t.Helper()
	h, ok := journal.HandlerFor(audit.EventPackageMetadataChanged)
	if !ok {
		t.Fatal("package.metadata_changed has no handler")
	}
	res, err := h.Apply(context.Background(), nil, journal.Env{Now: time.Now()},
		journal.Object{V: 1, ID: "0197c2a4-1111-7000-8000-000000000001", At: time.Now(), Event: audit.EventPackageMetadataChanged, Entry: json.RawMessage(entry)})
	if (err == nil) != (res.Outcome == journal.Skipped) {
		t.Fatalf("%.300s: result %+v, error %v", entry, res, err)
	}
	return err != nil, string(res.Detail)
}

var sum = strings.Repeat("ab", 32)

// ofVersion is the entry of an act on a version with one file, ofPackage that of one on a package; more are further members.
func ofVersion(format, change, more string) string {
	return fmt.Sprintf(`{"format":%q,"repository":7,"package":"acme","version":"1.0.0","files":[{"sha256":%q}],"change":%q%s}`, format, sum, change, more)
}

func ofPackage(format, change, more string) string {
	return fmt.Sprintf(`{"format":%q,"repository":7,"package":"acme/tools","change":%q%s}`, format, change, more)
}

func ofGem(change, name, more string) string {
	return fmt.Sprintf(`{"format":"rubygems","repository":7,"package":"acme","version":"1.0.0","files":[{"name":%q,"sha256":%q}],"change":%q%s}`, name, sum, change, more)
}

// TestR_HA_054_AnEntryOfNoMarkIsSkipped: what no act of a format could have written is skipped before a statement runs: an incomplete or
// malformed entry, a format that repeats no mark, and a mark beyond what the format's operation admits.
func TestR_HA_054_AnEntryOfNoMarkIsSkipped(t *testing.T) {
	long := func(n int) string { return strings.Repeat("ä", n) }
	good := ofVersion("cargo", "yank", "")
	files := func(n int) string {
		f := make([]string, n)
		for i := range f {
			f[i] = fmt.Sprintf(`{"name":"p%d","sha256":%q}`, i, sum)
		}
		return `{"format":"rubygems","repository":7,"package":"acme","version":"1.0.0","files":[` + strings.Join(f, ",") + `],"change":"yank"}`
	}
	for name, entry := range map[string]string{
		"not an object":                `[1]`,
		"data after the entry":         good + `{}`,
		"an unknown member":            ofVersion("cargo", "yank", `,"more":1`),
		"no format":                    ofVersion("", "yank", ""),
		"a format that repeats none":   ofVersion("maven", "yank", ""),
		"npm":                          ofVersion("npm", "deprecate", ""),
		"no repository":                strings.Replace(good, `"repository":7`, `"repository":0`, 1),
		"no package":                   strings.Replace(good, `"acme"`, `""`, 1),
		"a long package":               strings.Replace(good, `"acme"`, `"`+long(513)+`"`, 1),
		"a long version":               strings.Replace(good, `"1.0.0"`, `"`+long(513)+`"`, 1),
		"a zero byte":                  strings.Replace(good, `"acme"`, `"a\u0000"`, 1),
		"a version without a file":     strings.Replace(good, `[{"sha256":"`+sum+`"}]`, `[]`, 1),
		"a file without a version":     strings.Replace(good, `"version":"1.0.0",`, ``, 1),
		"a digest of another length":   strings.Replace(good, sum, sum+sum, 1),
		"a digest in capitals":         strings.Replace(good, sum, strings.ToUpper(sum), 1),
		"two files of a whole version": strings.Replace(good, `[{`, `[{"sha256":"`+sum+`"},{`, 1),
		"a named file of one":          strings.Replace(good, `[{`, `[{"name":"x",`, 1),
		"too many files":               files(marks.MaxFiles + 1),
		"no change":                    ofVersion("cargo", "", ""),
		"another format's change":      ofVersion("cargo", "deprecate", ""),
		"an undoing with a mark":       ofVersion("cargo", "unyank", `,"mark":{"reason":"x"}`),
		"an unknown member of a mark":  ofVersion("cargo", "yank", `,"mark":{"message":"x"}`),
		"a long Cargo reason":          ofVersion("cargo", "yank", `,"mark":{"reason":"`+long(513)+`"}`),
		"a long PyPI reason":           ofVersion("pypi", "yank", `,"mark":{"reason":"`+long(513)+`"}`),
		"a long RubyGems reason":       ofGem("yank", "ruby", `,"mark":{"reason":"`+long(513)+`"}`),
		"a gem's file without a name":  ofGem("yank", "", ""),
		"a Hex reason left out":        ofVersion("hex", "yank", `,"mark":{"message":"x"}`),
		"a Hex retirement of no mark":  ofVersion("hex", "yank", ""),
		"a Hex reason below":           ofVersion("hex", "yank", `,"mark":{"reason":-1}`),
		"a Hex reason above":           ofVersion("hex", "yank", `,"mark":{"reason":5}`),
		"a long Hex message":           ofVersion("hex", "yank", `,"mark":{"reason":0,"message":"`+long(513)+`"}`),
		"a pub version of no version":  strings.Replace(ofVersion("pub", "yank", ""), "1.0.0", "one", 1),
		"a long pub reason":            ofVersion("pub", "yank", `,"mark":{"reason":"`+long(513)+`"}`),
		"a pub version discontinued":   ofVersion("pub", "deprecate", ""),
		"a pub package retracted":      ofPackage("pub", "yank", ""),
		"a pub replacement of no name": ofPackage("pub", "deprecate", `,"mark":{"replacedBy":"no name"}`),
		"an Ansible version":           ofVersion("ansible", "deprecate", ""),
		"a long Ansible message":       ofPackage("ansible", "deprecate", `,"mark":{"message":"`+long(1025)+`"}`),
		"a Composer version":           ofVersion("composer", "deprecate", ""),
		"a Composer replacement":       ofPackage("composer", "deprecate", `,"mark":{"replacement":"no name"}`),
		"a package replacing itself":   ofPackage("composer", "deprecate", `,"mark":{"replacement":"acme/tools"}`),
		"a whole chart":                ofPackage("helm", "deprecate", ""),
		"a Helm mark with a member":    ofVersion("helm", "deprecate", `,"mark":{"message":"x"}`),
		"a NuGet yank":                 ofVersion("nuget", "yank", ""),
		"a NuGet unlist with a mark":   ofVersion("nuget", "unlist", `,"mark":{"reasons":["Other"]}`),
		"a NuGet deprecation of none":  ofVersion("nuget", "deprecate", ""),
		"no NuGet reason":              ofVersion("nuget", "deprecate", `,"mark":{"message":"x"}`),
		"an unknown NuGet reason":      ofVersion("nuget", "deprecate", `,"mark":{"reasons":["Old"]}`),
		"too many NuGet reasons":       ofVersion("nuget", "deprecate", `,"mark":{"reasons":["Other","Other","Other","Other"]}`),
		"a long NuGet message":         ofVersion("nuget", "deprecate", `,"mark":{"reasons":["Other"],"message":"`+long(1025)+`"}`),
		"no name of NuGet's alternate": ofVersion("nuget", "deprecate", `,"mark":{"reasons":["Other"],"alternatePackage":{"range":"*"}}`),
		"no range NuGet reads":         ofVersion("nuget", "deprecate", `,"mark":{"reasons":["Other"],"alternatePackage":{"id":"Acme.New","range":"[2,1]"}}`),
	} {
		if ok, _ := usable(t, entry); ok {
			t.Errorf("%s: the replay takes the entry %.300s", name, entry)
		}
	}
	for _, entry := range []string{
		good, ofVersion("cargo", "yank", `,"mark":{"reason":"`+long(512)+`"}`), ofVersion("cargo", "unyank", ""),
		ofVersion("pypi", "yank", `,"mark":{}`), ofVersion("pypi", "unyank", ""),
		ofGem("yank", "java", ""), ofGem("unyank", "ruby", ""), files(marks.MaxFiles),
		ofVersion("hex", "yank", `,"mark":{"reason":0}`), ofVersion("hex", "yank", `,"mark":{"reason":4,"message":"`+long(512)+`"}`), ofVersion("hex", "unyank", ""),
		ofVersion("pub", "yank", ""), ofVersion("pub", "unyank", ""),
		ofPackage("pub", "deprecate", `,"mark":{"replacedBy":"acme_next"}`), ofPackage("pub", "undeprecate", ""),
		ofPackage("ansible", "deprecate", `,"mark":{"message":"`+long(1024)+`"}`), ofPackage("ansible", "undeprecate", ""),
		ofPackage("composer", "deprecate", `,"mark":{"replacement":"acme/next"}`), ofPackage("composer", "undeprecate", ""),
		ofVersion("helm", "deprecate", ""), ofVersion("helm", "undeprecate", ""),
		ofVersion("nuget", "unlist", ""), ofVersion("nuget", "relist", ""), ofVersion("nuget", "undeprecate", ""),
		ofVersion("nuget", "deprecate", `,"mark":{"reasons":["Legacy","CriticalBugs"]}`),
		ofVersion("nuget", "deprecate", `,"mark":{"reasons":["Other"],"message":"`+long(1024)+`","alternatePackage":{"id":"Acme.New","range":"[1.0.0,2.0.0)"}}`),
	} {
		if ok, why := usable(t, entry); !ok {
			t.Errorf("%.300s: skipped: %s", entry, why)
		}
	}
}
