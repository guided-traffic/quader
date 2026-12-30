package terraform

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The version lists of an upstream (R-TF-016, R-TF-017, Q-ARCH-1583): a document is checked for its size, its depth and its number of
// values, then read once from its start to its end, each version built as it comes and the one past maxUpstreamVersions refused before it
// is built. A registry's module list describes each version's root module and submodules, most of the document, which is passed over.

// maxUpstreamDocument bounds an upstream document Quader reads. On 2026-12-23 registry.terraform.io answered 227,579 bytes for the 518
// versions of the provider hashicorp/aws and 4.5 MB for the 108 versions of the module aztfmod/caf/azurerm, the largest found.
const maxUpstreamDocument = 16 << 20

// maxUpstreamVersions bounds the versions of a module or a provider an upstream lists. A variable, so that a test lowers it.
var maxUpstreamVersions = 20_000

// checkUpstream holds a document of the upstream to Quader's bounds before anything of it is built: 16 MiB, and the depth and the number
// of values every JSON document is held to (Q-ARCH-217).
func checkUpstream(doc []byte) error {
	if len(doc) > maxUpstreamDocument {
		return documentTooLarge(int64(len(doc)))
	}
	return untrusted.CheckJSON(doc, untrusted.Limits{})
}

// documentTooLarge is the refusal of an upstream's document of size bytes, above maxUpstreamDocument.
func documentTooLarge(size int64) error {
	return untrusted.TooLarge("it is larger than 16 MiB", errs.WithBound(errs.BoundUpstreamDocumentBytes, maxUpstreamDocument, size))
}

// documentRefused is the 502 of a document of the upstream that err refuses: in Quader's name for a bound, whose mark a failed download
// reads (remote-curation.md R-CUR-034), else that of a document that is not what the protocol sends, whose shape is given.
func documentRefused(what, shape string, err error) error {
	if e, ok := errs.As(err); ok && untrusted.IsTooLarge(err) {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "Quader does not read "+what+" of the upstream: "+e.Detail+".", errs.WithCause(err))
	}
	return upstreamBroken(what+" ("+shape+")", errs.WithCause(err))
}

// listReader reads the lists of an upstream's document that passed checkUpstream.
type listReader struct {
	doc []byte
	dec *json.Decoder
}

func newListReader(doc []byte) listReader {
	return listReader{doc: doc, dec: json.NewDecoder(bytes.NewReader(doc))}
}

// member reads the object that is the next value and calls each once per element of its list name, with the element next; every other
// member is passed over. listed is false for an object without the list and for null in the place of either. A list named twice is
// refused.
func (r listReader) member(name string, each func() error) (listed bool, err error) {
	if r.null() {
		return false, nil
	}
	// The members are bounded by the document's values, which were counted.
	err = untrusted.WalkObject(r.dec, untrusted.DefaultLimits().JSONMembers, func(key string) error {
		switch {
		case key != name || r.null():
			return nil
		case listed:
			return untrusted.Refused("the document names " + name + " twice")
		}
		listed = true
		return untrusted.WalkArray(r.dec, maxUpstreamVersions, each)
	})
	return listed, err
}

// null reports whether the next value is null.
func (r listReader) null() bool {
	return bytes.HasPrefix(bytes.TrimLeft(r.doc[r.dec.InputOffset():], " \t\r\n:,"), []byte("null"))
}

// end refuses data after the document.
func (r listReader) end() error {
	if _, err := r.dec.Token(); err != io.EOF {
		return untrusted.Refused("the document holds data after its first value")
	}
	return nil
}

// readProviderVersions reads the entries of a provider's version list, {"versions":[…]}; listed is false without the list.
func readProviderVersions(doc []byte) (out []providerVersionJSON, listed bool, err error) {
	if err := checkUpstream(doc); err != nil {
		return nil, false, err
	}
	r := newListReader(doc)
	listed, err = r.member("versions", func() error {
		var v providerVersionJSON
		if err := r.dec.Decode(&v); err != nil {
			return err
		}
		out = append(out, v)
		return nil
	})
	if err != nil || !listed {
		return nil, listed, err
	}
	return out, true, r.end()
}

// readModuleVersions reads the version numbers of the first module of a module's version list, {"modules":[{"versions":[{"version":…}]}]};
// listed is false without the list of modules. A module without versions has none.
func readModuleVersions(doc []byte) (out []string, listed bool, err error) {
	if err := checkUpstream(doc); err != nil {
		return nil, false, err
	}
	r := newListReader(doc)
	first := true
	listed, err = r.member("modules", func() error {
		if !first {
			return nil
		}
		first = false
		_, err := r.member("versions", func() error {
			var v struct {
				Version string `json:"version"`
			}
			if err := r.dec.Decode(&v); err != nil {
				return err
			}
			out = append(out, v.Version)
			return nil
		})
		return err
	})
	if err != nil || !listed {
		return nil, listed, err
	}
	return out, true, r.end()
}
