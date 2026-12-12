package helmstub

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"time"
)

// The charts of the e2e set helm (formats/helm.md R-HELM-024) that cmd/helmstub serves in the directory CorpusDir: generated in code, so a
// test reads the bytes the cluster's stub serves from [Corpus] in its own process.
const (
	// CorpusDir is the directory of the corpus: the remote's upstream URL is https://<index host>/charts/.
	CorpusDir = "charts"
	// ChartRelative is a chart the index names relative, on the index host.
	ChartRelative = "e2e-upstream"
	// ChartCDN is a chart the index names absolute, on the CDN host.
	ChartCDN = "e2e-cdn"
	// ChartThrottled is a chart whose archive the stub answers 429 with Retry-After.
	ChartThrottled = "e2e-throttled"
	// CorpusVersion is the version of every chart of the corpus.
	CorpusVersion = "1.0.0"
)

// fixedTime is the time of every entry of a generated archive: the same bytes in every process.
var fixedTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Corpus is the charts of the e2e set, the CDN host's chart named on cdnHost, the same bytes in every process.
func Corpus(cdnHost string) []Chart {
	return []Chart{
		{Name: ChartCDN, Version: CorpusVersion, Body: ChartArchive(ChartCDN, CorpusVersion, "helmstub-cdn"), Host: cdnHost},
		{Name: ChartRelative, Version: CorpusVersion, Body: ChartArchive(ChartRelative, CorpusVersion, "helmstub")},
		{Name: ChartThrottled, Version: CorpusVersion, Body: ChartArchive(ChartThrottled, CorpusVersion, "helmstub"), Throttled: true},
	}
}

// ChartArchive builds a chart's archive as `helm package` writes it: Chart.yaml, values.yaml with `source: <source>` and a template of a
// ConfigMap named after the release and the chart that carries the source, so `helm template` shows which chart it rendered. Every entry
// has the same fixed time: the archive's bytes depend on its arguments alone.
func ChartArchive(name, version, source string) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range ChartFiles(name, version, source) {
		if err := tw.WriteHeader(&tar.Header{Name: name + "/" + f[0], Mode: 0o644, Size: int64(len(f[1])), Typeflag: tar.TypeReg, ModTime: fixedTime}); err != nil {
			panic(err)
		}
		if _, err := tw.Write([]byte(f[1])); err != nil {
			panic(err)
		}
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}
	if err := gz.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// ChartFiles is the files of a chart of [ChartArchive], each a path below the chart's directory and its content: what a test writes into
// a chart directory of its own.
func ChartFiles(name, version, source string) [][2]string {
	return [][2]string{
		{"Chart.yaml", "apiVersion: v2\nname: " + name + "\ndescription: A chart of the Helm e2e set\ntype: application\nversion: " + version + "\n"},
		{"values.yaml", "source: " + source + "\n"},
		{"templates/configmap.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: {{ .Release.Name }}-{{ .Chart.Name }}\n" +
			"data:\n  source: {{ .Values.source | quote }}\n"},
	}
}
