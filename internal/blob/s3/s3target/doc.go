// Package s3target is the backup half of the S3 adapter: [Target], the target.Store of the backup lane over one
// bucket (R-BAK-002), and [BlobSink], the blob store `quader backup restore` writes (R-BAK-021). Both run on an
// [s3.Client] of internal/blob/s3 and use its exported fields and helpers.
//
// It is a package of its own so that the client half, which the Bastion shares, does not carry the backup lane: a
// build that imports internal/blob/s3 alone has no backup target in it.
package s3target
