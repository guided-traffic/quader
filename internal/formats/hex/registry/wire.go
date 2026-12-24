package registry

import (
	"math"

	"google.golang.org/protobuf/encoding/protowire"
)

// field is one field of a message as read: its number, its wire type and its value.
type field struct {
	num protowire.Number
	typ protowire.Type
	v   uint64 // a varint, fixed32 or fixed64 value
	b   []byte // a length-delimited value
}

// reader walks the fields of one message within the budget its decode shares with the nested messages.
type reader struct {
	budget *budget
	seen   map[protowire.Number]bool
}

func newReader(budget *budget) *reader {
	return &reader{budget: budget, seen: map[protowire.Number]bool{}}
}

// walk calls known for each field of b in order and returns the fields it did not know, each as the bytes it came in, in their
// order. A field is consumed whole before known sees it, so a cut message is ErrMalformed whatever field it cuts.
func (r *reader) walk(b []byte, known func(f field) (bool, error)) ([]byte, error) {
	var unknown []byte
	for len(b) > 0 {
		start := b
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, ErrMalformed
		}
		b = b[n:]
		f := field{num: num, typ: typ}
		switch typ {
		case protowire.VarintType:
			f.v, n = protowire.ConsumeVarint(b)
		case protowire.Fixed32Type:
			var v uint32
			v, n = protowire.ConsumeFixed32(b)
			f.v = uint64(v)
		case protowire.Fixed64Type:
			f.v, n = protowire.ConsumeFixed64(b)
		case protowire.BytesType:
			f.b, n = protowire.ConsumeBytes(b)
		default: // a group: no Hex message has one, and proto2's groups are deprecated
			return nil, ErrMalformed
		}
		if n < 0 {
			return nil, ErrMalformed
		}
		b = b[n:]
		if err := r.budget.field(); err != nil {
			return nil, err
		}
		ok, err := known(f)
		if err != nil {
			return nil, err
		}
		if !ok {
			if err := r.budget.hold(len(start) - len(b)); err != nil {
				return nil, err
			}
			unknown = append(unknown, start[:len(start)-len(b)]...)
		}
	}
	if len(unknown) == 0 {
		return nil, nil
	}
	return unknown, nil
}

// once refuses a field that is no repeated field written a second time: protobuf takes the last, and two readers of one file
// would show two values.
func (r *reader) once(f field) error {
	if r.seen[f.num] {
		return ErrMalformed
	}
	r.seen[f.num] = true
	return nil
}

// need refuses a message without one of its required fields.
func (r *reader) need(nums ...protowire.Number) error {
	for _, n := range nums {
		if !r.seen[n] {
			return ErrMalformed
		}
	}
	return nil
}

// bytesOnce reads a singular length-delimited field.
func (r *reader) bytesOnce(f field) ([]byte, error) {
	if f.typ != protowire.BytesType {
		return nil, ErrMalformed
	}
	if err := r.once(f); err != nil {
		return nil, err
	}
	return f.b, nil
}

// stringOnce reads a singular string field. A string is kept as its bytes: names and versions are the caller's to check.
func (r *reader) stringOnce(f field) (string, error) {
	b, err := r.bytesOnce(f)
	if err == nil {
		err = r.budget.hold(len(b))
	}
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// strings reads one element of a repeated string field into the slice.
func (r *reader) strings(f field, into []string) ([]string, error) {
	b, err := repeatedBytes(f)
	if err == nil {
		err = r.budget.hold(len(b))
	}
	if err != nil {
		return into, err
	}
	return append(into, string(b)), nil
}

// varintOnce reads a singular varint field.
func (r *reader) varintOnce(f field) (uint64, error) {
	if f.typ != protowire.VarintType {
		return 0, ErrMalformed
	}
	if err := r.once(f); err != nil {
		return 0, err
	}
	return f.v, nil
}

// repeatedBytes checks the wire type of one element of a repeated length-delimited field.
func repeatedBytes(f field) ([]byte, error) {
	if f.typ != protowire.BytesType {
		return nil, ErrMalformed
	}
	return f.b, nil
}

// varints reads one element of a repeated varint field, or every element of its packed form: a reader takes both, whichever the
// .proto declares.
func (r *reader) varints(f field) ([]uint64, error) {
	switch f.typ {
	case protowire.VarintType:
		return []uint64{f.v}, nil
	case protowire.BytesType:
		var out []uint64
		for b := f.b; len(b) > 0; {
			v, n := protowire.ConsumeVarint(b)
			if n < 0 {
				return nil, ErrMalformed
			}
			if err := r.budget.field(); err != nil {
				return nil, err
			}
			out = append(out, v)
			b = b[n:]
		}
		return out, nil
	}
	return nil, ErrMalformed
}

// int32s reads a repeated int32 field, packed or not.
func (r *reader) int32s(f field, into []int32) ([]int32, error) {
	vs, err := r.varints(f)
	for _, v := range vs {
		into = append(into, int32(int64(v))) //nolint:gosec // protobuf's int32 is the low 32 bits of the varint
	}
	return into, err
}

// uint32s reads a repeated uint32 field, packed or not.
func (r *reader) uint32s(f field, into []uint32) ([]uint32, error) {
	vs, err := r.varints(f)
	for _, v := range vs {
		into = append(into, uint32(v)) //nolint:gosec // protobuf's uint32 is the low 32 bits of the varint
	}
	return into, err
}

// The writers append one field in hex_core's encoding: gpb writes fields by their number, a required field always and an optional
// one when it is set.

func putBytes(b []byte, num protowire.Number, v []byte) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendBytes(b, v)
}

func putString(b []byte, num protowire.Number, v string) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendString(b, v)
}

func putVarint(b []byte, num protowire.Number, v uint64) []byte {
	b = protowire.AppendTag(b, num, protowire.VarintType)
	return protowire.AppendVarint(b, v)
}

// putInt writes a signed int32 or int64 field: a negative value as the ten bytes of its 64-bit two's complement.
func putInt(b []byte, num protowire.Number, v int64) []byte {
	return putVarint(b, num, uint64(v)) //nolint:gosec // protobuf's int32 and int64 are written as the 64-bit two's complement
}

func putFloat(b []byte, num protowire.Number, v float32) []byte {
	b = protowire.AppendTag(b, num, protowire.Fixed32Type)
	return protowire.AppendFixed32(b, math.Float32bits(v))
}

// putPacked writes a repeated int32 field declared packed, nothing when it is empty.
func putPacked(b []byte, num protowire.Number, vs []int32) []byte {
	if len(vs) == 0 {
		return b
	}
	var p []byte
	for _, v := range vs {
		p = protowire.AppendVarint(p, uint64(int64(v))) //nolint:gosec // see putInt
	}
	return putBytes(b, num, p)
}

// countEntries counts the fields with the number num and the wire type bytes at the top of a message, up to one past limit; a
// message it cannot read to its end counts as past it (hex_registry.erl's check_signature_entries).
func countEntries(b []byte, num protowire.Number, limit int) int {
	count := 0
	for len(b) > 0 && count <= limit {
		n, typ, l := protowire.ConsumeTag(b)
		if l < 0 {
			return limit + 1
		}
		if typ == protowire.StartGroupType || typ == protowire.EndGroupType {
			return limit + 1
		}
		b = b[l:]
		v := protowire.ConsumeFieldValue(n, typ, b)
		if v < 0 {
			return limit + 1
		}
		b = b[v:]
		if n == num && typ == protowire.BytesType {
			count++
		}
	}
	return count
}
