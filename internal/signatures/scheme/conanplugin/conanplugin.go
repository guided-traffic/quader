// Package conanplugin reads whose signatures a Conan package signing plugin left in a revision (formats/conan.md R-CONAN-029, Q-CONAN-34):
// the method and the provider of each, as the plugin's file names them. The methods are the plugin's own, so nothing is verified and every
// signature is unsupported (scheme_unknown) under that name; a file nobody can read is malformed.
//
//	object   metadata/sign/pkgsign-signatures.json of a recipe or package revision (media type pkgsign.MediaType)
//	part     the signature in its list
//	subject  the revision's conanmanifest.txt, whose hash is the revision
package conanplugin

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/formats/conan/pkgsign"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki"
)

// Reads reports whether an object of a scheme Quader does not read is a plugin's file.
func Reads(in scheme.Input) bool { return in.MediaType == pkgsign.MediaType }

// Check names one signature of the file. An error is a read that could not run (it wraps [scheme.ErrTransient]).
func Check(ctx context.Context, in scheme.Input) (scheme.Output, error) {
	in.Limits = pki.Limits(in.Limits)
	rd := pki.NewReading(in)
	return pki.Refused(in, rd, check(ctx, in, rd))
}

func check(ctx context.Context, in scheme.Input, rd *pki.Reading) error {
	obj, err := pki.Object(ctx, in)
	if err != nil {
		return err
	}
	list, total, err := pkgsign.Parse(obj)
	switch {
	case untrusted.IsTooLarge(err):
		return pki.TooLarge("the signing plugin's file is larger than Quader reads")
	case err != nil:
		return pki.Malformed("the signing plugin's file is not the JSON Conan reads")
	}
	rd.Parts = len(list)
	if total > len(list) {
		rd.Signer.Cut = fmt.Sprintf("the file names %d signatures; the first %d are shown", total, len(list))
	}
	if in.Part < len(list) {
		rd.Signer.SchemeName = list[in.Part].String()
	}
	return pki.Unsupported(signatures.ReasonSchemeUnknown, "a signature of a Conan package signing plugin, which only the plugin verifies")
}
