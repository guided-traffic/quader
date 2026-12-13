package gomod

import (
	_ "embed" // the settings schema
	"encoding/json"
	"net/url"
	"strings"

	"golang.org/x/mod/sumdb/note"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
)

// settingsSchema is the JSON Schema 2020-12 of the go member of a repository document (formats/go.md R-GO-012). The repository service
// validates the member against it when a document is written, and GET /api/v1/formats serves it to the create form, which shows it
// behind the advanced settings.
//
//go:embed settings.schema.json
var settingsSchema []byte

// knownKey is the verifier key the go command carries for a checksum database a remote names without one (modfetch/key.go of Go
// 1.27.5), "" for a name it does not know. sum.golang.org signs with ML-DSA-44 and Ed25519; x/mod's note reads the Ed25519 key alone
// (H-3387).
func knownKey(name string) string {
	if name == "sum.golang.org" {
		return "sum.golang.org+033de0ae+Ac4zctda0e5eza+HJyk9SxEdh+s3Ux18htTTAD8OuAn8"
	}
	return ""
}

// settings are the members of the go section of a repository document.
type settings struct {
	// Database is the raw value of go.checksumDatabase, "" for none.
	Database string
	// Private is go.privatePaths: comma-separated module path prefixes, as GONOSUMDB takes them.
	Private string
}

// goSettingsOf reads the go member of a repository document. The member was validated against the schema when it was written, so a
// member that does not parse is read as the defaults (no database).
func goSettingsOf(config json.RawMessage) settings {
	var doc struct {
		Go struct {
			ChecksumDatabase string `json:"checksumDatabase"`
			PrivatePaths     string `json:"privatePaths"`
		} `json:"go"`
	}
	if len(config) == 0 || json.Unmarshal(config, &doc) != nil {
		return settings{}
	}
	return settings{Database: strings.TrimSpace(doc.Go.ChecksumDatabase), Private: strings.TrimSpace(doc.Go.PrivatePaths)}
}

// private reports whether a module path is one go.privatePaths names (GONOSUMDB's rule, modpath.MatchPrefix).
func (s settings) private(module string) bool {
	return s.Private != "" && modpath.MatchPrefix(s.Private, module)
}

// database is a checksum database a remote checks its fills against and relays (R-GO-012, R-GO-014).
type database struct {
	// Key is the verifier key, `<name>+<hash>+<key>`; it also keys the database's tree head and tiles.
	Key string
	// Name is the key's name, the `<name>` of the relay's `sumdb/<name>/…`.
	Name string
	// Base is the URL the database's paths are joined to: the one the setting names after the key, else https://<name>/.
	Base *url.URL
}

// databaseOf reads go.checksumDatabase as the go command reads GOSUMDB (modfetch/sumdb.go): a known name or a verifier key, and an
// optional URL after a space. ok is false for an empty setting; an error for a value that names no database, which a fill answers 502
// with.
func databaseOf(s settings) (database, bool, error) {
	f := strings.Fields(s.Database)
	if len(f) == 0 {
		return database{}, false, nil
	}
	invalid := func(why string) error {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The remote's go.checksumDatabase "+quoteSetting(s.Database)+" names no checksum database: "+why+".")
	}
	if len(f) > 2 {
		return database{}, false, invalid("too many fields")
	}
	key := f[0]
	if k := knownKey(key); k != "" {
		key = k
	}
	v, err := note.NewVerifier(key)
	if err != nil {
		return database{}, false, invalid("no verifier key (" + err.Error() + ")")
	}
	name := v.Name()
	base := "https://" + name + "/"
	if len(f) == 2 {
		base = f[1]
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return database{}, false, invalid("its URL is no http or https URL of a host")
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return database{Key: key, Name: name, Base: u}, true, nil
}

// quoteSetting quotes a setting's value for a sentence, cut at 128 bytes.
func quoteSetting(s string) string {
	if len(s) > 128 {
		s = s[:128] + "…"
	}
	return `"` + s + `"`
}
