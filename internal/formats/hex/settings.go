package hex

import (
	"crypto/rsa"
	_ "embed" // the settings schema
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/hex/registry"
)

// settingsSchema is the JSON Schema 2020-12 of the hex member of a repository document (R-ARCH-008, R-HEX-016). The repository service
// validates the member against it when a document is written, and GET /api/v1/formats serves it to the create form. The rules the schema
// cannot say (the keys parse, a remote has one of them) are the repository service's (internal/repository/validate_hex.go).
//
//go:embed settings.schema.json
var settingsSchema []byte

// Settings are the members of the hex member of a repository document.
type Settings struct {
	// RootKeys are the upstream's root keys as PEM, PublicKey its one public key, "" for none (R-HEX-016). The root keys are used where
	// both are set: a remote of the preset's URL gets them beside a key of its own.
	RootKeys, PublicKey string
	// RepositoryName is the name the upstream's resources give their repository.
	RepositoryName string
}

// SettingsOf reads the hex member of a stored repository document (the raw JSON of the member, or nil). The service refuses a value the
// schema does not allow, so only a row written around the service can fail to parse; it yields the defaults.
func SettingsOf(member json.RawMessage) Settings {
	var doc struct {
		RootKeys       string `json:"upstreamRootKeys"`
		PublicKey      string `json:"upstreamPublicKey"`
		RepositoryName string `json:"upstreamRepositoryName"`
	}
	out := Settings{RepositoryName: repoName}
	if len(member) == 0 || json.Unmarshal(member, &doc) != nil {
		return out
	}
	out.RootKeys, out.PublicKey = strings.TrimSpace(doc.RootKeys), strings.TrimSpace(doc.PublicKey)
	if doc.RepositoryName != "" {
		out.RepositoryName = doc.RepositoryName
	}
	return out
}

// hexMember is the hex member of a stored repository document, nil for none.
func hexMember(config []byte) json.RawMessage {
	var doc struct {
		Hex json.RawMessage `json:"hex"`
	}
	_ = json.Unmarshal(config, &doc) //nolint:errcheck // a document the service stored reads; one written around it has no keys
	return doc.Hex
}

// upstreamKeys are the parsed keys of a remote's settings: the root keys with their key lists, or the one public key.
type upstreamKeys struct {
	root *registry.RootKeys
	rsa  *rsa.PublicKey
}

// keysOf parses the keys of a remote's settings. A remote without keys, or with keys that do not parse (only a row written around the
// service), verifies nothing.
func keysOf(s Settings) (upstreamKeys, error) {
	switch {
	case s.RootKeys != "":
		root, err := registry.RootKeysOf([]byte(s.RootKeys))
		if err != nil {
			return upstreamKeys{}, unverified("The root keys this remote is set up with (hex.upstreamRootKeys) do not read; set them again.", err)
		}
		return upstreamKeys{root: &root}, nil
	case s.PublicKey != "":
		pub, err := registry.ParseRSAPublicKey([]byte(s.PublicKey))
		if err != nil {
			return upstreamKeys{}, unverified("The public key this remote is set up with (hex.upstreamPublicKey) does not read; set it again.", err)
		}
		return upstreamKeys{rsa: pub}, nil
	}
	return upstreamKeys{}, unverified("This remote has no key to verify its upstream's files with; set hex.upstreamRootKeys or "+
		"hex.upstreamPublicKey.", nil)
}
