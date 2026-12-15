package support

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"runtime/pprof"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// TestR_OPS_027_AProfileLosesItsStringLabels: a profile of three samples, two with a string label (a repository, a user, and one whose
// value is also a function's name) and two with the heap profile's numeric label bytes. The string labels leave their samples and
// their values leave the string table, unless another field names the same string; the numeric labels, the values and every index
// stay. Unit, milliseconds, a profile of about 150 bytes written by hand (Q-OPS-494).
func TestR_OPS_027_AProfileLosesItsStringLabels(t *testing.T) {
	table := []string{"", "samples", "count", "repository", "acme/secret-repo", "main.handle", "user", "alice-the-admin", "bytes", "main.go", "caller"}
	label := func(key, str, num, unit uint64) []byte {
		var b []byte
		b = protowire.AppendTag(b, labelKey, protowire.VarintType)
		b = protowire.AppendVarint(b, key)
		if str != 0 {
			b = protowire.AppendTag(b, labelStr, protowire.VarintType)
			b = protowire.AppendVarint(b, str)
		}
		if num != 0 {
			b = protowire.AppendTag(b, 3, protowire.VarintType)
			b = protowire.AppendVarint(b, num)
		}
		if unit != 0 {
			b = protowire.AppendTag(b, labelNumUnit, protowire.VarintType)
			b = protowire.AppendVarint(b, unit)
		}
		return b
	}
	sample := func(value uint64, labels ...[]byte) []byte {
		var b []byte
		b = protowire.AppendTag(b, 1, protowire.BytesType) // location_id, packed
		b = protowire.AppendBytes(b, protowire.AppendVarint(nil, 1))
		b = protowire.AppendTag(b, 2, protowire.BytesType) // value, packed
		b = protowire.AppendBytes(b, protowire.AppendVarint(nil, value))
		for _, l := range labels {
			b = protowire.AppendTag(b, sampleLabel, protowire.BytesType)
			b = protowire.AppendBytes(b, l)
		}
		return b
	}
	msg := func(fields ...uint64) []byte { // a message of varint fields: number, value, number, value …
		var b []byte
		for i := 0; i+1 < len(fields); i += 2 {
			b = protowire.AppendTag(b, protowire.Number(fields[i]), protowire.VarintType)
			b = protowire.AppendVarint(b, fields[i+1])
		}
		return b
	}
	var prof []byte
	add := func(num protowire.Number, v []byte) {
		prof = protowire.AppendTag(prof, num, protowire.BytesType)
		prof = protowire.AppendBytes(prof, v)
	}
	add(profSampleType, msg(1, 1, 2, 2))
	add(profSample, sample(10, label(3, 4, 0, 0), label(8, 0, 512, 8)))
	add(profSample, sample(20, label(6, 7, 0, 0), label(10, 5, 0, 0)))
	add(profSample, sample(30, label(8, 0, 64, 8)))
	add(profFunction, msg(1, 1, 2, 5, 3, 5, 4, 9))
	for _, s := range table {
		add(profStringTable, []byte(s))
	}

	out, err := profileWithoutLabels(gzipped(t, prof))
	if err != nil {
		t.Fatal(err)
	}
	raw := gunzipped(t, out)
	for _, secret := range []string{"acme/secret-repo", "alice-the-admin"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("the profile still holds %q", secret)
		}
	}
	var strs []string
	var labels []int
	var values []uint64
	if err := eachField(raw, func(num protowire.Number, typ protowire.Type, v []byte) error {
		switch num {
		case profStringTable:
			strs = append(strs, string(v))
		case profSample:
			n := 0
			err := eachField(v, func(sn protowire.Number, _ protowire.Type, sv []byte) error {
				switch sn {
				case sampleLabel:
					n++
				case 2:
					x, _ := protowire.ConsumeVarint(sv) // the packed values, one here
					values = append(values, x)
				}
				return nil
			})
			labels = append(labels, n)
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	wantStrs := []string{"", "samples", "count", "", "", "main.handle", "", "", "bytes", "main.go", ""}
	if !slices.Equal(strs, wantStrs) {
		t.Errorf("the string table:\n got %q\nwant %q", strs, wantStrs)
	}
	if !slices.Equal(values, []uint64{10, 20, 30}) || !slices.Equal(labels, []int{1, 0, 1}) {
		t.Errorf("the samples' values %v and label counts %v, want [10 20 30] and the numeric labels alone [1 0 1]", values, labels)
	}

	for name, bad := range map[string][]byte{"not gzip": []byte("profile"), "no protobuf": gzipped(t, []byte{0x12, 0x7f})} {
		if _, err := profileWithoutLabels(bad); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestR_OPS_027_AProfileWithoutStringLabelsPassesUnchanged: the runtime's heap profile carries numeric labels alone, and its protocol
// buffer leaves the rewrite byte for byte. Unit, milliseconds, the test process's heap profile of a few kilobytes.
func TestR_OPS_027_AProfileWithoutStringLabelsPassesUnchanged(t *testing.T) {
	var b bytes.Buffer
	if err := pprof.Lookup("heap").WriteTo(&b, 0); err != nil {
		t.Fatal(err)
	}
	out, err := profileWithoutLabels(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gunzipped(t, b.Bytes()), gunzipped(t, out)) {
		t.Error("the heap profile changed")
	}
}

// TestR_OPS_027_AGoroutineDumpCarriesNoProfilingLabel: Go 1.27 prints a goroutine's labels in its header in a dump; a replica's part
// holds the header without them. Unit, milliseconds, one dump of the test process.
func TestR_OPS_027_AGoroutineDumpCarriesNoProfilingLabel(t *testing.T) {
	const value = "acme-secret-repo"
	parked, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	go pprof.Do(context.Background(), pprof.Labels("repository", value, "note", "a b}: c"), func(context.Context) {
		close(parked)
		<-release
	})
	<-parked
	dumps, heap := 1, false
	in, err := Request{Name: "case", Include: IncludeInput{GoroutineDumps: &dumps, HeapProfile: &heap}}.Resolve(60)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := WriteReplicaPart(context.Background(), &buf, "0190d6f0-0000-7000-8000-000000000001", ReplicaSources{Name: "r", Role: "web"}, in, time.Minute); err != nil {
		t.Fatal(err)
	}
	var dump string
	for _, f := range untar(t, &buf) {
		if f.name == goroutineItem(1) {
			dump = f.body
		}
	}
	if !strings.Contains(dump, "TestR_OPS_027_AGoroutineDumpCarriesNoProfilingLabel") {
		t.Fatalf("the dump does not hold the labelled goroutine:\n%s", dump)
	}
	if strings.Contains(dump, value) || strings.Contains(dump, "a b") {
		t.Errorf("the dump holds a label's value:\n%s", dump)
	}

	if got := dumpWithoutLabels("goroutine 7 [select, 2 minutes] {note: \"a b}: c\", repository: acme}:\nmain.f()\ngoroutine 8 [running]:\n"); got !=
		"goroutine 7 [select, 2 minutes]:\nmain.f()\ngoroutine 8 [running]:\n" {
		t.Errorf("the headers: %q", got)
	}
}

func gzipped(t *testing.T, b []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func gunzipped(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
