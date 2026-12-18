package entry

import (
	"regexp"
	"strconv"
	"time"
)

// reTimeParts is reTime with its parts captured: the date, the time of day with its seconds and their fraction, and the zone.
var reTimeParts = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})(?:[T ]([0-9]{2}):([0-9]{2})(?::([0-9]{2})(?:\.([0-9]{1,9}))?)?)?` +
	`(?: ?(Z|UTC|([+-])([0-9]{2}):?([0-9]{2})))?$`)

// Time reads a time member the entry kept (R-COMPOSER-005): the forms the check of time takes (2026-12-18, 2026-12-18 10:00:00, RFC 3339,
// a zone of Z, UTC or an offset), a time without a zone in UTC as Composer's loader reads it, and a day or an hour past its end carried
// over as PHP's DateTime carries it. ok is false for a text the check refuses.
func Time(s string) (time.Time, bool) {
	m := reTimeParts.FindStringSubmatch(s)
	if m == nil || !isTime(s) {
		return time.Time{}, false
	}
	n := func(i int) int {
		v, _ := strconv.Atoi(m[i]) // digits only, or empty for a part not written
		return v
	}
	nanos := 0
	if f := m[7]; f != "" {
		v, _ := strconv.Atoi((f + "000000000")[:9])
		nanos = v
	}
	zone := time.UTC
	if m[9] != "" {
		off := (n(10)*60 + n(11)) * 60
		if m[9] == "-" {
			off = -off
		}
		zone = time.FixedZone("", off)
	}
	t := time.Date(n(1), time.Month(n(2)), n(3), n(4), n(5), n(6), nanos, zone)
	return t.UTC(), true
}
