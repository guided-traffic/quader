package main

import (
	"io"
	"strings"
	"testing"
	"time"
)

// TestR_AGENT_019_ServeTakesTLSOrPlainHTTPForALocalRun: serve needs a certificate and its key unless --plain-http says a local run,
// never both; its default database is the reader role over the pod's socket, and it waits a minute for it.
func TestR_AGENT_019_ServeTakesTLSOrPlainHTTPForALocalRun(t *testing.T) {
	o, err := parseServe([]string{"--tls-cert", "c.pem", "--tls-key", "k.pem"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.database != "host=/var/run/postgresql dbname=quader_docs user=quader_docs_search" || o.databaseWait != time.Minute {
		t.Errorf("defaults %q %s", o.database, o.databaseWait)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "--tls-cert and --tls-key are required"},
		{[]string{"--tls-cert", "c.pem"}, "--tls-cert and --tls-key are required"},
		{[]string{"--plain-http", "--tls-cert", "c.pem"}, "exclude each other"},
		{[]string{"--plain-http", "--site-url", "ftp://x"}, "--site-url is an http or https address"},
		{[]string{"--plain-http", "extra"}, "unexpected argument"},
	} {
		if _, err := parseServe(c.args, io.Discard); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.args, err, c.want)
		}
	}
	if _, err := parseServe([]string{"--plain-http"}, io.Discard); err != nil {
		t.Errorf("--plain-http: %v", err)
	}
}
