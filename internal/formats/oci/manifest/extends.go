package manifest

import "github.com/guided-traffic/quader/internal/formats/untrusted"

// Extends reports whether the manifest next keeps everything the manifest prev attaches, in order (formats/oci.md R-OCI-055,
// Q-OCI-314): both read as manifests of one media type with the same artifactType and subject, and prev's layers (an image manifest)
// or entries (an index) are next's first ones, each descriptor equal in every field, its annotations included. A cosign signature is a
// layer whose annotations carry it, so a descriptor of the same digest with another annotation is another signature. The config and
// the manifest's own annotations may differ: cosign's append rewrites the config's diff_ids and history. A document that does not read
// as a manifest of its type extends nothing.
func Extends(prev []byte, prevType string, next []byte, nextType string, lim untrusted.Limits) bool {
	if prevType != nextType {
		return false
	}
	pm, pt, err := parseTree(prev, prevType, lim)
	if err != nil {
		return false
	}
	_, nt, err := parseTree(next, nextType, lim)
	if err != nil {
		return false
	}
	for _, k := range []string{"artifactType", "subject"} {
		a, inPrev := pt.obj[k]
		b, inNext := nt.obj[k]
		if inPrev != inNext || !equalNode(a, b) {
			return false
		}
	}
	list := "layers"
	if pm.Type == TypeIndex {
		list = "manifests"
	}
	kept, grown := pt.obj[list].arr, nt.obj[list].arr
	if len(grown) < len(kept) {
		return false
	}
	for i := range kept {
		if !equalNode(kept[i], grown[i]) {
			return false
		}
	}
	return true
}

// equalNode reports whether two JSON values are equal: the same kind, the same text of a string or a number (a number written
// another way is another value), equal elements in order, and objects with the same keys and equal values whatever their order.
func equalNode(a, b node) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case kindString, kindNumber:
		return a.s == b.s
	case kindBool:
		return a.b == b.b
	case kindArray:
		if len(a.arr) != len(b.arr) {
			return false
		}
		for i := range a.arr {
			if !equalNode(a.arr[i], b.arr[i]) {
				return false
			}
		}
		return true
	case kindObject:
		if len(a.obj) != len(b.obj) {
			return false
		}
		for k, v := range a.obj {
			w, ok := b.obj[k]
			if !ok || !equalNode(v, w) {
				return false
			}
		}
		return true
	}
	return true
}
