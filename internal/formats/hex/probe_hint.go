package hex

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
)

// The connection test of a remote (R-HEX-018, Q-HEX-90, api-and-ui.md R-UI-288): the test asks names, the signed list of every package,
// which every Hex repository serves. The stage Format reads the answer's status and type for the hint; the format's own stages then check
// what a fill checks, with the keys the form holds and before the repository is saved (Q-ARCH-1492):
//
//	Format  a web page with 2xx, 404 or 410           ─▶ HintWebPage
//	        404 or 410                                ─▶ HintNoNames
//	keys    no key in the form                        ─▶ ReasonKeyMissing
//	        root keys: keys/intermediate, keys/signing ─▶ absent ─▶ ReasonKeyListAbsent; expired ─▶ ReasonKeyListExpired;
//	        (≤ 64 KiB each)                               not signed as they must be ─▶ ReasonKeyListUnverified
//	        one public key: nothing to fetch, the stage passes
//	names   the whole file (≤ 16 MiB) as a fill reads it: signature ─▶ ReasonNamesUnverified; freshness ─▶ ReasonNamesNotCurrent,
//	        ReasonNamesExpired; contents ─▶ ReasonNamesUnreadable; repository ─▶ ReasonOtherRepository
//
// The test holds no list of an earlier fetch, so a list older than one the remote read before is the fetch's to refuse. A stage names a key
// by what it is, never by a hash. The screen says each code in its language (connection-test-words.ts).
const (
	HintWebPage = "hex_web_page"
	HintNoNames = "hex_no_names"
)

// The codes of the format's own stages.
const (
	ReasonKeyMissing        = "hex_key_missing"
	ReasonKeyListAbsent     = "hex_key_list_absent"
	ReasonKeyListExpired    = "hex_key_list_expired"
	ReasonKeyListUnverified = "hex_key_list_unverified"
	ReasonNamesUnverified   = "hex_names_unverified"
	ReasonNamesNotCurrent   = "hex_names_not_current"
	ReasonNamesExpired      = "hex_names_expired"
	ReasonNamesUnreadable   = "hex_names_unreadable"
	ReasonOtherRepository   = "hex_other_repository"
)

// The format's own stages of the test.
const (
	StageKeys  = "keys"
	StageNames = "names"
)

// The facts of the format's own stages, and the keys as facts name them.
const (
	factVerifiedBy   = "verifiedBy"
	factExpectedKey  = "expectedKey"
	factNotAfter     = "notAfter"
	factPackages     = "packages"
	factRepository   = "repositoryNamed"
	factCurrentUntil = "currentUntil"

	valueHexPMRootKeys = "hexpm_root_keys"
	valueRootKeys      = "upstream_root_keys"
	valuePublicKey     = "upstream_public_key"
	// valueNotStated is currentUntil of a repository with one public key, whose freshness no client checks.
	valueNotStated = "not_stated"
)

var (
	_ formats.ProbeHinter = remoteAdapter{}
	_ formats.ProbeStager = remoteAdapter{}
)

// ProbeHint reads the answer to the upstream test's probe of a Hex remote, its names.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone
	switch {
	case (absent || succeeded(a.Status)) && a.WebPage():
		return formats.ProbeHint{Code: HintWebPage, Message: a.Address + " answered with a web page, not as a Hex repository. Use the " +
			"repository's address, not its website's: hex.pm's is https://repo.hex.pm/."}, true
	case absent:
		return formats.ProbeHint{Code: HintNoNames, Message: strings.TrimSuffix(a.Address, pathNames) + " serves no names, the list of " +
			"packages every Hex repository has, so it is none. Use the address mix hex.repo add takes, such as https://repo.hex.pm/."}, true
	}
	return formats.ProbeHint{}, false
}

func succeeded(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

// ProbeStages implements [formats.ProbeStager]: the upstream's key lists, then names.
func (remoteAdapter) ProbeStages() []string { return []string{StageKeys, StageNames} }

// ProbeStageBytes implements [formats.ProbeStager]: names as a fill reads it.
func (remoteAdapter) ProbeStageBytes() int64 { return MaxDocumentBytes }

// ProbeStage implements [formats.ProbeStager].
func (remoteAdapter) ProbeStage(ctx context.Context, name string, r formats.ProbeRun) formats.ProbeVerdict {
	s := SettingsOf(r.Settings)
	switch name {
	case StageKeys:
		return probeKeys(ctx, s, r)
	case StageNames:
		lists, _ := r.Carry.(registry.KeyListFiles)
		return probeNames(ctx, s, lists, r.Answer)
	}
	return formats.ProbeVerdict{Code: ReasonNamesUnreadable, Message: "The Hex format has no stage " + name + "."}
}

// probeKeys reads the keys of the form and, for root keys, the upstream's key lists, which it carries to the stage names.
func probeKeys(ctx context.Context, s Settings, r formats.ProbeRun) formats.ProbeVerdict {
	keys, err := keysOf(s)
	if err != nil {
		return formats.ProbeVerdict{Code: ReasonKeyMissing, Message: sentenceOf(err)}
	}
	if keys.root == nil {
		return formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factVerifiedBy, Value: valuePublicKey}}}
	}
	now := time.Now()
	var lists registry.KeyListFiles
	for _, path := range [...]string{pathKeysIntermediate, pathKeysSigning} {
		file, refused := fetchKeyList(ctx, r, path)
		if refused != nil {
			return *refused
		}
		if path == pathKeysIntermediate {
			lists.Intermediate, err = file, registry.CheckIntermediate(file, nil, *keys.root, now)
		} else {
			lists.Signing, err = file, registry.CheckSigning(file, lists, *keys.root, now)
		}
		if err != nil {
			sentence := sentenceOf(keyListRefused(path, err))
			if errors.Is(err, registry.ErrKeyListExpired) {
				return formats.ProbeVerdict{Code: ReasonKeyListExpired, Message: sentence}
			}
			return formats.ProbeVerdict{
				Code: ReasonKeyListUnverified, Message: sentence, Facts: []formats.ProbeFact{{Name: factExpectedKey, Value: keyName(keys)}},
			}
		}
	}
	v := formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factVerifiedBy, Value: keyName(keys)}}, Carry: lists}
	if kl, err := registry.LoadKeyLists(lists, *keys.root, now); err == nil {
		v.Facts = append(v.Facts, formats.ProbeFact{Name: factNotAfter, Value: time.Unix(min(kl.Intermediate.ExpiresAt, kl.Signing.ExpiresAt), 0).UTC().Format(time.DateOnly)})
	}
	return v
}

// fetchKeyList fetches a key list through the test's client; a verdict where the upstream did not answer with one.
func fetchKeyList(ctx context.Context, r formats.ProbeRun, path string) ([]byte, *formats.ProbeVerdict) {
	a, err := r.Fetch(ctx, path, nil)
	switch {
	case err != nil:
		return nil, &formats.ProbeVerdict{Err: err}
	case a.Status == http.StatusNotFound || a.Status == http.StatusGone:
		return nil, &formats.ProbeVerdict{Code: ReasonKeyListAbsent, Message: sentenceOf(noKeyList(path))}
	case !succeeded(a.Status):
		return nil, &formats.ProbeVerdict{Code: ReasonKeyListAbsent, Message: a.Address + " answered " + strconv.Itoa(a.Status) +
			" for a list of the upstream's keys, which a remote with root keys reads."}
	case a.Cut || len(a.Body) > registry.KeyListBytes:
		return nil, &formats.ProbeVerdict{Code: ReasonKeyListUnverified, Message: sentenceOf(
			tooManyBytes(path, errs.BoundHexKeyListBytes, registry.KeyListBytes, max(int64(len(a.Body)), registry.KeyListBytes+1), nil))}
	}
	return a.Body, nil
}

// probeNames checks the probe's whole answer as a fill of names does (R-HEX-016) and says what it learned: the packages, the repository,
// the key and until when the list is current.
func probeNames(ctx context.Context, s Settings, lists registry.KeyListFiles, a formats.ProbeAnswer) formats.ProbeVerdict {
	keys, err := keysOf(s)
	if err != nil {
		return formats.ProbeVerdict{Code: ReasonKeyMissing, Message: sentenceOf(err)}
	}
	work := readMeter(ctx)
	defer work.Release()
	lim, err := chargedRead(work, len(a.Body))
	if err != nil {
		return formats.ProbeVerdict{Err: err}
	}
	freshness := oneLine(strings.Join(a.Header.Values(registry.FreshnessHeader), ", "))
	n, err := readNames(s, lists, &freshness, a.Body, time.Now(), lim, nil)
	if err != nil {
		if refused := lim.Refused(); refused != nil {
			return formats.ProbeVerdict{Err: refused}
		}
		v := formats.ProbeVerdict{Code: namesReason(err), Message: sentenceOf(err)}
		if v.Code == ReasonNamesUnverified {
			v.Facts = []formats.ProbeFact{{Name: factExpectedKey, Value: keyName(keys)}}
		}
		return v
	}
	until := valueNotStated
	if !n.Until.IsZero() {
		until = n.Until.UTC().Format("2006-01-02 15:04 UTC")
	}
	return formats.ProbeVerdict{Facts: []formats.ProbeFact{
		{Name: factPackages, Value: strconv.Itoa(n.Packages)},
		{Name: factRepository, Value: n.Repository},
		{Name: factVerifiedBy, Value: keyName(keys)},
		{Name: factCurrentUntil, Value: until},
	}}
}

// namesReason is the code of a refusal of names.
func namesReason(err error) string {
	switch {
	case errors.Is(err, registry.ErrBadSignature):
		return ReasonNamesUnverified
	case errors.Is(err, registry.ErrFreshnessExpired):
		return ReasonNamesExpired
	case errors.Is(err, registry.ErrUntrustedFreshness):
		return ReasonNamesNotCurrent
	case errors.Is(err, errOtherRepository):
		return ReasonOtherRepository
	}
	return ReasonNamesUnreadable
}

// keyName is a key as a stage names it: hex.pm's root keys, other root keys of the settings, or their public key.
func keyName(k upstreamKeys) string {
	switch {
	case k.root == nil:
		return valuePublicKey
	case k.root.MinVersion == registry.HexPM().MinVersion: // set for hex.pm's keys alone (registry.RootKeysOf)
		return valueHexPMRootKeys
	}
	return valueRootKeys
}

// sentenceOf is the sentence of a refusal, which names no secret and repeats no body.
func sentenceOf(err error) string {
	if e, ok := errs.As(err); ok && e.Detail != "" {
		return e.Detail
	}
	return "The upstream's file does not read."
}
