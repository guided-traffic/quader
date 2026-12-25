package condapkg

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"

	"github.com/guided-traffic/quader/internal/errs"
)

// The members in which an index names a place for a file (Q-CONDA-80).
const (
	memberBaseURL = "base_url"
	memberURL     = "url"
	memberURLs    = "urls"
)

// AddressMember is whether a member of this exact name, at any depth of an index or a shard, names a place for a file: a client fetches
// from there, and a remote refuses the document (repodata.AddressError).
func AddressMember(name string) bool {
	return name == memberBaseURL || name == memberURL || name == memberURLs
}

// withoutAddresses is doc, a compact JSON document CompactJSON read, without the members that name an address, at any depth, and else
// byte for byte (Q-CONDA-4620): what an uploaded file says of itself goes into the index every client of the channel reads.
func withoutAddresses(doc json.RawMessage) (json.RawMessage, error) {
	var out bytes.Buffer
	if err := copyValue(&out, jsontext.NewDecoder(bytes.NewReader(doc))); err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conda: a compacted document does not read back", errs.WithCause(err))
	}
	return out.Bytes(), nil
}

// copyValue copies d's next value, whose depth CompactJSON bounded, without the members that name an address.
func copyValue(out *bytes.Buffer, d *jsontext.Decoder) error {
	begin := d.PeekKind()
	if begin != jsontext.KindBeginObject && begin != jsontext.KindBeginArray {
		v, err := d.ReadValue()
		out.Write(v)
		return err
	}
	if _, err := d.ReadToken(); err != nil {
		return err
	}
	out.WriteByte(byte(begin))
	end := jsontext.KindEndArray
	if begin == jsontext.KindBeginObject {
		end = jsontext.KindEndObject
	}
	for first := true; d.PeekKind() != end; {
		var name []byte // of a member, as written
		if begin == jsontext.KindBeginObject {
			v, err := d.ReadValue()
			if err != nil {
				return err
			}
			plain, err := jsontext.AppendUnquote(nil, v)
			if err != nil {
				return err
			}
			if AddressMember(string(plain)) {
				if err := d.SkipValue(); err != nil {
					return err
				}
				continue
			}
			name = append(bytes.Clone(v), ':')
		}
		if !first {
			out.WriteByte(',')
		}
		first = false
		out.Write(name)
		if err := copyValue(out, d); err != nil {
			return err
		}
	}
	_, err := d.ReadToken()
	out.WriteByte(byte(end))
	return err
}
