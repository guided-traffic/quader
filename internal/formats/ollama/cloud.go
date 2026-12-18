package ollama

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// A cloud model (formats/ollama.md R-OLL-016, R-OLL-018, Q-OLL-66). ollama.com offers models that run on its own servers, such as
// glm-5.4:cloud: the tag's manifest names a config of a few hundred bytes and no layer, and the config names the host that runs the model,
// "remote_host": "https://ollama.com", "remote_model": "glm-5.4". `ollama pull` stores the stub, and the local Ollama sends every request
// to that host. There are no weights to download, so the screens mark such a tag and show no size for it rather than the config's bytes.

// flagCloud is the flag of a version of the catalogue that is a cloud model (discover.VersionFacts.Flags).
const flagCloud = "cloud"

// memberCloud is the member of a version's metadata that names where a cloud model runs: {host, model}.
const memberCloud = "cloud"

// cloudModel is where a cloud model runs: the host its config names, as a person reads it ("ollama.com"), and the model's name there.
type cloudModel struct {
	Host  string `json:"host"`
	Model string `json:"model,omitempty"`
}

// maxCloudText bounds the host and the model a config names.
const maxCloudText = 255

// cloudOf reads a config's remote_host and remote_model; ok is false for a config that names no host, or is no JSON object.
func cloudOf(config []byte) (cloudModel, bool) {
	var c struct {
		RemoteHost  string `json:"remote_host"`
		RemoteModel string `json:"remote_model"`
	}
	if len(config) == 0 || json.Unmarshal(config, &c) != nil {
		return cloudModel{}, false
	}
	host := strings.TrimSpace(c.RemoteHost)
	if u, err := url.Parse(host); err == nil && u.Host != "" {
		host = u.Host
	}
	model := strings.TrimSpace(c.RemoteModel)
	if host == "" || len(host) > maxCloudText || !utf8.ValidString(host) {
		return cloudModel{}, false
	}
	if len(model) > maxCloudText || !utf8.ValidString(model) {
		model = ""
	}
	return cloudModel{Host: host, Model: model}, true
}

// runsRemotely reports whether a model's manifest names a cloud model: a model of no layer whose config, read from the upstream's
// registry within maxConfigBytes and checked against its digest, names a host. A config that cannot be read marks nothing.
func runsRemotely(ctx context.Context, u discover.Upstream, name string, m *Manifest) bool {
	if m.IsList() || m.Config == nil || len(m.Layers) > 0 || m.Config.Size > maxConfigBytes {
		return false
	}
	res, err := u.Get(ctx, registryURL(u.Base(), name, "/"+wordBlobs+"/"+m.Config.Digest), "", maxConfigBytes)
	if err != nil || res == nil || res.Status != http.StatusOK || sha256.Sum256(res.Body) != m.Config.Sum {
		return false
	}
	_, ok := cloudOf(res.Body)
	return ok
}
