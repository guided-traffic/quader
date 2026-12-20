package pub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
)

// The connection test's hint and facts (formats/pub.md R-PUB-017, Q-PUB-22): a pub repository has no root document, so the test asks the
// listing of the package meta, which every mirror and proxy of pub.dev holds, at <url>api/packages/meta (the probe path), and reads at most
// 64 KiB of the answer, the start of pub.dev's listing of 76 KB [V-live]. The listing is read from its start as far as the cut lets it:
// its name, latest and the versions read whole, each with its archive_url. The common mistakes are pub.dev's site where the hosted URL
// belongs, and an upstream whose archives are on a host the repository may not reach (H-4326): the archive host is checked with the
// repository's own rule (ProbeAnswer.MayReach, Q-ARCH-1384). A refusal is the stage Credential's, so it gets no hint of its own. A hint
// fails the test's stage Format, and the screen says it in its language by the code (connection-test-words.ts).
//
//	a web page with 2xx, 404 or 410                                         ─▶ HintHostedURLExpected
//	404 or 410 that is no web page                                          ─▶ HintPackageAbsent (H-4320)
//	2xx that is no listing of meta with a version and an absolute archive_url ─▶ HintListingUnreadable
//	a listing whose archive_url is on a host the repository may not reach    ─▶ HintArchiveHostNotAllowed
//	a listing of meta, a refusal, a 5xx                                     ─▶ none
const (
	HintHostedURLExpected     = "pub_hosted_url_expected"
	HintPackageAbsent         = "pub_probe_package_absent"
	HintListingUnreadable     = "pub_listing_unreadable"
	HintArchiveHostNotAllowed = "pub_archive_host_not_allowed"
)

// probePackage is the package whose listing the test reads; probePath its listing below the hosted URL.
const (
	probePackage = "meta"
	probePath    = pathAPIPackages + "/" + probePackage
)

// The facts of the stage Format a listing of meta names (ProbeFacts).
const (
	factLatest      = "latest"
	factVersions    = "versions"
	factArchiveHost = "archiveHost"
)

var (
	_ formats.ProbeHinter = remoteAdapter{}
	_ formats.ProbeNamer  = remoteAdapter{}
)

// ProbeHint reads the answer to the upstream test's probe of a pub remote.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	success := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone
	switch {
	case (success || absent) && a.WebPage():
		return formats.ProbeHint{Code: HintHostedURLExpected, Message: a.Address + " answered with a web page, not as a pub repository. A " +
			"hosted pub repository's URL is the one PUB_HOSTED_URL takes, such as https://pub.dev/, below which api/packages/<name> " +
			"answers JSON."}, true
	case absent:
		return formats.ProbeHint{Code: HintPackageAbsent, Message: a.Address + " answered " + strconv.Itoa(a.Status) + ": the upstream " +
			"holds no package " + probePackage + ", which the test reads. An upstream of its own packages only answers so; the remote still " +
			"serves what it holds."}, true
	case !success:
		return formats.ProbeHint{}, false
	}
	l, ok := readProbeListing(a.Body, a.Cut)
	if !ok {
		return formats.ProbeHint{Code: HintListingUnreadable, Message: a.Address + " answered, but not with a listing of pub's repository " +
			"API that names a version of " + probePackage + " with its archive's address."}, true
	}
	if a.MayReach == nil {
		return formats.ProbeHint{}, false
	}
	for _, u := range l.archives {
		if a.MayReach(u) {
			continue
		}
		host := strings.ToLower(u.Hostname())
		if strings.EqualFold(u.Scheme, "http") && strings.HasPrefix(strings.ToLower(a.Address), "https:") {
			return formats.ProbeHint{Code: HintArchiveHostNotAllowed, Message: a.Address + " names the archives of " + probePackage +
				" over plain http on " + host + ", which a remote of an https upstream never fetches."}, true
		}
		return formats.ProbeHint{Code: HintArchiveHostNotAllowed, Message: a.Address + " names the archives of " + probePackage + " on " +
			host + ", which this repository may not reach: add " + host + " to its extra hosts."}, true
	}
	return formats.ProbeHint{}, false
}

// ProbeFacts names what a listing of meta the hint passed says of the upstream: the newest version it names, the number of its versions
// where the answer came whole, and the host its archives are on.
func (remoteAdapter) ProbeFacts(a formats.ProbeAnswer) []formats.ProbeFact {
	l, ok := readProbeListing(a.Body, a.Cut)
	if !ok {
		return nil
	}
	var facts []formats.ProbeFact
	if l.latest != "" {
		facts = append(facts, formats.ProbeFact{Name: factLatest, Value: l.latest})
	}
	if l.whole {
		facts = append(facts, formats.ProbeFact{Name: factVersions, Value: strconv.Itoa(l.versions)})
	}
	return append(facts, formats.ProbeFact{Name: factArchiveHost, Value: strings.ToLower(l.archives[0].Hostname())})
}

// probeListing is what the start of a listing says.
type probeListing struct {
	// latest is the version of the listing's latest, else the highest version read.
	latest string
	// versions counts the versions read whole that name an absolute archive_url; whole says the listing was read to its end.
	versions int
	whole    bool
	// archives are an archive address of each host read, in the order read.
	archives []*url.URL
}

// probeEntry is a version's object as the probe reads it.
type probeEntry struct {
	Version    string `json:"version"`
	ArchiveURL string `json:"archive_url"`
}

// archive is the entry's archive address where the entry names a version pub reads and an absolute http or https archive_url.
func (e probeEntry) archive() (*url.URL, bool) {
	if !validVersion(e.Version) {
		return nil, false
	}
	u, err := url.Parse(e.ArchiveURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, false
	}
	return u, true
}

// readProbeListing reads the start of a listing of meta (cut says the answer held more than body): a JSON object whose name, where the
// start holds it, is meta, and that names at least one version with an absolute archive_url in latest or in versions. A member that does
// not read ends the reading, as the cut does.
func readProbeListing(body []byte, cut bool) (probeListing, bool) {
	dec := json.NewDecoder(bytes.NewReader(body))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return probeListing{}, false
	}
	var l probeListing
	name, seen, highest := "", map[string]bool{}, ""
	add := func(e probeEntry, latest bool) {
		u, ok := e.archive()
		if !ok {
			return
		}
		if latest {
			l.latest = e.Version
		} else {
			l.versions++
			if highest == "" || pubver.CompareStrings(e.Version, highest) > 0 {
				highest = e.Version
			}
		}
		if host := strings.ToLower(u.Host); !seen[host] {
			seen[host] = true
			l.archives = append(l.archives, u)
		}
	}
	l.whole = readListingMembers(dec, &name, add) && !cut
	if l.latest == "" {
		l.latest = highest
	}
	return l, len(l.archives) > 0 && (name == probePackage || name == "" && cut)
}

// readListingMembers reads the members of a listing's object: name, latest and each of versions; any other member is skipped. It reports
// whether the object was read to its end.
func readListingMembers(dec *json.Decoder, name *string, add func(probeEntry, bool)) bool {
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return false
		}
		switch key {
		case "name":
			if dec.Decode(name) != nil {
				return false
			}
		case "latest":
			var e probeEntry
			if dec.Decode(&e) != nil {
				return false
			}
			add(e, true)
		case "versions":
			if t, err := dec.Token(); err != nil || t != json.Delim('[') {
				return false
			}
			for dec.More() {
				var e probeEntry
				if dec.Decode(&e) != nil {
					return false
				}
				add(e, false)
			}
			if _, err := dec.Token(); err != nil {
				return false
			}
		default:
			var skip json.RawMessage
			if dec.Decode(&skip) != nil {
				return false
			}
		}
	}
	_, err := dec.Token()
	return err == nil
}
