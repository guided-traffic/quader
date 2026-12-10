// Package blobtest is an in-memory object.Store with fault injection, for
// the unit tests of the packages that use the blob store. It follows the
// behaviour the conformance check asks of a real store (strong consistency,
// atomic keys, multipart objects visible on completion only) and the rules of
// S3 that matter to quader: parts below 5 MiB except the last are refused, and a
// payload checksum that does not match fails the request.
package blobtest

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // S3 ETags and Content-MD5
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	blobobject "github.com/guided-traffic/quader/internal/blob/object"
)

type object struct {
	data     []byte
	meta     blobobject.Metadata
	modified time.Time
}

type upload struct {
	key       string
	meta      blobobject.Metadata
	initiated time.Time
	parts     map[int][]byte
}

// Store is the in-memory object store. The zero value is not usable: use New.
type Store struct {
	// MinPartSize is the smallest part but the last; New sets 5 MiB, a test may
	// lower it to keep its data small.
	MinPartSize int
	// Now is the clock of LastModified and upload initiation.
	Now func() time.Time
	// UnknownSize makes Get report ObjectInfo.Size -1, as a response without
	// Content-Length does.
	UnknownSize bool
	// DropMetadata makes the store keep no object metadata, as a store without user metadata: a write with metadata succeeds and
	// Head and Get answer none (the start check finds metadata: false, R-STOR-035).
	DropMetadata bool
	// CopyKeepsMetadata makes a copy keep its source's metadata when it is asked to replace it (copyReplacesMetadata: false).
	CopyKeepsMetadata bool
	// SSE and SSEKMSKeyID are the server-side encryption Head and Get report for every object, as a bucket's default encryption
	// would (x-amz-server-side-encryption, R-STOR-035); empty reports none.
	SSE, SSEKMSKeyID string

	mu      sync.Mutex
	objects map[string]*object
	uploads map[string]*upload
	nextID  int
	fault   func(op, key string) error
	getBody func(io.ReadCloser) io.ReadCloser
	counts  map[string]int

	// links is the signing of the store's links (presign.go).
	links linkSigner

	// endpoint and bucket place the store among the buckets of one endpoint (NewEndpoint); nil for a store of its own.
	endpoint *Endpoint
	bucket   string
}

var _ blobobject.Store = (*Store)(nil)

// New returns an empty store.
func New() *Store {
	return &Store{MinPartSize: 5 << 20, Now: time.Now, objects: map[string]*object{}, uploads: map[string]*upload{}, counts: map[string]int{}}
}

// SetFault installs a function called before every operation with its name
// ("put", "create_multipart", "upload_part", "complete_multipart",
// "abort_multipart", "copy", "head", "get", "delete", "delete_many", "list",
// "list_multipart") and key; a non-nil error is returned instead of the
// operation. Pass nil to remove it.
func (s *Store) SetFault(f func(op, key string) error) {
	s.mu.Lock()
	s.fault = f
	s.mu.Unlock()
}

// SetGetBody wraps the body of every Get, to inject a failure in the middle of
// a download. Pass nil to remove it.
func (s *Store) SetGetBody(f func(io.ReadCloser) io.ReadCloser) {
	s.mu.Lock()
	s.getBody = f
	s.mu.Unlock()
}

// Count returns how many times an operation ran (faulted calls included).
func (s *Store) Count(op string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counts[op]
}

// Keys lists the object keys with a prefix, sorted.
func (s *Store) Keys(prefix string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for k := range s.objects {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// Data returns a copy of an object's bytes.
func (s *Store) Data(key string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[key]
	if !ok {
		return nil, false
	}
	return bytes.Clone(o.data), true
}

// Set writes an object directly, without counting: tests plant orphans and
// corrupt content with it.
func (s *Store) Set(key string, data []byte, modified time.Time) {
	s.mu.Lock()
	s.objects[key] = &object{data: bytes.Clone(data), modified: modified}
	s.mu.Unlock()
}

// OpenUploads returns the number of unfinished multipart uploads.
func (s *Store) OpenUploads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.uploads)
}

func (s *Store) enter(op, key string) error {
	s.mu.Lock()
	s.counts[op]++
	f := s.fault
	s.mu.Unlock()
	if f != nil {
		return f(op, key)
	}
	return nil
}

func badDigest(op, key string) error {
	return &blobobject.StoreError{Op: op, Key: key, Code: "BadDigest", Status: 400, Kind: blobobject.KindOther}
}

func checkSum(op, key string, data []byte, sum blobobject.Checksum) error {
	switch sum.Algorithm {
	case "sha256":
		h := sha256.Sum256(data)
		if !bytes.Equal(h[:], sum.Value) {
			return badDigest(op, key)
		}
	case "md5":
		h := md5.Sum(data) //nolint:gosec // see imports
		if !bytes.Equal(h[:], sum.Value) {
			return badDigest(op, key)
		}
	}
	return nil
}

func etag(data []byte) string {
	h := md5.Sum(data) //nolint:gosec // see imports
	return `"` + hex.EncodeToString(h[:]) + `"`
}

// Put implements object.Store.
func (s *Store) Put(_ context.Context, key string, body io.ReadSeeker, size int64, sum blobobject.Checksum, md blobobject.Metadata) error {
	if err := s.enter("put", key); err != nil {
		return err
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	if int64(len(data)) != size {
		return fmt.Errorf("body has %d bytes, declared %d", len(data), size)
	}
	if err := checkSum("PutObject", key, data, sum); err != nil {
		return err
	}
	s.mu.Lock()
	s.objects[key] = &object{data: data, meta: s.kept(md), modified: s.Now()}
	s.mu.Unlock()
	return nil
}

// kept is the metadata a write keeps: none with DropMetadata. The caller holds the lock or the field does not change.
func (s *Store) kept(md blobobject.Metadata) blobobject.Metadata {
	if s.DropMetadata {
		return nil
	}
	return cloneMeta(md)
}

// CreateMultipart implements object.Store.
func (s *Store) CreateMultipart(_ context.Context, key, _ string, md blobobject.Metadata) (string, error) {
	if err := s.enter("create_multipart", key); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	id := "upload-" + strconv.Itoa(s.nextID)
	s.uploads[id] = &upload{key: key, meta: s.kept(md), initiated: s.Now(), parts: map[int][]byte{}}
	return id, nil
}

// UploadPart implements object.Store.
func (s *Store) UploadPart(_ context.Context, key, id string, number int, body io.ReadSeeker, size int64, sum blobobject.Checksum) (blobobject.Part, error) {
	if err := s.enter("upload_part", key); err != nil {
		return blobobject.Part{}, err
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return blobobject.Part{}, err
	}
	if int64(len(data)) != size {
		return blobobject.Part{}, fmt.Errorf("part has %d bytes, declared %d", len(data), size)
	}
	if err := checkSum("UploadPart", key, data, sum); err != nil {
		return blobobject.Part{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.uploads[id]
	if !ok || u.key != key {
		return blobobject.Part{}, &blobobject.StoreError{Op: "UploadPart", Key: key, Code: "NoSuchUpload", Status: 404, Kind: blobobject.KindOther}
	}
	u.parts[number] = data
	return blobobject.Part{Number: number, ETag: etag(data), Size: size}, nil
}

// CompleteMultipart implements object.Store.
func (s *Store) CompleteMultipart(_ context.Context, key, id string, parts []blobobject.Part) error {
	if err := s.enter("complete_multipart", key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.uploads[id]
	if !ok || u.key != key {
		return &blobobject.StoreError{Op: "CompleteMultipartUpload", Key: key, Code: "NoSuchUpload", Status: 404, Kind: blobobject.KindOther}
	}
	var all []byte
	for i, p := range parts {
		if i > 0 && p.Number <= parts[i-1].Number {
			return &blobobject.StoreError{Op: "CompleteMultipartUpload", Key: key, Code: "InvalidPartOrder", Status: 400, Kind: blobobject.KindOther}
		}
		data, ok := u.parts[p.Number]
		if !ok || etag(data) != p.ETag {
			return &blobobject.StoreError{Op: "CompleteMultipartUpload", Key: key, Code: "InvalidPart", Status: 400, Kind: blobobject.KindOther}
		}
		if i < len(parts)-1 && len(data) < s.MinPartSize {
			return &blobobject.StoreError{Op: "CompleteMultipartUpload", Key: key, Code: "EntityTooSmall", Status: 400, Kind: blobobject.KindOther}
		}
		all = append(all, data...)
	}
	delete(s.uploads, id)
	s.objects[key] = &object{data: all, meta: u.meta, modified: s.Now()}
	return nil
}

// AbortMultipart implements object.Store.
func (s *Store) AbortMultipart(_ context.Context, key, id string) error {
	if err := s.enter("abort_multipart", key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.uploads, id)
	return nil
}

// Copy implements object.Store.
func (s *Store) Copy(_ context.Context, srcKey, dstKey string, size int64, md blobobject.Metadata) error {
	if err := s.enter("copy", srcKey); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[srcKey]
	if !ok {
		return blobobject.ErrNotFound
	}
	if size >= 0 && int64(len(o.data)) != size {
		return fmt.Errorf("copy of %s: the object has %d bytes, declared %d", srcKey, len(o.data), size)
	}
	if s.CopyKeepsMetadata {
		md = nil
	}
	c := copied(o, md, s.Now())
	c.meta = s.kept(c.meta)
	s.objects[dstKey] = c
	return nil
}

// Head implements object.Store.
func (s *Store) Head(_ context.Context, key string) (blobobject.Info, error) {
	if err := s.enter("head", key); err != nil {
		return blobobject.Info{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[key]
	if !ok {
		return blobobject.Info{}, blobobject.ErrNotFound
	}
	return blobobject.Info{
		Key: key, Size: int64(len(o.data)), ETag: etag(o.data), LastModified: o.modified, Metadata: cloneMeta(o.meta),
		SSE: s.SSE, SSEKMSKeyID: s.SSEKMSKeyID,
	}, nil
}

// Get implements object.Store.
func (s *Store) Get(_ context.Context, key string, rng *blobobject.ByteRange) (io.ReadCloser, blobobject.Info, error) {
	if err := s.enter("get", key); err != nil {
		return nil, blobobject.Info{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[key]
	if !ok {
		return nil, blobobject.Info{}, blobobject.ErrNotFound
	}
	info := blobobject.Info{
		Key: key, Size: int64(len(o.data)), ETag: etag(o.data), LastModified: o.modified, Metadata: cloneMeta(o.meta),
		SSE: s.SSE, SSEKMSKeyID: s.SSEKMSKeyID,
	}
	if s.UnknownSize {
		info.Size = -1
	}
	data := o.data
	if rng != nil {
		if rng.Offset >= int64(len(data)) {
			return nil, info, &blobobject.StoreError{Op: "GetObject", Key: key, Code: "InvalidRange", Status: 416, Kind: blobobject.KindOther}
		}
		end := int64(len(data))
		if rng.Length >= 0 {
			end = min(end, rng.Offset+rng.Length)
		}
		data = data[rng.Offset:end]
	}
	body := io.NopCloser(bytes.NewReader(bytes.Clone(data)))
	if s.getBody != nil {
		return s.getBody(body), info, nil
	}
	return body, info, nil
}

// Delete implements object.Store.
func (s *Store) Delete(_ context.Context, key string) error {
	if err := s.enter("delete", key); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.objects, key)
	s.mu.Unlock()
	return nil
}

// DeleteMany implements object.Store.
func (s *Store) DeleteMany(_ context.Context, keys []string) ([]blobobject.DeleteFailure, error) {
	if err := s.enter("delete_many", ""); err != nil {
		return nil, err
	}
	if len(keys) > 1000 {
		return nil, &blobobject.StoreError{Op: "DeleteObjects", Code: "MalformedXML", Status: 400, Kind: blobobject.KindOther}
	}
	s.mu.Lock()
	for _, k := range keys {
		delete(s.objects, k)
	}
	s.mu.Unlock()
	return nil, nil
}

// List implements object.Store.
func (s *Store) List(_ context.Context, prefix string, opts blobobject.ListOptions) (blobobject.ListPage, error) {
	if err := s.enter("list", prefix); err != nil {
		return blobobject.ListPage{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var keys []string
	for k := range s.objects {
		if strings.HasPrefix(k, prefix) && k > opts.StartAfter && k > opts.Token {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	limit := opts.Max
	if limit <= 0 {
		limit = 1000
	}
	var page blobobject.ListPage
	seen := map[string]bool{}
	for i, k := range keys {
		if len(page.Objects)+len(page.Prefixes) >= limit {
			page.Next = keys[i-1]
			break
		}
		if opts.Delimiter != "" {
			if j := strings.Index(k[len(prefix):], opts.Delimiter); j >= 0 {
				p := k[:len(prefix)+j+len(opts.Delimiter)]
				if !seen[p] {
					seen[p] = true
					page.Prefixes = append(page.Prefixes, p)
				}
				continue
			}
		}
		o := s.objects[k]
		page.Objects = append(page.Objects, blobobject.Info{Key: k, Size: int64(len(o.data)), ETag: etag(o.data), LastModified: o.modified})
	}
	return page, nil
}

// ListMultipart implements object.Store.
func (s *Store) ListMultipart(_ context.Context, prefix string) ([]blobobject.MultipartUpload, error) {
	if err := s.enter("list_multipart", prefix); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []blobobject.MultipartUpload
	for id, u := range s.uploads {
		if strings.HasPrefix(u.key, prefix) {
			out = append(out, blobobject.MultipartUpload{Key: u.key, UploadID: id, Initiated: u.initiated})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UploadID < out[j].UploadID })
	return out, nil
}

var _ blobobject.MultipartPager = (*Store)(nil)

// ListMultipartPage implements object.MultipartPager: the uploads in order of key and id, max at a time.
func (s *Store) ListMultipartPage(ctx context.Context, prefix string, after blobobject.MultipartMarker, max int) ([]blobobject.MultipartUpload, blobobject.MultipartMarker, error) {
	all, err := s.ListMultipart(ctx, prefix)
	if err != nil {
		return nil, blobobject.MultipartMarker{}, err
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Key != all[j].Key {
			return all[i].Key < all[j].Key
		}
		return all[i].UploadID < all[j].UploadID
	})
	var out []blobobject.MultipartUpload
	for _, u := range all {
		if after.Key != "" && (u.Key < after.Key || (u.Key == after.Key && u.UploadID <= after.UploadID)) {
			continue
		}
		if len(out) == max {
			last := out[len(out)-1]
			return out, blobobject.MultipartMarker{Key: last.Key, UploadID: last.UploadID}, nil
		}
		out = append(out, u)
	}
	return out, blobobject.MultipartMarker{}, nil
}
