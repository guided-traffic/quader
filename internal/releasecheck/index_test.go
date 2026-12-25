package releasecheck

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// index is a chart repository index of the published one's shape whose chart quader has the entries, each its lines at the entry's
// indentation.
func index(entries ...string) string {
	var b strings.Builder
	b.WriteString("apiVersion: v1\nentries:\n  quader-bastion:\n  - created: \"2026-12-24T10:00:00Z\"\n    version: 9.9.9\n  quader:\n")
	for _, e := range entries {
		b.WriteString("  - apiVersion: v2\n    description: the chart\n    name: quader\n")
		for l := range strings.Lines(e) {
			b.WriteString("    " + strings.TrimSpace(l) + "\n")
		}
		b.WriteString("    urls:\n    - https://charts.example/quader.tgz\n")
	}
	b.WriteString("generated: \"2026-12-25T07:42:26Z\"\n")
	return b.String()
}

func entry(version, created string) string {
	return fmt.Sprintf("version: %s\ncreated: %q", version, created)
}

func TestR_OPS_1080_TheNewestReleaseOfAnIndex(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatal(err)
		}
		return v.UTC()
	}
	for name, c := range map[string]struct {
		doc  string
		want Release
	}{
		"the highest number wins, wherever it stands and whatever its date": {
			index(entry("0.399.9", "2026-12-26T01:00:00Z"), entry("0.400.0", "2026-12-25T07:42:26.265402+01:00"), entry("0.399.10", "2026-12-24T01:00:00Z")),
			Release{"v0.400.0", at("2026-12-25T06:42:26.265402Z")},
		},
		"a pre-release and build metadata are not offered": {
			index(entry("1.0.0-rc.1", "2026-12-25T01:00:00Z"), entry("1.0.0+build.7", "2026-12-25T01:00:00Z"), entry("0.9.1", "2026-12-20T01:00:00Z")),
			Release{"v0.9.1", at("2026-12-20T01:00:00Z")},
		},
		"a malformed entry does not hide the others": {
			index("version: [1, 2]", "version: v2.0.0", "version: 01.2.3", "version: 1.2", "version: 9999999999.0.0", "created: x", entry("0.1.0", "2026-10-01T00:00:00Z")),
			Release{"v0.1.0", at("2026-10-01T00:00:00Z")},
		},
		"an entry without a usable time has none": {
			index(entry("0.2.0", "yesterday")), Release{Version: "v0.2.0"},
		},
		"an alias is not followed": {
			"entries:\n  quader:\n  - &a\n    version: 0.3.0\n  - *a\n", Release{Version: "v0.3.0"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Newest([]byte(c.doc))
			if err != nil || got.Version != c.want.Version || !got.At.Equal(c.want.At) {
				t.Errorf("got %+v, %v; want %+v", got, err, c.want)
			}
		})
	}
}

func TestR_OPS_1080_AnIndexThatIsNotUsed(t *testing.T) {
	for name, c := range map[string]struct {
		doc  string
		want error
	}{
		"empty":                  {"", ErrUnreadable},
		"an error page":          {"<!DOCTYPE html>\n<html><body>Not found</body></html>", ErrUnreadable},
		"broken YAML":            {"entries: [", ErrUnreadable},
		"a list":                 {"- entries", ErrUnreadable},
		"another chart alone":    {"entries:\n  other:\n  - version: 1.0.0\n", ErrUnreadable},
		"entries that are a map": {"entries:\n  quader:\n    version: 1.0.0\n", ErrUnreadable},
		"pre-releases alone":     {index(entry("1.0.0-rc.1", "2026-12-25T01:00:00Z")), ErrUnreadable},
		// Refused by its count of nodes before a tree is built: 3 MiB of "[" and "," would be some 3 million nodes.
		"few bytes and many nodes": {"entries: [" + strings.Repeat("[],", 1<<20) + "]", ErrTooLarge},
		"over the bound of bytes":  {index(entry("1.0.0", "2026-12-25T01:00:00Z")) + strings.Repeat("#", MaxIndexBytes), ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := Newest([]byte(c.doc)); !errors.Is(err, c.want) || got != (Release{}) {
				t.Errorf("got %+v, %v; want %v", got, err, c.want)
			}
		})
	}
}

func TestR_OPS_1080_HowTheRunningVersionStands(t *testing.T) {
	for _, c := range []struct {
		running, newest string
		want            Standing
	}{
		{"v0.400.0", "v0.400.0", StandingNewest},
		{"v0.399.10", "v0.400.0", StandingBehind},
		{"v0.399.9", "v0.399.10", StandingBehind}, // by number, not by text
		{"v0.400.1", "v0.400.0", StandingAhead},
		{"dev", "v0.400.0", StandingDevelopment},
		{"v0.400.0-3-gabc1234", "v0.400.0", StandingDevelopment},
		{"0.400.0", "v0.400.0", StandingDevelopment}, // a version carries the v
	} {
		if got := Compare(c.running, c.newest); got != c.want {
			t.Errorf("Compare(%s, %s) = %s, want %s", c.running, c.newest, got, c.want)
		}
	}
}
