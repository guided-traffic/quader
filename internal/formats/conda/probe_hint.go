package conda

import (
	"bytes"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// The connection test's hint (R-CONDA-016, ADR-329): the test asks <url>noarch/repodata.json, which every channel has (CEP-26), and reads
// at most 64 KiB of the answer. A hint fails the test's stage Format, and the screen says it in its language by the code
// (connection-test-words.ts):
//
//	host anaconda.org                     ─▶ HintChannelPage: a channel's web page; its channel URL is https://conda.anaconda.org/<channel>/
//	a URL whose last segment is a subdir  ─▶ HintSubdirURL: a channel URL ends before the subdir, which conda strips itself
//	repo.anaconda.com refuses (4xx)       ─▶ HintAnacondaTerms: Anaconda's channels are bound by its terms (Q-CONDA-13)
//	2xx that is no JSON object            ─▶ HintChannelExpected: not a channel
//	a JSON object, a refusal, a 5xx       ─▶ none: the probe passes, or the refusal and the server's failure say nothing of the address
const (
	HintChannelPage     = "conda_channel_page"
	HintSubdirURL       = "conda_subdir_url"
	HintAnacondaTerms   = "conda_anaconda_terms"
	HintChannelExpected = "conda_channel_expected"
)

// The hosts the hint knows: anaconda.org serves the channels' web pages, conda.anaconda.org their channels, repo.anaconda.com
// Anaconda's own channels [V-live].
const (
	pageHost     = "anaconda.org"
	channelHost  = "conda.anaconda.org"
	anacondaHost = "repo.anaconda.com"
)

var _ formats.ProbeHinter = remoteAdapter{}

// ProbeHint reads the answer to the upstream test's probe of a Conda remote. The channel URL is the probe's address without
// noarch/repodata.json, which the test appended.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	channel, ok := strings.CutSuffix(a.Address, noarch+"/"+FileRepodata)
	u, err := url.Parse(channel)
	if !ok || err != nil {
		return formats.ProbeHint{}, false
	}
	host := strings.ToLower(u.Hostname())
	segs := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	ok2xx := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	switch {
	case host == pageHost || host == "www."+pageHost:
		msg := channel + " is a web page of anaconda.org, not a channel."
		if len(segs) > 0 {
			msg = channel + " is the web page of the channel " + segs[0] + "; its channel URL is https://" + channelHost + "/" + segs[0] + "/."
		}
		return formats.ProbeHint{Code: HintChannelPage, Message: msg}, true
	case len(segs) > 0 && slices.Contains(knownSubdirs(), segs[len(segs)-1]):
		u.Path = "/" + strings.Join(segs[:len(segs)-1], "/") + "/"
		u.Path = strings.Replace(u.Path, "//", "/", 1)
		return formats.ProbeHint{Code: HintSubdirURL, Message: channel + " ends in the subdir " + segs[len(segs)-1] +
			"; a channel URL ends before its subdirs, such as " + u.String() + "."}, true
	case host == anacondaHost && a.Status >= http.StatusBadRequest && a.Status < http.StatusInternalServerError:
		return formats.ProbeHint{Code: HintAnacondaTerms, Message: channel + " refused the request. Anaconda's channels are offered " +
			"under Anaconda's terms of service, which require a paid plan for an organisation of more than 200 employees and Anaconda's " +
			"authorization for a mirror or a proxy: " + anacondaTerms().URL + "."}, true
	case ok2xx && (a.WebPage() || !jsonObject(a.Body)):
		return formats.ProbeHint{Code: HintChannelExpected, Message: channel + " answered, but not with a channel's " + noarch + "/" +
			FileRepodata + ". A channel URL is the one conda's channels take, such as https://" + channelHost + "/conda-forge/."}, true
	}
	return formats.ProbeHint{}, false
}

// jsonObject reports whether a body starts as a JSON object.
func jsonObject(body []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(body, " \t\r\n"), []byte("{"))
}
