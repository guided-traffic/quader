package vsx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/sigzip"
)

// The connection test of a remote (R-VSX-017, Q-VSX-23, Q-VSX-67, Q-VSX-109): the probe is the first page of the registry's search with one
// hit, asked with the remote's credential. Open VSX answers it to every caller that may read the registry, and a Quader repository answers
// it itself, while its api/version is one constant for every name and every caller (Q-VSX-110). So the shared stage Credential judges the
// credential on the probe's answer (401 or 403: credential_refused, or login_required without one), the stage Format reads it for the
// hints, and the format's own stages ask what the probe did not:
//
//	HTTP        GET api/-/search?size=1, with the remote's credential
//	Credential  401, 403 of the search                                  ─▶ credential_refused, login_required (shared, R-REPO-064)
//	Format      a host of the Visual Studio Marketplace                 ─▶ HintMarketplace
//	            an address that ends in /vscode/gallery                 ─▶ HintGalleryAddress
//	            429                                                     ─▶ HintRateLimited (x-ratelimit-limit, Retry-After named)
//	            JSON 404 or 410 of the search                           ─▶ HintRegistryAbsent (a Quader repository that is not there)
//	            a web page, or another 404 or 410                       ─▶ HintNotRegistry
//	registry    the search's page (the probe's answer)                  ─▶ the extensions it lists named; anything else ─▶ ReasonRegistryUnreadable
//	            GET api/version, a JSON object with its version         ─▶ the version named; 429 ─▶ HintRateLimited;
//	                                                                       anything else ─▶ ReasonRegistryUnreadable
//	extension   GET api/redhat/vscode-yaml (≤ 8 MiB)                    ─▶ its newest version and the rate limit's headers named;
//	                                                                       Open VSX's 404 passes: the API answers, without the extension;
//	                                                                       429 ─▶ HintRateLimited; anything else ─▶ ReasonExtensionUnreadable
//	signingKey  the key that document names, else that of the search's hit (its document, then GET api/-/public-key/<id>)
//	                                                                    ─▶ its ID named, and whether vsx.upstreamKeys holds it;
//	                                                                       outside them ─▶ ReasonKeyUntrusted, with the key offered for them;
//	                                                                       no signature listed, or no key served, passes and says so
//
// Each request is asked once. A hint and a stage's code fail the stage, and the screen says them in its language by the code
// (connection-test-words.ts).
const (
	HintMarketplace    = "vsx_marketplace"
	HintGalleryAddress = "vsx_gallery_address"
	HintNotRegistry    = "vsx_not_registry"
	HintRegistryAbsent = "vsx_registry_absent"
	HintRateLimited    = "vsx_rate_limited"
)

// The codes of the format's own stages.
const (
	ReasonRegistryUnreadable  = "vsx_registry_unreadable"
	ReasonExtensionUnreadable = "vsx_extension_unreadable"
	// ReasonKeyUntrusted is the code the fill of such an extension is refused with (R-VSX-015).
	ReasonKeyUntrusted = errs.CodeVSXUpstreamKeyUntrusted
)

// The format's own stages of the test.
const (
	StageRegistry   = "registry"
	StageExtension  = "extension"
	StageSigningKey = "signingKey"
)

// probeSearch is the connection test's probe (Q-VSX-109): the first page of the registry's search with one hit, a JSON object of a few
// hundred bytes; without size, open-vsx.org answers 18.
const probeSearch = pathSearch + "?size=1"

// The facts of the format's own stages.
const (
	factRegistryVersion    = "registryVersion"
	factListed             = "extensionsListed"
	factExtensionAsked     = "extensionAsked"
	factHeld               = "held"
	factLatest             = "latest"
	factRateLimit          = "rateLimit"
	factRateLimitRemaining = "rateLimitRemaining"
	factSignatureListed    = "signatureListed"
	factKeyID              = "keyId"
	factKeyServed          = "keyServed"
	factFingerprint        = "fingerprint"
	factUpstreamKeys       = "upstreamKeys"
	factKeyTrusted         = "keyTrusted"
)

// The values of a fact that is a yes or a no, and of one that names nothing.
const (
	factYes  = "yes"
	factNo   = "no"
	factNone = "none"
)

// probeExtension is the extension the stage extension asks for (Q-VSX-23): one of open-vsx.org's most read, whose document every remote
// of open-vsx.org can read.
var probeExtension = extension{ns: "redhat", name: "vscode-yaml"}

// The rate limit's headers of open-vsx.org [V-live].
const (
	headerRateLimit          = "X-Ratelimit-Limit"
	headerRateLimitRemaining = "X-Ratelimit-Remaining"
)

// marketplaceHost reports a host of the Visual Studio Marketplace, whose terms allow its extensions only in Microsoft's products
// (R-VSX-016): its gallery, its asset CDN and its web extensions' host.
func marketplaceHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return host == "marketplace.visualstudio.com" || strings.HasSuffix(host, ".gallery.vsassets.io") ||
		strings.HasSuffix(host, ".vscode-unpkg.net")
}

var (
	_ formats.ProbeHinter = remoteAdapter{}
	_ formats.ProbeStager = remoteAdapter{}
)

// ProbeHint reads the answer to the upstream test's probe of a VS Code extension remote, the search below the remote's URL.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	root := strings.TrimSuffix(a.Address, pathSearch)
	host := ""
	if u, err := url.Parse(a.Address); err == nil {
		host = u.Hostname()
	}
	success := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone
	switch {
	case marketplaceHost(host):
		return formats.ProbeHint{Code: HintMarketplace, Message: host + " is the Visual Studio Marketplace, whose terms allow its extensions " +
			"in Microsoft's products alone. Quader reads Open VSX registries, such as https://open-vsx.org/."}, true
	case strings.HasSuffix(strings.TrimSuffix(root, "/"), "/vscode/gallery"):
		return formats.ProbeHint{Code: HintGalleryAddress, Message: root + " is an editor's gallery address. Enter the registry's address, " +
			"without /vscode/gallery, such as https://open-vsx.org/."}, true
	case a.Status == http.StatusTooManyRequests:
		return formats.ProbeHint{Code: HintRateLimited, Message: rateLimited(a.Address, a.Header)}, true
	case absent && !a.WebPage() && !a.Cut && json.Valid(a.Body):
		// An API that answers JSON but has no search here: a Quader repository that does not exist, is disabled, or that the remote's
		// account may not see answers so, for it names no repository's existence to who may not read it.
		return formats.ProbeHint{Code: HintRegistryAbsent, Message: a.Address + " answered " + strconv.Itoa(a.Status) + ": no registry " +
			"answers its search at this address. On a Quader instance the address names a repository that does not exist, is disabled, or " +
			"that the remote's account may not read: check its project, its name and the account's rights."}, true
	case (success || absent) && a.WebPage(), absent:
		return formats.ProbeHint{Code: HintNotRegistry, Message: root + " is not an Open VSX registry: " + pathSearch + " answered " +
			strconv.Itoa(a.Status) + " without the registry's search. Use the address ovsx takes as --registryUrl, such as https://open-vsx.org/."}, true
	}
	return formats.ProbeHint{}, false
}

// rateLimited is the sentence of a 429: the limit the registry names and when to try again, where it says.
func rateLimited(address string, h http.Header) string {
	msg := address + " answered 429: the registry limits requests"
	if v := strings.TrimSpace(h.Get(headerRateLimit)); v != "" && len(v) <= 20 {
		msg += " to " + v
	}
	if s, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After"))); err == nil && s >= 0 {
		return msg + ". Try again in " + strconv.Itoa(s) + " seconds."
	}
	return msg + ". Try again later."
}

// ProbeStages implements [formats.ProbeStager]: the registry's search and version, one extension's document, then the key it is signed with.
func (remoteAdapter) ProbeStages() []string {
	return []string{StageRegistry, StageExtension, StageSigningKey}
}

// ProbeStageBytes implements [formats.ProbeStager]: the search's page of one hit is a small JSON object.
func (remoteAdapter) ProbeStageBytes() int64 { return maxFileDocBytes }

// ProbeStage implements [formats.ProbeStager].
func (remoteAdapter) ProbeStage(ctx context.Context, name string, r formats.ProbeRun) formats.ProbeVerdict {
	switch name {
	case StageRegistry:
		return probeRegistry(ctx, r)
	case StageExtension:
		return probeDocument(ctx, r)
	case StageSigningKey:
		return probeSigningKey(ctx, r)
	}
	return formats.ProbeVerdict{Code: ReasonRegistryUnreadable, Message: "The VS Code extension format has no stage " + name + "."}
}

// probeRegistry reads the probe's answer, the search's page, for how many extensions the registry lists, then asks api/version for the
// registry's release (Q-VSX-109): what the stage Credential, which judged the same answer, does not learn.
func probeRegistry(ctx context.Context, r formats.ProbeRun) formats.ProbeVerdict {
	a := r.Answer
	var page struct {
		TotalSize  *int              `json:"totalSize"`
		Extensions []json.RawMessage `json:"extensions"`
	}
	if a.WebPage() || json.Unmarshal(a.Body, &page) != nil || page.Extensions == nil || page.TotalSize == nil || *page.TotalSize < 0 {
		return formats.ProbeVerdict{Code: ReasonRegistryUnreadable, Message: a.Address + " answered " + strconv.Itoa(a.Status) +
			", not with the page of Open VSX's search."}
	}
	facts := []formats.ProbeFact{{Name: factListed, Value: strconv.Itoa(*page.TotalSize)}}
	if r.Fetch == nil {
		return formats.ProbeVerdict{Facts: facts, Code: ReasonRegistryUnreadable, Message: "The test cannot ask the upstream."}
	}
	body := &boundedBuffer{max: maxFileDocBytes}
	v, err := r.Fetch(ctx, pathVersion, body)
	var version struct {
		Version *string `json:"version"`
	}
	switch {
	case errors.Is(err, errProbeDocumentBound):
		return formats.ProbeVerdict{Facts: facts, Code: ReasonRegistryUnreadable, Message: v.Address + " answered more than the " +
			strconv.Itoa(maxFileDocBytes>>10) + " KiB a registry's version takes."}
	case err != nil:
		return formats.ProbeVerdict{Facts: facts, Err: err}
	case v.Status == http.StatusTooManyRequests:
		return formats.ProbeVerdict{Facts: facts, Code: HintRateLimited, Message: rateLimited(v.Address, v.Header)}
	case v.Status < http.StatusOK || v.Status >= http.StatusMultipleChoices || json.Unmarshal(body.b.Bytes(), &version) != nil ||
		version.Version == nil || strings.TrimSpace(*version.Version) == "":
		return formats.ProbeVerdict{Facts: facts, Code: ReasonRegistryUnreadable, Message: v.Address + " answered " + strconv.Itoa(v.Status) +
			", not with an Open VSX registry's version: a JSON object whose version names its release."}
	}
	return formats.ProbeVerdict{Facts: append(facts, formats.ProbeFact{Name: factRegistryVersion, Value: short(strings.TrimSpace(*version.Version))})}
}

// errProbeDocumentBound ends the stage extension's read of a document past maxAnswerBytes.
var errProbeDocumentBound = errors.New("the document is larger than a remote reads")

// boundedBuffer keeps what is written to it up to max bytes; past them it ends the read with Quader's refusal, marked with the bound
// (errs.WithBound) and caused by errProbeDocumentBound.
type boundedBuffer struct {
	b   bytes.Buffer
	n   int64
	max int64
}

func (w *boundedBuffer) Write(p []byte) (int, error) {
	w.n += int64(len(p))
	if w.n > w.max {
		return 0, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream's document is larger than "+
			strconv.FormatInt(w.max>>20, 10)+" MiB, the most a VS Code extension remote reads.",
			errs.WithBound(errs.BoundJSONDocumentBytes, w.max, w.n), errs.WithCause(errProbeDocumentBound))
	}
	return w.b.Write(p)
}

// probeDocument asks the document of probeExtension as the remote asks an extension's (R-VSX-012): its newest version and the rate limit
// the registry names pass; Open VSX's 404 passes too, for a registry that does not hold the extension still answers its API (Q-VSX-67).
func probeDocument(ctx context.Context, r formats.ProbeRun) formats.ProbeVerdict {
	facts := []formats.ProbeFact{{Name: factExtensionAsked, Value: probeExtension.id()}}
	if r.Fetch == nil {
		return formats.ProbeVerdict{Facts: facts, Code: ReasonExtensionUnreadable, Message: "The test cannot ask the upstream."}
	}
	body := &boundedBuffer{max: maxAnswerBytes}
	a, err := r.Fetch(ctx, probeExtension.document(), body)
	for _, h := range []struct{ fact, header string }{{factRateLimit, headerRateLimit}, {factRateLimitRemaining, headerRateLimitRemaining}} {
		if v := strings.TrimSpace(a.Header.Get(h.header)); v != "" {
			facts = append(facts, formats.ProbeFact{Name: h.fact, Value: short(v)})
		}
	}
	switch {
	case errors.Is(err, errProbeDocumentBound):
		return formats.ProbeVerdict{Facts: facts, Code: ReasonExtensionUnreadable, Message: a.Address + " answered more than the " +
			strconv.Itoa(maxAnswerBytes>>20) + " MiB a remote reads of an extension's document."}
	case err != nil:
		return formats.ProbeVerdict{Facts: facts, Err: err}
	case a.Status == http.StatusTooManyRequests:
		return formats.ProbeVerdict{Facts: facts, Code: HintRateLimited, Message: rateLimited(a.Address, a.Header)}
	case (a.Status == http.StatusNotFound || a.Status == http.StatusGone) && !a.WebPage() && json.Valid(body.b.Bytes()):
		return formats.ProbeVerdict{Facts: append(facts, formats.ProbeFact{Name: factHeld, Value: factNo})}
	case a.Status < http.StatusOK || a.Status >= http.StatusMultipleChoices:
		return formats.ProbeVerdict{Facts: facts, Code: ReasonExtensionUnreadable, Message: a.Address + " answered " + strconv.Itoa(a.Status) +
			", not with an extension's document or Open VSX's answer that it has none."}
	}
	o, err := readObject(probeExtension, body.b.Bytes())
	if err != nil {
		return formats.ProbeVerdict{Facts: facts, Code: ReasonExtensionUnreadable, Message: a.Address + " answered, but not with the " +
			"extension's document Open VSX writes, which a remote reads for every extension."}
	}
	facts = append(facts, formats.ProbeFact{Name: factHeld, Value: factYes}, formats.ProbeFact{Name: factLatest, Value: o.Version})
	return formats.ProbeVerdict{Facts: facts, Carry: &probedExtension{ext: probeExtension, object: o}}
}

// probedExtension is what the stage extension hands the stage signingKey: the extension the registry holds and its document.
type probedExtension struct {
	ext    extension
	object upstreamObject
}

// probeSigningKey reads the key the registry signs an extension with and holds it to vsx.upstreamKeys as a fill does (R-VSX-015,
// Q-VSX-9663): a key outside them fails the stage, since every signed .vsix of the remote would be refused, and is offered beside those
// the remote has. The extension is the stage extension's, else the one the search listed, so that a registry of the organization's own
// extensions is tested too.
func probeSigningKey(ctx context.Context, r formats.ProbeRun) formats.ProbeVerdict {
	if r.Fetch == nil {
		return formats.ProbeVerdict{Code: ReasonExtensionUnreadable, Message: "The test cannot ask the upstream."}
	}
	of, err := signedExtension(ctx, r)
	if err != nil {
		return formats.ProbeVerdict{Err: err}
	}
	if of == nil {
		return formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factExtensionAsked, Value: factNone}}}
	}
	facts := []formats.ProbeFact{{Name: factExtensionAsked, Value: of.ext.id()}}
	fact := func(name, value string) { facts = append(facts, formats.ProbeFact{Name: name, Value: value}) }
	id := of.object.keyID()
	if of.object.Files["signature"] == "" || id == "" {
		fact(factSignatureListed, factNo)
		return formats.ProbeVerdict{Facts: facts}
	}
	fact(factSignatureListed, factYes)
	fact(factKeyID, id)
	body := &boundedBuffer{max: maxFileDocBytes}
	a, err := r.Fetch(ctx, keyPath(id), body)
	switch {
	case err != nil && !errors.Is(err, errProbeDocumentBound):
		return formats.ProbeVerdict{Facts: facts, Err: err}
	case a.Status == http.StatusTooManyRequests:
		return formats.ProbeVerdict{Facts: facts, Code: HintRateLimited, Message: rateLimited(a.Address, a.Header)}
	}
	var key *sigzip.Key
	if err == nil && a.Status == http.StatusOK {
		if key, err = sigzip.ParseKey(body.b.Bytes()); err != nil {
			key = nil // served, and not one a fill checks with
		}
	}
	v := keyVerdict(memberSettings(r.Settings), id, key, a.Address, of.ext)
	v.Facts = append(facts, v.Facts...)
	return v
}

// keyVerdict holds the key id the registry serves at address, nil for one it does not serve or that does not read, to the remote's
// upstream keys: facts for the stage, and its failure where a fill refuses what the key signs. Without a key a fill checks with the
// upstream keys, or stores the extension as Key unavailable (Q-VSX-14), so the stage passes.
func keyVerdict(set settings, id string, key *sigzip.Key, address string, of extension) formats.ProbeVerdict {
	trusted, err := set.trustedKeys()
	if err != nil {
		return formats.ProbeVerdict{Err: err}
	}
	held := factNone
	if len(trusted) > 0 {
		held = strconv.Itoa(len(trusted))
	}
	if key == nil {
		return formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factKeyServed, Value: factNo}, {Name: factUpstreamKeys, Value: held}}}
	}
	// The key's fingerprint is a detail of the offer, no fact of the stage (R-UI-283). Its ID opens from the row of the signature.
	v := formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factUpstreamKeys, Value: held}}}
	switch {
	case len(trusted) == 0:
		return v
	case slices.ContainsFunc(trusted, key.Equal):
		v.Facts = append(v.Facts, formats.ProbeFact{Name: factKeyTrusted, Value: factYes})
		return v
	}
	v.Facts = append(v.Facts, formats.ProbeFact{Name: factKeyTrusted, Value: factNo})
	v.Code, v.Message = ReasonKeyUntrusted, address+" is the key the registry signs "+of.id()+
		" with, and none of the remote's upstream keys: the remote refuses every extension signed with it."
	if len(trusted) < sigzip.MaxKeys {
		v.Offer = &formats.ProbeOffer{
			Setting: "/" + string(ID) + "/upstreamKeys", Value: set.UpstreamKeys + "\n" + key.PEM(),
			Facts: []formats.ProbeFact{{Name: factKeyID, Value: id}, {Name: factFingerprint, Value: key.Fingerprint()}},
		}
	}
	return v
}

// signedExtension is the extension whose key the stage signingKey reads: the one the stage extension read, else the search's hit with its
// document; nil where the registry lists none whose document reads.
func signedExtension(ctx context.Context, r formats.ProbeRun) (*probedExtension, error) {
	if of, ok := r.Carry.(*probedExtension); ok {
		return of, nil
	}
	var page struct {
		Extensions []struct{ Namespace, Name string }
	}
	if json.Unmarshal(r.Answer.Body, &page) != nil || len(page.Extensions) == 0 {
		return nil, nil //nolint:nilerr // a page that does not read, or an empty registry, names no key
	}
	hit, err := names.ParseID(page.Extensions[0].Namespace + "." + page.Extensions[0].Name)
	if err != nil {
		return nil, nil //nolint:nilerr // a hit whose ID no remote asks for has no key to read
	}
	e := extension{ns: names.Fold(hit.Namespace), name: names.Fold(hit.Name)}
	body := &boundedBuffer{max: maxAnswerBytes}
	a, err := r.Fetch(ctx, e.document(), body)
	switch {
	case errors.Is(err, errProbeDocumentBound):
		return nil, nil
	case err != nil:
		return nil, err
	case a.Status != http.StatusOK:
		return nil, nil
	}
	o, err := readObject(e, body.b.Bytes())
	if err != nil {
		return nil, nil //nolint:nilerr // the document says nothing of a key
	}
	return &probedExtension{ext: e, object: o}, nil
}
