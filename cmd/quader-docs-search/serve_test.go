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
	if o.database != "host=/run/postgresql dbname=quader_docs user=quader_docs_search" || o.databaseWait != time.Minute {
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

// TestR_AGENT_022_ServeTakesTheEndpointsLimits: the limits default to R-AGENT-022's, take their flags, and refuse a rate of zero, a
// burst below one and a trusted proxy of prefix length 0.
func TestR_AGENT_022_ServeTakesTheEndpointsLimits(t *testing.T) {
	o, err := parseServe([]string{"--plain-http"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if l := o.limits; l.Rate != 0.5 || l.Burst != 20 || l.MaxBuckets != 100_000 || l.MaxConcurrent != 16 || len(l.TrustedProxies) != 0 {
		t.Errorf("defaults %+v", l)
	}
	o, err = parseServe([]string{"--plain-http", "--rate", "2", "--burst", "5", "--max-concurrent", "4", "--trusted-proxies", "10.0.0.0/8,192.0.2.1"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if l := o.limits; l.Rate != 2 || l.Burst != 5 || l.MaxConcurrent != 4 || len(l.TrustedProxies) != 2 || l.TrustedProxies[1].String() != "192.0.2.1/32" {
		t.Errorf("flags %+v", l)
	}
	for _, args := range [][]string{{"--rate", "0"}, {"--burst", "0"}, {"--trusted-proxies", "0.0.0.0/0"}, {"--trusted-proxies", "edge"}} {
		if _, err := parseServe(append([]string{"--plain-http"}, args...), io.Discard); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}
