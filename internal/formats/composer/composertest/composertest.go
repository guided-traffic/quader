// Package composertest builds the archives of Composer packages for the format's tests and its integration tests (formats/composer.md
// R-COMPOSER-009, R-COMPOSER-010, R-COMPOSER-025): a zip of a few hundred bytes with composer.json, src/<file>.php and a README.md if
// the spec has one, at the root or in one top-level directory as a forge's archive of a tag holds them. The same spec gives the same bytes. Nothing of the product imports it.
package composertest

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"time"
)

// Spec is what a built archive's composer.json declares.
type Spec struct {
	// Name is composer.json's name.
	Name string
	// Version is composer.json's version, "" for none: an archive of a tag names none, and the upload's path gives it.
	Version string
	// Description is composer.json's description, "" for none.
	Description string
	// Members are further members of composer.json in their order, each value as JSON.
	Members []Member
	// Dir is the archive's one top-level directory, "" to hold the files at the root.
	Dir string
	// Data is the content of src/Hello.php; "" stands for a line naming the package.
	Data string
	// Manifest replaces the generated composer.json when it is not "".
	Manifest string
	// Readme is the content of README.md beside composer.json; "" for none.
	Readme string
}

// Member is a member of composer.json.
type Member struct {
	Key   string
	Value string
}

// modified dates every entry, so that one spec gives one archive.
var modified = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// Archive builds the zip of s.
func Archive(s Spec) []byte {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	prefix := ""
	if s.Dir != "" {
		prefix = s.Dir + "/"
		entry(w, prefix, nil)
	}
	entry(w, prefix+"composer.json", []byte(Manifest(s)))
	data := s.Data
	if data == "" {
		data = "<?php\n// " + s.Name + "\n"
	}
	entry(w, prefix+"src/Hello.php", []byte(data))
	if s.Readme != "" {
		entry(w, prefix+"README.md", []byte(s.Readme))
	}
	if err := w.Close(); err != nil {
		panic(err) // a zip in memory always closes
	}
	return buf.Bytes()
}

// Manifest is the composer.json of s.
func Manifest(s Spec) string {
	if s.Manifest != "" {
		return s.Manifest
	}
	var b bytes.Buffer
	b.WriteString("{\n    \"name\": " + quote(s.Name))
	if s.Version != "" {
		b.WriteString(",\n    \"version\": " + quote(s.Version))
	}
	if s.Description != "" {
		b.WriteString(",\n    \"description\": " + quote(s.Description))
	}
	for _, m := range s.Members {
		b.WriteString(",\n    " + quote(m.Key) + ": " + m.Value)
	}
	b.WriteString("\n}\n")
	return b.String()
}

// Path is the repository path of a version's archive: `<name>/<version>.zip`.
func Path(name, version string) string { return name + "/" + version + ".zip" }

func entry(w *zip.Writer, name string, data []byte) {
	f, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
	if err != nil {
		panic(err)
	}
	if data != nil {
		if _, err := f.Write(data); err != nil {
			panic(err)
		}
	}
}

func quote(s string) string {
	b, _ := json.Marshal(s) // a string always marshals
	return string(b)
}
