//go:build !linux

package imagescan

// limitFileSize has no RLIMIT_FSIZE of another process to set outside Linux; the scanner runs on Linux, a development machine relies on
// the watch of the working directory alone.
func limitFileSize(int, int64) error { return nil }
