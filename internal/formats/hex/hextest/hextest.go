// Package hextest builds Hex package tarballs and their documentation for the format's tests (formats/hex.md R-HEX-027): a tarball of one module as
// `mix hex.build` lays it out (VERSION, CHECKSUM, metadata.config and contents.tar.gz, in hex_core's order, CHECKSUM in upper case), a
// few hundred bytes. It is test support: no product code imports it.
package hextest

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/hex/tarball"
)

// Spec is a tarball to build.
type Spec struct {
	Name, Version string
	// Requirements are the dependencies, each "<name> <requirement>"; an optional one ends with " optional".
	Requirements []string
	// Note is a line of the module, so that two tarballs of one release differ in their bytes.
	Note string
	// Description is the package's description, "A tiny package." when empty.
	Description string
	// App is the package's OTP application, its name when empty.
	App string
}

// Build is the tarball of a spec.
func Build(s Spec) []byte {
	desc := s.Description
	if desc == "" {
		desc = "A tiny package."
	}
	var md strings.Builder
	fmt.Fprintf(&md, "{<<\"app\">>,<<\"%s\">>}.\n", cmp.Or(s.App, s.Name))
	fmt.Fprintf(&md, "{<<\"build_tools\">>,[<<\"mix\">>]}.\n")
	fmt.Fprintf(&md, "{<<\"description\">>,<<\"%s\">>}.\n", desc)
	fmt.Fprintf(&md, "{<<\"elixir\">>,<<\"~> 1.18\">>}.\n")
	fmt.Fprintf(&md, "{<<\"files\">>,[<<\"lib\">>,<<\"lib/%s.ex\">>,<<\"mix.exs\">>,<<\"README.md\">>]}.\n", s.Name)
	fmt.Fprintf(&md, "{<<\"licenses\">>,[<<\"Apache-2.0\">>]}.\n")
	fmt.Fprintf(&md, "{<<\"links\">>,[{<<\"Source\">>,<<\"https://git.example.com/%s\">>}]}.\n", s.Name)
	fmt.Fprintf(&md, "{<<\"name\">>,<<\"%s\">>}.\n", s.Name)
	md.WriteString("{<<\"requirements\">>,[")
	for i, r := range s.Requirements {
		f := strings.Fields(r)
		optional := len(f) > 2 && f[len(f)-1] == "optional"
		if optional {
			f = f[:len(f)-1]
		}
		if i > 0 {
			md.WriteString(",")
		}
		fmt.Fprintf(&md, "[{<<\"app\">>,<<\"%s\">>},{<<\"name\">>,<<\"%s\">>},{<<\"optional\">>,%t},{<<\"repository\">>,<<\"hexpm\">>},"+
			"{<<\"requirement\">>,<<\"%s\">>}]", f[0], f[0], optional, strings.Join(f[1:], " "))
	}
	md.WriteString("]}.\n")
	fmt.Fprintf(&md, "{<<\"version\">>,<<\"%s\">>}.\n", s.Version)
	module := moduleOf(s.Name)
	contents := gzipTar(
		[2]string{"lib/" + s.Name + ".ex", "defmodule " + module + " do\n  # " + s.Note + "\nend\n"},
		[2]string{"mix.exs", "defmodule " + module + ".MixProject do\nend\n"},
		[2]string{"README.md", "# " + s.Name + "\n\n" + desc + "\n"},
	)
	return Tarball(md.String(), contents)
}

// Tarball is a tarball of the metadata and contents given, its CHECKSUM right, in hex_core's order.
func Tarball(metadata string, contents []byte) []byte {
	sum := sha256.Sum256(append(append([]byte(tarball.FormatVersion), metadata...), contents...))
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, m := range [][2]string{
		{tarball.MemberVersion, tarball.FormatVersion},
		{tarball.MemberChecksum, tarball.FormatChecksum(sum)},
		{tarball.MemberMetadata, metadata},
		{tarball.MemberContents, string(contents)},
	} {
		_ = tw.WriteHeader(&tar.Header{Name: m[0], Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(m[1]))})
		_, _ = tw.Write([]byte(m[1]))
	}
	_ = tw.Close() // a bytes.Buffer does not fail
	return buf.Bytes()
}

// Docs is a documentation tarball of the files given, each its name and its text, as `mix hex.publish docs` packs doc/.
func Docs(files ...[2]string) []byte { return gzipTar(files...) }

func gzipTar(files ...[2]string) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range files {
		_ = tw.WriteHeader(&tar.Header{Name: f[0], Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(f[1]))})
		_, _ = tw.Write([]byte(f[1]))
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

// Link is a contents.tar.gz of one hard link, which Quader takes in no package (Q-HEX-54).
func Link(name, target string) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: name, Linkname: target, Typeflag: tar.TypeLink, Mode: 0o777})
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

// moduleOf is the Elixir module of a package name: acme_tiny is AcmeTiny.
func moduleOf(name string) string {
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
}
