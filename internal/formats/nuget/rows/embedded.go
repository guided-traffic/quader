package rows

import (
	"encoding/json"
	"net/url"
	"strings"
)

// Embedded is what the .nuspec of a stored version names of the files it embeds (R-NUGET-024): the package path of each, "" for
// a file it names none of. License is the path of a license of type file; a license expression embeds nothing.
type Embedded struct {
	Icon, License, Readme string
}

// Path is the package path of an embedded file by its name in the flat container ("icon", "license", "readme"), "" for none.
func (e Embedded) Path(file string) string {
	switch file {
	case "icon":
		return e.Icon
	case "license":
		return e.License
	case "readme":
		return e.Readme
	}
	return ""
}

// EmbeddedOf reads the embedded files a metadata object of R-NUGET-005 names, as the statement NuGetEmbeddedNames reads them: the
// members icon and readme, and the value of a license of type file. A metadata object an upstream's document gave (a remote's
// registration) names none, since its catalog entry has no such member.
func EmbeddedOf(metadata []byte) Embedded {
	m, ok := embeddedMembers(metadata)
	if !ok {
		return Embedded{}
	}
	return m.names()
}

// LinkedOf is what the registration and the search link of the embedded files a metadata object names (R-NUGET-024): the icon and the
// license file the reading of the package found within their limits (WithinLimits), "" for any other. A version whose package was not
// checked (no member embeddedWithinLimits) links neither (Q-NUGET-194); its files are still served by the flat container. The README
// is never linked per version: a client finds it through the service index's template.
func LinkedOf(metadata []byte) Embedded {
	m, ok := embeddedMembers(metadata)
	if !ok || m.Within == nil {
		return Embedded{}
	}
	names, out := m.names(), Embedded{}
	if m.Within.Icon {
		out.Icon = names.Icon
	}
	if m.Within.License {
		out.License = names.License
	}
	return out
}

// WithinLimits is what the reading of a package (a push, a remote's fill, the reindex) found of the icon and the license file its
// .nuspec names: whether each is within R-NUGET-024's limits, as the flat container would serve it (at most 1 MiB; the icon PNG or
// JPEG by its bytes, the license UTF-8 text). A file the .nuspec does not name is false.
type WithinLimits struct {
	Icon    bool `json:"icon"`
	License bool `json:"license"`
}

// embedded is the part of a metadata object that names the embedded files and says which are within their limits.
type embedded struct {
	Icon    string `json:"icon"`
	Readme  string `json:"readme"`
	License *struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"license"`
	Within *WithinLimits `json:"embeddedWithinLimits"`
}

func embeddedMembers(metadata []byte) (embedded, bool) {
	var m embedded
	if json.Unmarshal(metadata, &m) != nil {
		return embedded{}, false
	}
	return m, true
}

func (m embedded) names() Embedded {
	out := Embedded{Icon: strings.TrimSpace(m.Icon), Readme: strings.TrimSpace(m.Readme)}
	if m.License != nil && m.License.Type == "file" {
		out.License = strings.TrimSpace(m.License.Value)
	}
	return out
}

// EmbeddedURL is the address of an embedded file of a version in the flat container of the feed (the v3 root with its trailing
// slash): "<feed>flatcontainer/{lower_id}/{lower_version}/{file}" (R-NUGET-024).
func EmbeddedURL(feed, lowerID, lowerVersion, file string) string {
	return feed + "flatcontainer/" + url.PathEscape(lowerID) + "/" + url.PathEscape(lowerVersion) + "/" + file
}
