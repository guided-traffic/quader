package apktest

import (
	"bytes"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ReadIndexV2 opens and decodes an APKINDEX.tar.gz within the default sizes, whatever it compresses by; its signature is the caller's to verify.
func ReadIndexV2(doc []byte) (*apkindex.Index, error) {
	x, err := apkindex.OpenOwn(doc, untrusted.Limits{})
	if err != nil {
		return nil, err
	}
	return x.Decode(apkfile.NewBudget(apkfile.MaxDecodedBytes, nil))
}

// ReadIndexV3 opens and decodes a Packages.adb within the default sizes, whatever it compresses by; its signature is the caller's to verify.
func ReadIndexV3(doc []byte) (*adb.Index, error) {
	x, err := adb.OpenOwnIndex(bytes.NewReader(doc), untrusted.Limits{}, nil)
	if err != nil {
		return nil, err
	}
	return x.Decode(apkfile.NewBudget(apkfile.MaxDecodedBytes, nil))
}
