// Package repokeys is the custody of the signing keys of every repository whose format signs an index it builds
// (repositories-and-proxy.md R-REPO-080, formats/rpm.md Q-RPM-12): Debian's InRelease, RPM's repomd.xml.asc. A format declares its keys
// in its descriptor (formats.Descriptor.SigningKeys, ADR-692) and the composition root binds the declaration with the format's hooks
// ([Bind]); the custody is the same for every format.
//
//	what                       where                 differs per format
//	the key's material         Kind (kind.go)        the kind: openpgp (openpgp.go); Alpine's rsa adds one
//	which keys sign, are served Rotation (keyset.go) co-sign (Debian) or announce (RPM)
//	what a key change does     Format.Changed        the format raises its index's change sequence and enqueues a build
//	states, sealing, events    custody.go            nothing
//	the journal's replay       journal.go            nothing
//	the re-seal walk           reseal.go             nothing
//
// A private key lives in repo_signing_keys.private_key, sealed with the stored-secret key ring and bound to its row (R-ARCH-021). It is
// opened only by [Custody.Signers] for one signing call of an index build and by the self-certification of a generated or imported key;
// no answer, log line, event or journal entry holds it, and no operation signs data a caller chooses.
//
// The decisions of every operation are pure functions of a repository's key set (keyset.go), which the unit tests run over a fake kind
// and a store in memory; the statements are queries/repo_keys.sql behind [rowStore] (store.go).
package repokeys
