package uploads

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// countedKinds is a blob.HistorySink that keeps what it was told: "<connection> <kind> <reason> <bytes>".
type countedKinds struct{ got []string }

func (c *countedKinds) Count(conn, kind, reason string, bytes int64) {
	c.got = append(c.got, fmt.Sprintf("%s %s %s %d", conn, kind, reason, bytes))
}

// R-STOR-036 R-STOR-110: a request of a session whose write the full store refuses answers 507 quota_exceeded and is counted in the
// storage history, so that Settings › Storage shows it: the tail of a small PATCH and the multipart upload of a part.
func TestR_STOR_036_ASessionOnAFullStoreAnswers507AndIsCounted(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		size int
		want string
	}{{"a tail", 5, "default upload_refused store_full 5"}, {"a part", testPart + 1, "default upload_refused store_full 0"}} {
		f := newFixture(t)
		sink := &countedKinds{}
		m := blob.NewMetrics(observability.NewMetrics("web"))
		m.SetHistory(sink)
		sp, err := blob.NewSpool(f.cfg.Spool)
		if err != nil {
			t.Fatal(err)
		}
		s := newService(f.rows, Options{
			Connections: oneConnection(t, f.cfg, f.obj), Spool: sp, Storage: f.cfg, Metrics: m, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		})
		sess, err := s.Start(ctx, 3, f.sc, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		f.obj.SetFault(func(op, key string) error {
			return &object.StoreError{Op: op, Key: key, Code: "XMinioStorageFull", Status: 507, Kind: object.KindFull}
		})
		_, err = f.append(s, sess.ID, 0, random(c.size))
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeQuotaExceeded {
			t.Errorf("%s: %v, want quota_exceeded", c.name, err)
		}
		if !slices.Equal(sink.got, []string{c.want}) {
			t.Errorf("%s: counted %v, want %s", c.name, sink.got, c.want)
		}
	}
}
