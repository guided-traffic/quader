package config

import (
	"fmt"
	"strconv"
	"strings"
)

// ByteSize is a size in bytes. It reads "10GiB", "256MiB", "1KiB", "512" (bytes)
// and the decimal forms "KB", "MB", "GB" and "TB"; it prints the largest unit of
// either kind that divides it exactly, so 50,000,000,000 bytes read "50GB" and
// 1,073,741,824 "1GiB".
type ByteSize int64

// Byte size units.
const (
	KiB ByteSize = 1 << (10 * (iota + 1))
	MiB
	GiB
	TiB
)

type byteUnit struct {
	suffix string
	mult   ByteSize
}

// byteUnits is ordered so that a longer suffix is tried before its tail.
func byteUnits() []byteUnit {
	return []byteUnit{
		{"KiB", KiB},
		{"MiB", MiB},
		{"GiB", GiB},
		{"TiB", TiB},
		{"KB", 1000},
		{"MB", 1000 * 1000},
		{"GB", 1000 * 1000 * 1000},
		{"TB", 1000 * 1000 * 1000 * 1000},
		{"B", 1},
	}
}

// ParseByteSize parses the text form of a ByteSize.
func ParseByteSize(s string) (ByteSize, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty size")
	}
	mult := ByteSize(1)
	num := s
	for _, u := range byteUnits() {
		if strings.HasSuffix(s, u.suffix) {
			mult = u.mult
			num = strings.TrimSpace(strings.TrimSuffix(s, u.suffix))
			break
		}
	}
	n, err := strconv.ParseInt(num, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid size %q: want a non-negative integer with an optional unit B, KiB, MiB, GiB, TiB, KB, MB, GB or TB", s)
	}
	if mult != 1 && n > int64(^uint64(0)>>1)/int64(mult) {
		return 0, fmt.Errorf("size %q overflows", s)
	}
	return ByteSize(n) * mult, nil
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (b *ByteSize) UnmarshalText(text []byte) error {
	v, err := ParseByteSize(string(text))
	if err != nil {
		return err
	}
	*b = v
	return nil
}

// MarshalText implements encoding.TextMarshaler.
func (b ByteSize) MarshalText() ([]byte, error) { return []byte(b.String()), nil }

// String renders the size in the largest binary unit that divides it exactly.
func (b ByteSize) String() string {
	if b == 0 {
		return "0"
	}
	// The units from the largest down: a binary unit is larger than its decimal namesake.
	for _, u := range []byteUnit{{"TiB", TiB}, {"TB", 1e12}, {"GiB", GiB}, {"GB", 1e9}, {"MiB", MiB}, {"MB", 1e6}, {"KiB", KiB}, {"KB", 1e3}} {
		if b%u.mult == 0 {
			return strconv.FormatInt(int64(b/u.mult), 10) + u.suffix
		}
	}
	return strconv.FormatInt(int64(b), 10)
}
