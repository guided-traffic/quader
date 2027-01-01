package gomod

import (
	_ "embed" // the settings schema
	"encoding/json"
	"net/url"
	"strconv"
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

// maxIdentityBytes bounds a database's identity (Q-GO-36600): as the key of its tree head it has to fit an entry of an index (migration
// 00424). The setting's own bound, 2,600 characters, holds it but for a name of letters of more than one byte each.
const maxIdentityBytes = 2600

// knownKeys are the verifier keys the go command carries for a checksum database a remote names without one (modfetch/key.go of Go
// 1.27.5), the newest first and the oldest last, nil for a name it does not know. A record of the database is taken only when its note
// carries a valid signature of every one of them, as the go command takes it (R-GO-012, Q-GO-860).
func knownKeys(name string) []string {
	if name == "sum.golang.org" {
		return []string{
			// ML-DSA-44.
			"sum.golang.org+c987407f+BjyK38Wvx91l/CPqPVRHgDgf+rabx7zGT36P7NdCmNXM6+rCZk6v9WdNxHntHWHwZAB5lDBTv3uxgOl8mpeDbKX/VXY991yo62slcnoNhfjIR6gT5oxK2KxOwZMDeLPhvh+G0Ny8ehSKrRvZYZ2XNZUvEUmN/jU++vV+/Ts035az2yRTt4s0Io1LKK+tvfQ22T6734wPEDrV1ZcPwQv9kADPjQn/FxUowpn3OMdmQP0IG0rfhZEXCoG84/xd0ayEOl8nldLxfLsPxXbN2QbRKRiDj4A44F+BuaoxAd8WHtt51U7ilFG5QMn23Vgmx2DBnG47TWo2RRCdpWax88SQEmMYJHP1t7n7ktqBNWstR3G90hYoVYuX9cxOcjy+p2aUHTtCAvQ+MKGJX3q5eOnHipOfI7sLCI8IC3QeTwVld5nXqXe/6OH+txkT1OASnZuHQHI81J8HresXzyszoINLcRDPFRUpan9Q1hZFpn0luDhA1x2jmby5Y7Gl7wHM/xACBy3GRI2XRwJQhnaEOLJS6cuAp4SYyjyK835rlHMqfJOx6qm/Qy2TBhaDiyS9r+JH3nKb+xVVn6rGL+38XN7uNVPnjQMKcwv3d5uNuRtuozRUTeEQ1DvVJn18iT6tq8pae6CIQCbu2aIinDD5WaKylu7hy4DZDzZEhZwzzliTsNL2tIdApwTwF/k2D6/Q1KvV/xdxBkMn+Q8vTbX9ls30vdDrqnGDpdlxVY3dNJBNsVzA5PrpSlaSnNBlxS8ZXM1xJA+HYzqHXxY6rVxL3Sd4A83htY3vAPF00JdFqvI7NUMmAyoIE0Bpa0rWlcoW/6+AO30z0B3GGnAMiz/j99ZdfD6bOktFDs+ARSqI22hFe7kUR7lpjYe7dGV/0LlOBODY6d+8zQ/4c1PujCsngXPteB2iyxWiBzcpFIXl+MRSPUC4QWLMuiyz6+6h5ldC0Ojkfoi+Xrrdnywjmfc3IxWVxIioOl6EepIJ8Eu/y4YL2Bw4VlFiJCMeMOboBEQbkf2VI90K+u8CC6KHwg4QPIa3HSChFtvQJemiT9RyiR6bXJLNtY15HhSLsxLCxwgvtcUP5U7i5xiM+f4SrXykb7fCbCKOu9BidtYHsiDKfu6xKnopDSpCP4qv+eo38lfyJx1hqXhwH3Wlp+GAX2tTkFlhcIkhRSwrMN86OFuRMsMhPLVGuVNJM8knVMmIDKrneM5J05H4gCzzFGKg9ybW+3sZGLHw4bCphv4qI+QxE3OqQ7jhtmor4mZi2RVerllNHbGkqeBXUuEYry+ibkhyGT6+VnF11+EIiFq0KJK7JuDQOC/916vHbLQrSAQOG5eci5sb+tUodS3ISLnKCYMVzPbjRYfU2f1N0XrWZGsxb4UXeAm7YVBQMvXiJQY7krMXFURBc+6KuN4/VBNjgjZIj+XhG78EjKni4wLiAn1SGV0AQQyhSrjjkSRu8C3tLmxRKmsqyepm/GAQdAGO6+M43eER2JwDgGQLXGUdF3WZ/ziBkIaTGE2mp84yXdeFjqArBQ8TPtdwwCHyvpx7MuFd2IZRx1K/oFX9JwWOkcE1N7V3tXpKZKwcar715OdvGYKDQlcqz7uZRgjU+LRv4FqEjTmRccsYX52nkhYNXHOYyAdODq1SkFErCYwIpf+HxaJRWDG/ovO8nUnYB6umC/vnJ4KUoFRxFtflXquGP6EwsEQAamWlWXsgvd3vsEkpT7UB+N4TGfL9Z7yLydgU2LaKunwRAtA=",
			// Ed25519.
			"sum.golang.org+033de0ae+Ac4zctda0e5eza+HJyk9SxEdh+s3Ux18htTTAD8OuAn8",
		}
	}
	return nil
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
	return settingsFrom(doc.Go.ChecksumDatabase, doc.Go.PrivatePaths)
}

// settingsFrom is the go section of the two values as a repository document holds them.
func settingsFrom(database, private string) settings {
	return settings{Database: strings.TrimSpace(database), Private: strings.TrimSpace(private)}
}

// private reports whether a module path is one go.privatePaths names (GONOSUMDB's rule, modpath.MatchPrefix).
func (s settings) private(module string) bool {
	return s.Private != "" && modpath.MatchPrefix(s.Private, module)
}

// database is a checksum database a remote checks its fills against and relays (R-GO-012, R-GO-014).
type database struct {
	// ID is the database's identity, which its records carry (Q-GO-23370): the setting's known name, or its whole verifier key. A key
	// holds a "+" and a known name none, so neither is ever the other.
	ID string
	// Key is the verifier key, `<name>+<hash>+<key>`, the oldest of a known name's; it also keys the database's tree head and tiles.
	Key string
	// Further verify the signatures a known name's note carries besides Key's; none for a database named by its key.
	Further []note.Verifier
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
	if len(f[0]) > maxIdentityBytes {
		return database{}, false, invalid("its key is longer than " + strconv.Itoa(maxIdentityBytes) + " bytes")
	}
	keys := knownKeys(f[0])
	if keys == nil {
		keys = f[:1]
	}
	verifiers := make([]note.Verifier, len(keys))
	for i, k := range keys {
		v, err := note.NewVerifier(k)
		if err != nil {
			return database{}, false, invalid("no verifier key (" + err.Error() + ")")
		}
		verifiers[i] = v
	}
	oldest := len(keys) - 1
	name := verifiers[oldest].Name()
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
	return database{ID: f[0], Key: keys[oldest], Further: verifiers[:oldest], Name: name, Base: u}, true, nil
}

// databaseName is the name in a database's identity, for a sentence: the text before the first "+" of a key, a known name whole.
func databaseName(id string) string {
	name, _, _ := strings.Cut(id, "+")
	return name
}

// quoteSetting quotes a setting's value for a sentence, cut at 128 bytes.
func quoteSetting(s string) string {
	if len(s) > 128 {
		s = s[:128] + "…"
	}
	return `"` + s + `"`
}
