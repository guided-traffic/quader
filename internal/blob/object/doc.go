// Package object is the object-store port of the blob store (R-STOR-030 to R-STOR-033): the [Store]
// interface, its values (Info, Checksum, Metadata, Part, ListPage, Link) and the classification of its
// errors ([StoreError], [ErrNotFound], [ErrCircuitOpen]). It imports the standard library only.
//
// internal/blob/s3 implements it, internal/blob/blobtest has an in-memory implementation, and internal/blob
// builds the store on it. It is a package of its own so that a client of an object store (the Bastion's cache)
// needs nothing of the blob store.
package object
