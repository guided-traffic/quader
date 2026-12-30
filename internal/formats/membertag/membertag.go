// Package membertag makes the tag that stands for a member of a virtual repository in an answer that has to tell its members apart: a
// path, an id or a URL never carries the member's key (endpoints.md R-EP-018, bastion.md R-BAS-114). A format asks formats.MemberTag;
// an index job, whose layer imports no contract, asks Of.
package membertag

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

// Len is the length of a tag: a handler finds the member by the tag alone, and with 16 hex digits no two of a virtual repository's
// members meet in one.
const Len = 16

// Of is the tag of the member with the repository row ID: the first 16 hex digits of the SHA-256 of "quader-member:<row ID>". It has no
// key and follows the row: a member keeps its tag when its key changes and has the same one in every virtual repository.
func Of(repoID int64) string {
	sum := sha256.Sum256([]byte("quader-member:" + strconv.FormatInt(repoID, 10)))
	return hex.EncodeToString(sum[:Len/2])
}

// Valid reports whether s has the form of a tag: 16 lower-case hex digits.
func Valid(s string) bool {
	if len(s) != Len {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
