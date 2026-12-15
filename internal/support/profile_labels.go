package support

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

// The profiling labels of a replica's part (R-OPS-027, Q-OPS-494). A label is a key and a value that code attaches to a goroutine
// (runtime/pprof.Do and its kin); the runtime copies it into every CPU sample of the goroutine and, since Go 1.27, into the
// goroutine's header in a dump. Its value is whatever the code that set it was handed, a dependency's code included, so it could name a
// repository, a user or a token. The writer drops every string label before a profile or a dump enters the part: what a profile is
// read for (functions, files, lines, values) stays, and the runtime's numeric labels (the heap profile's bytes) stay with it.

// The field numbers of profile.proto (github.com/google/pprof/proto/profile.proto) that the rewrite reads.
const (
	profSampleType        = 1  // repeated ValueType
	profSample            = 2  // repeated Sample
	profMapping           = 3  // repeated Mapping
	profFunction          = 5  // repeated Function
	profStringTable       = 6  // repeated string
	profDropFrames        = 7  // int64, a string index
	profKeepFrames        = 8  // int64, a string index
	profPeriodType        = 11 // ValueType
	profComment           = 13 // repeated int64, string indexes
	profDefaultSampleType = 14 // int64, a string index

	sampleLabel = 3 // repeated Label

	labelKey     = 1 // int64, a string index
	labelStr     = 2 // int64, a string index; 0 for a numeric label
	labelNumUnit = 4 // int64, a string index
)

// stringRefs are the fields of a nested message that hold a string index, by the profile's field that holds the message; nil for a
// field that holds none.
func stringRefs(num protowire.Number) []protowire.Number {
	switch num {
	case profSampleType, profPeriodType:
		return []protowire.Number{1, 2} // ValueType: type, unit
	case profMapping:
		return []protowire.Number{5, 6} // Mapping: filename, build_id
	case profFunction:
		return []protowire.Number{2, 3, 4} // Function: name, system_name, filename
	}
	return nil
}

// profileWithoutLabels returns the gzip-compressed profile gz without its string labels. Every label whose value is a string leaves
// its sample, and each string of the table that only such a label named becomes empty, so the value is not in the file either; the
// indexes of the table stay as they are. Every other field passes byte for byte. A profile that does not parse is an error, never
// written as it is.
func profileWithoutLabels(gz []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, fmt.Errorf("the profile is not gzip: %w", err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("the profile is not gzip: %w", err)
	}
	used, dropped := map[uint64]bool{}, map[uint64]bool{}
	if err := eachField(raw, func(num protowire.Number, typ protowire.Type, v []byte) error {
		return noteStrings(num, typ, v, used, dropped)
	}); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(raw))
	var index uint64
	err = eachField(raw, func(num protowire.Number, typ protowire.Type, v []byte) error {
		switch {
		case num == profSample && typ == protowire.BytesType:
			s, err := sampleWithoutLabels(v)
			if err != nil {
				return err
			}
			out = protowire.AppendTag(out, num, typ)
			out = protowire.AppendBytes(out, s)
		case num == profStringTable && typ == protowire.BytesType:
			if dropped[index] && !used[index] {
				v = nil
			}
			index++
			out = protowire.AppendTag(out, num, typ)
			out = protowire.AppendBytes(out, v)
		default:
			out = appendField(out, num, typ, v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if _, err := zw.Write(out); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// noteStrings records the string indexes one field of the profile names: those a string label names in dropped, every other in used.
func noteStrings(num protowire.Number, typ protowire.Type, v []byte, used, dropped map[uint64]bool) error {
	switch {
	case num == profSample && typ == protowire.BytesType:
		return eachField(v, func(n protowire.Number, t protowire.Type, lv []byte) error {
			if n != sampleLabel || t != protowire.BytesType {
				return nil
			}
			l, err := varints(lv)
			if err != nil {
				return err
			}
			if l[labelStr] != 0 {
				dropped[l[labelKey]], dropped[l[labelStr]], dropped[l[labelNumUnit]] = true, true, true
				return nil
			}
			used[l[labelKey]], used[l[labelNumUnit]] = true, true
			return nil
		})
	case stringRefs(num) != nil && typ == protowire.BytesType:
		m, err := varints(v)
		if err != nil {
			return err
		}
		for _, f := range stringRefs(num) {
			used[m[f]] = true
		}
	case (num == profDropFrames || num == profKeepFrames || num == profDefaultSampleType || num == profComment) && typ == protowire.VarintType:
		x, _ := protowire.ConsumeVarint(v)
		used[x] = true
	case num == profComment && typ == protowire.BytesType: // packed
		for len(v) > 0 {
			x, n := protowire.ConsumeVarint(v)
			if n < 0 {
				return protowire.ParseError(n)
			}
			used[x] = true
			v = v[n:]
		}
	}
	return nil
}

// sampleWithoutLabels returns a Sample message without its string labels.
func sampleWithoutLabels(s []byte) ([]byte, error) {
	out := make([]byte, 0, len(s))
	err := eachField(s, func(num protowire.Number, typ protowire.Type, v []byte) error {
		if num == sampleLabel && typ == protowire.BytesType {
			l, err := varints(v)
			if err != nil {
				return err
			}
			if l[labelStr] != 0 {
				return nil
			}
		}
		out = appendField(out, num, typ, v)
		return nil
	})
	return out, err
}

// eachField calls fn with every field of the message b: its number, its wire type and its value (a varint's bytes, a length-delimited
// field's content without its length, a fixed field's bytes).
func eachField(b []byte, fn func(protowire.Number, protowire.Type, []byte) error) error {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return fmt.Errorf("the profile does not parse: %w", protowire.ParseError(n))
		}
		b = b[n:]
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			return fmt.Errorf("the profile does not parse: %w", protowire.ParseError(m))
		}
		v := b[:m]
		if typ == protowire.BytesType {
			v, _ = protowire.ConsumeBytes(v)
		}
		if err := fn(num, typ, v); err != nil {
			return err
		}
		b = b[m:]
	}
	return nil
}

// appendField appends one field as eachField handed it.
func appendField(out []byte, num protowire.Number, typ protowire.Type, v []byte) []byte {
	out = protowire.AppendTag(out, num, typ)
	if typ == protowire.BytesType {
		return protowire.AppendBytes(out, v)
	}
	return append(out, v...)
}

// varints returns the varint fields of a small message by number, the last value of a number winning, as protobuf reads a scalar.
func varints(b []byte) (map[protowire.Number]uint64, error) {
	out := map[protowire.Number]uint64{}
	err := eachField(b, func(num protowire.Number, typ protowire.Type, v []byte) error {
		if typ == protowire.VarintType {
			out[num], _ = protowire.ConsumeVarint(v)
		}
		return nil
	})
	return out, err
}

// dumpWithoutLabels returns a goroutine dump (debug=2) without the labels the runtime prints in a goroutine's header since Go 1.27:
// "goroutine 7 [select] {repository: acme}:" becomes "goroutine 7 [select]:". A header is one line, because the runtime quotes a key
// or a value that holds anything but letters, digits, '.', '/' and '_'; the status in brackets holds no ']'.
func dumpWithoutLabels(dump string) string {
	lines := strings.SplitAfter(dump, "\n")
	for i, l := range lines {
		body, nl := strings.CutSuffix(l, "\n")
		end := strings.Index(body, "] {")
		if !strings.HasPrefix(body, "goroutine ") || !strings.HasSuffix(body, "}:") || end < 0 {
			continue
		}
		lines[i] = body[:end+1] + ":"
		if nl {
			lines[i] += "\n"
		}
	}
	return strings.Join(lines, "")
}
