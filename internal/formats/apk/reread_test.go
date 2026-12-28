package apk

import (
	"bytes"
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// rereadFixture is check 39's file (Q-STOR-8750): a package a remote recorded only by what names it, for a line longer than apk reads (127
// KiB that compress to a few hundred bytes), beside one within the bounds. The directory's two indexes list one each when they are fetched.
func rereadFixture() *formattest.RereadFixture {
	spec := apktest.Spec{Name: "libcrypto3", Version: "3.5.0-r0", Arch: "x86_64", Origin: "openssl", Depends: []string{"musl"}}
	taken := apktest.Build(spec)
	spec.Info = []string{"maintainer = " + strings.Repeat("m", apkindex.MaxLineBytes)}
	unread := apktest.Build(spec)
	return &formattest.RereadFixture{
		Path: remoteDir + "/" + FileName(spec.Name, spec.Version), Taken: taken, Unread: unread,
		Seed: func(h *formattest.Host) error {
			for file, body := range map[string][]byte{IndexV2: taken, IndexV3: unread} {
				in, err := readPackage(bytes.NewReader(body), New().Descriptor().Limits, nil)
				if err != nil {
					return err
				}
				path := remoteDir + "/" + file
				if err := twinOf(h).PutRemoteIndex(context.Background(), nil, h.Ref().ID, rows.RemoteIndex{Path: path, Dir: remoteDir},
					entriesOf(path, remoteDir, []apkfile.Info{in.info})); err != nil {
					return err
				}
			}
			return nil
		},
		Rows: func(h *formattest.Host) any {
			tw := twinOf(h)
			tw.mu.Lock()
			defer tw.mu.Unlock()
			return []any{tw.rows, tw.order}
		},
	}
}
