package manifest

import (
	"fmt"
	"strings"
	"testing"
)

// sigLayer is a layer of cosign's older layout: the simple-signing payload, its signature in an annotation (cosign v3.1.6
// pkg/oci/mutate AppendSignatures, which appends to the layers the .sig tag names).
func sigLayer(digest, signature string) string {
	return fmt.Sprintf(`{"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json","size":242,"digest":"sha256:%s",`+
		`"annotations":{"dev.cosignproject.cosign/signature":%q}}`, strings.Repeat(digest, 64), signature)
}

// sigManifest is an image manifest over a config of the seed and the layers.
func sigManifest(cfgSeed, extra string, layers ...string) string {
	return fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"config":{"mediaType":"application/vnd.oci.image.config.v1+json","size":233,`+
		`"digest":"sha256:%s"},"layers":[%s]%s}`, MediaTypeImageManifest, strings.Repeat(cfgSeed, 64), strings.Join(layers, ","), extra)
}

func entry(digest string) string {
	return fmt.Sprintf(`{"mediaType":%q,"digest":"sha256:%s","size":500,"artifactType":"application/vnd.cncf.notary.signature"}`,
		MediaTypeImageManifest, strings.Repeat(digest, 64))
}

func indexDoc(entries ...string) string {
	return fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"manifests":[%s]}`, MediaTypeImageIndex, strings.Join(entries, ","))
}

func TestR_OCI_055_ExtendsKeepsEveryLayerOrEntryInOrder(t *testing.T) {
	one := sigManifest("a", "", sigLayer("1", "MEUC-first"))
	for _, tc := range []struct {
		name       string
		prev, next string
		nextType   string
		want       bool
	}{
		{"a second signature appended, the config rewritten", one, sigManifest("b", "", sigLayer("1", "MEUC-first"), sigLayer("2", "MEUC-second")), "", true},
		{"the same layers, another config", one, sigManifest("b", "", sigLayer("1", "MEUC-first")), "", true},
		{"the keys of a kept layer in another order", one, sigManifest("b", "", `{"digest":"sha256:`+strings.Repeat("1", 64)+
			`","annotations":{"dev.cosignproject.cosign/signature":"MEUC-first"},"size":242,"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json"}`), "", true},
		{"the manifest's own annotations added", one, sigManifest("a", `,"annotations":{"k":"v"}`, sigLayer("1", "MEUC-first"), sigLayer("2", "x")), "", true},
		{"a layer fewer", sigManifest("a", "", sigLayer("1", "A"), sigLayer("2", "B")), sigManifest("a", "", sigLayer("1", "A")), "", false},
		{"the first signature dropped, a new one in its place", one, sigManifest("a", "", sigLayer("2", "MEUC-second")), "", false},
		{"a layer's signature replaced under the same digest", one, sigManifest("a", "", sigLayer("1", "MEUC-forged"), sigLayer("2", "x")), "", false},
		{"a layer's annotation removed", one, sigManifest("a", "", `{"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json","size":242,"digest":"sha256:`+
			strings.Repeat("1", 64)+`"}`), "", false},
		{"a layer inserted before the kept one", one, sigManifest("a", "", sigLayer("2", "x"), sigLayer("1", "MEUC-first")), "", false},
		{"a size written another way", one, sigManifest("a", "", strings.Replace(sigLayer("1", "MEUC-first"), `"size":242`, `"size":242.0`, 1)), "", false},
		{"an artifactType added", one, sigManifest("a", `,"artifactType":"application/x-other"`, sigLayer("1", "MEUC-first"), sigLayer("2", "x")), "", false},
		{"a subject added", one, sigManifest("a", `,"subject":{"mediaType":"`+MediaTypeImageManifest+`","digest":"sha256:`+strings.Repeat("9", 64)+`","size":5}`,
			sigLayer("1", "MEUC-first")), "", false},
		{"an index with an entry appended", indexDoc(entry("1")), indexDoc(entry("1"), entry("2")), MediaTypeImageIndex, true},
		{"an index with an entry dropped", indexDoc(entry("1"), entry("2")), indexDoc(entry("2")), MediaTypeImageIndex, false},
		{"an image manifest moved to an index", one, indexDoc(entry("1")), MediaTypeImageIndex, false},
		{"a next that is no manifest", one, `{"schemaVersion":2}`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prevType := MediaTypeImageManifest
			if strings.Contains(tc.prev, MediaTypeImageIndex) {
				prevType = MediaTypeImageIndex
			}
			nextType := tc.nextType
			if nextType == "" {
				nextType = MediaTypeImageManifest
			}
			if got := Extends([]byte(tc.prev), prevType, []byte(tc.next), nextType, limits()); got != tc.want {
				t.Fatalf("Extends = %v, want %v", got, tc.want)
			}
		})
	}
}
