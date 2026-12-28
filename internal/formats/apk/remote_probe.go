package apk

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The connection test's stage Signature of an apk remote (formats/alpine.md R-APK-017, Q-ARCH-1335): a key of the form's
// apk.upstreamKeys verifies the probe's index and its entries read, or the stage fails naming the key the index names.

// probeIndexBytes bounds the index the test reads: Alpine's v3.25/community/x86_64/APKINDEX.tar.gz is 2,513,441 bytes (2026-12-17).
const probeIndexBytes = 16 << 20

// probeIndexLimits bound what the probe's index decompresses to: no more than a fill's.
var probeIndexLimits = untrusted.Limits{UncompressedBytes: 64 << 20}

// probeIndexUnreadable is the stage's code of an answer that is no index apk reads: the probe path's file is something else.
const probeIndexUnreadable = "apk_index_unreadable"

// Fact names of the stage Signature.
const (
	factSignedBy = "signedBy"
	factKeyID    = "keyId"
	factPackages = "packages"
)

var _ formats.ProbeVerifier = remoteAdapter{}

func (remoteAdapter) ProbeBodyBytes() int64 { return probeIndexBytes }

// ProbeVerify verifies the probe's index with the keys of the member (R-APK-017). The probe asks an APKINDEX.tar.gz, or the v3 index
// a preset's probe path names (OpenWrt's packages.adb, signed with an ECDSA P-256 key). What it reads and decodes is charged to the test
// (ADR-939), whose refusal for want of memory stands before the verdict.
func (remoteAdapter) ProbeVerify(a formats.ProbeAnswer, settings json.RawMessage) formats.ProbeVerdict {
	keys, err := keysOf(settings)
	if err != nil {
		return verdictOf(a, err)
	}
	v3 := strings.HasSuffix(a.Address, ".adb")
	f, key, err := verifiedIndex(a.Body, v3, keys, probeIndexLimits, a.Charge)
	if err != nil {
		return verdictOf(a, err)
	}
	return formats.ProbeVerdict{Facts: []formats.ProbeFact{
		{Name: factSignedBy, Value: key.Algorithm + " " + strconv.Itoa(key.Bits)},
		{Name: factKeyID, Value: hex.EncodeToString(key.ID[:])},
		{Name: factPackages, Value: strconv.Itoa(len(f.entries()))},
	}}
}

// verdictOf is the failed stage of an error of the verification: apk_upstream_signature_invalid with its sentence, or
// apk_index_unreadable for an answer that is no index, or whose entries do not read though a key verifies it; an index refused for its
// pkgname-spec has that code too and a sentence of its own.
func verdictOf(a formats.ProbeAnswer, err error) formats.ProbeVerdict {
	e, ok := errs.As(err)
	if !ok {
		return formats.ProbeVerdict{Code: probeIndexUnreadable, Message: "GET " + a.Address + " answered no index apk reads"}
	}
	if e.Code == errs.CodeAPKUpstreamSignatureInvalid {
		return formats.ProbeVerdict{Code: e.Code, Message: e.Detail}
	}
	if errors.Is(err, errSentElsewhere) {
		return formats.ProbeVerdict{Code: probeIndexUnreadable, Message: "GET " + a.Address + " answered an index Quader does not take. " + e.Detail}
	}
	return formats.ProbeVerdict{Code: probeIndexUnreadable, Message: "GET " + a.Address + " answered no index apk reads: " + e.Detail}
}
