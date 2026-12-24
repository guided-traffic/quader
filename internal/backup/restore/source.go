package restore

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// tableSource is the load's view of the backup's table files (postgres.LoadSource).
type tableSource struct {
	st       target.Store
	layout   format.Layout
	m        *format.Manifest
	ids      *format.Identities
	progress func()
	hook     func(string)
}

var _ postgres.LoadSource = (*tableSource)(nil)

func (s *tableSource) Open(ctx context.Context, table string) (io.ReadCloser, error) {
	t, ok := s.m.Table(table)
	if !ok {
		return nil, fmt.Errorf("table %s is not in the manifest", table)
	}
	if s.hook != nil {
		s.hook("load:" + table)
	}
	return backup.OpenTableFile(ctx, s.st, s.layout, s.m, s.ids, t, s.progress)
}

// copyText helps with the COPY text format of the table files (R-BAK-002): one row per line, tab between columns, \N for
// null, backslash escapes.
func splitRow(line string) []string { return strings.Split(line, "\t") }

// unescape decodes the backslash escapes of COPY text in one column value; null reports \N.
func unescape(v string) (out string, null bool) {
	if v == `\N` {
		return "", true
	}
	if !strings.Contains(v, `\`) {
		return v, false
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c != '\\' || i == len(v)-1 {
			b.WriteByte(c)
			continue
		}
		i++
		switch v[i] {
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'v':
			b.WriteByte('\v')
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String(), false
}

// readCanaries reads the rows of secret_key_canary from the backup: key ID to sealed canary (R-BAK-020 check 3).
func readCanaries(ctx context.Context, st target.Store, layout format.Layout, m *format.Manifest, ids *format.Identities) (map[string]string, error) {
	t, ok := m.Table("secret_key_canary")
	if !ok {
		return nil, errors.New("the backup has no secret_key_canary file")
	}
	keyIdx, sealIdx := -1, -1
	for i, c := range t.Columns {
		switch c[0] {
		case "key_id":
			keyIdx = i
		case "ciphertext":
			sealIdx = i
		}
	}
	if keyIdx < 0 || sealIdx < 0 {
		return nil, errors.New("secret_key_canary in the backup has no key_id and ciphertext columns")
	}
	f, err := backup.OpenHeldTableFile(ctx, st, layout, m, ids, t)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		cols := splitRow(sc.Text())
		if len(cols) != len(t.Columns) {
			_ = f.Close()
			return nil, fmt.Errorf("secret_key_canary: a row has %d columns, the manifest lists %d", len(cols), len(t.Columns))
		}
		k, _ := unescape(cols[keyIdx])
		v, _ := unescape(cols[sealIdx])
		out[k] = v
	}
	if err := sc.Err(); err != nil {
		_ = f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return out, nil
}
