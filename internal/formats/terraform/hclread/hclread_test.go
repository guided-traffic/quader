package hclread

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// The read of a module's .tf files (formats/terraform.md R-TF-022, Q-TF-90). Unit, under 10 ms: texts of under 1 KiB, and a few
// generated ones of up to 300 KiB for the bounds.

func read(t *testing.T, files ...File) *rows.Interface {
	t.Helper()
	return Read(files, DefaultLimits, time.Now().Add(time.Minute))
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

const variables = `
variable "cidr" {
  type        = string
  description = "The VPC's address range."
}

variable "azs" {
  type    = list(string)
  default = ["eu-central-1a", "eu-central-1b"]
  description = <<-EOT
    The availability zones,
    one subnet each.
  EOT
}

variable "token" {
  type      = string
  sensitive = true
  nullable  = false
  default   = null
  description = "Interpolated ${var.cidr} is no literal."
}

output "vpc_id" {
  value       = aws_vpc.this.id
  description = "The VPC's ID."
}

output "secret" {
  value     = var.token
  sensitive = true
}

module "subnets" {
  source = "./modules/subnets"
}
`

func TestR_TF_022_TheInputsAndOutputsOfAModule(t *testing.T) {
	got := read(t,
		File{Name: "variables.tf", Data: []byte(variables)},
		File{Name: "versions.tf", Data: []byte("terraform {\n  required_version = \">= 1.6, < 2.0\"\n}\n")},
		File{Name: "z.tf", Data: []byte("terraform {\n  required_version = \"!= 1.7.0\"\n}\n")},
	)
	want := `{"inputs":[` +
		`{"name":"azs","type":"list(string)","default":"[\"eu-central-1a\", \"eu-central-1b\"]","description":"The availability zones,\none subnet each.\n","nullable":true},` +
		`{"name":"cidr","type":"string","description":"The VPC's address range.","nullable":true},` +
		`{"name":"token","type":"string","default":"null","sensitive":true,"nullable":false}],` +
		`"outputs":[{"name":"secret","sensitive":true},{"name":"vpc_id","description":"The VPC's ID."}],` +
		`"requiredVersions":[">= 1.6, < 2.0","!= 1.7.0"]}`
	if s := asJSON(t, got); s != want {
		t.Errorf("interface:\n%s\nwant\n%s", s, want)
	}
	if got.RequiredVersion() != ">= 1.6, < 2.0, != 1.7.0" {
		t.Errorf("RequiredVersion: %q", got.RequiredVersion())
	}
	if read(t) != nil {
		t.Error("no file: want nil")
	}
	var none *rows.Interface
	if none.RequiredVersion() != "" {
		t.Error("RequiredVersion of nil")
	}
}

func TestR_TF_022_AMalformedOrRefusedFileIsSkippedWithItsReason(t *testing.T) {
	deep := strings.Repeat("[", 65) + strings.Repeat("]", 65)
	cases := []struct {
		name string
		file File
		want string
	}{
		{"malformed", File{Name: "a.tf", Data: []byte("variable \"x\" {\n  type = \n")}, "not valid HCL: "},
		{"nesting", File{Name: "a.tf", Data: []byte("locals {\n  x = " + deep + "\n}\n")}, "nested deeper than 64"},
		{"unary", File{Name: "a.tf", Data: []byte("locals {\n  x = " + strings.Repeat("-", 65) + "1\n}\n")}, "a run of more than 64 unary operators"},
		{"conditionals", File{Name: "a.tf", Data: []byte("locals {\n  x = " + strings.Repeat("true ? 1 : ", 257) + "0\n}\n")}, "more than 256 conditionals"},
		{"directives", File{Name: "a.tf", Data: []byte("locals {\n  x = \"" + strings.Repeat("%{ if true }a%{ endif }", 129) + "\"\n}\n")}, "more than 256 template directives"},
		{"size", File{Name: "a.tf", Data: []byte(strings.Repeat("#", 256<<10+1))}, "larger than 256 KiB"},
		{"skipped by the caller", File{Name: "a.tf", Skip: "the version's .tf files exceed 4 MiB"}, "the version's .tf files exceed 4 MiB"},
	}
	ok := File{Name: "b.tf", Data: []byte("output \"kept\" {\n  value = 1\n}\n")}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := read(t, c.file, ok)
			if len(got.Skipped) != 1 || got.Skipped[0].File != "a.tf" || !strings.HasPrefix(got.Skipped[0].Reason, c.want) {
				t.Errorf("skipped: %+v, want a.tf %q", got.Skipped, c.want)
			}
			if len(got.Outputs) != 1 || got.Outputs[0].Name != "kept" {
				t.Errorf("the other file's output: %+v", got.Outputs)
			}
		})
	}
	t.Run("a deadline that passed skips every file", func(t *testing.T) {
		got := Read([]File{ok}, DefaultLimits, time.Now().Add(-time.Second))
		if len(got.Skipped) != 1 || got.Skipped[0].Reason != "the read's time ran out" || len(got.Outputs) != 0 {
			t.Errorf("%+v", got)
		}
	})
}

func TestR_TF_022_TheReadersBounds(t *testing.T) {
	l := DefaultLimits
	l.Files, l.Entries, l.TextBytes, l.Skips = 2, 3, 1<<10, 1
	var b strings.Builder
	for i := range 5 {
		b.WriteString("variable \"v" + string(rune('a'+i)) + "\" {}\n")
	}
	got := Read([]File{{Name: "a.tf", Data: []byte(b.String())}, {Name: "b.tf"}, {Name: "c.tf"}, {Name: "d.tf"}}, l, time.Now().Add(time.Minute))
	if len(got.Inputs) != 3 || !got.Cut || len(got.Skipped) != 1 || got.Skipped[0].File != "c.tf" {
		t.Errorf("bounded: %d inputs, cut %v, skipped %+v", len(got.Inputs), got.Cut, got.Skipped)
	}
	long := "variable \"x\" {\n  description = \"" + strings.Repeat("é", 5000) + "\"\n}\n"
	in := read(t, File{Name: "a.tf", Data: []byte(long)}).Inputs[0]
	if len(in.Description) > maxDescriptionBytes || !strings.HasSuffix(in.Description, "…") || !strings.HasPrefix(in.Description, "éé") {
		t.Errorf("a long description: %d bytes", len(in.Description))
	}
	for _, name := range []string{"main.tf", "a.b.tf", "override_rules.tf"} {
		if !IsSource(name) {
			t.Errorf("IsSource(%q)", name)
		}
	}
	for _, name := range []string{".tf", "main.tf.json", "main.tofu", "sub/main.tf", "main.tfvars", "override.tf", "dns_override.tf"} {
		if IsSource(name) {
			t.Errorf("IsSource(%q)", name)
		}
	}
}

// FuzzReadHCL holds the reader to its bounds on any bytes (R-ARCH-028): it returns, keeps at most the entries and the skips of its
// limits, and every text it keeps is valid UTF-8 without a NUL and within its bound. The seeds run in every unit job; the fuzzing runs
// by hand (go test -fuzz FuzzReadHCL -fuzztime 30s ./internal/formats/terraform/hclread/).
func FuzzReadHCL(f *testing.F) {
	for _, seed := range []string{
		variables,
		"terraform {\n  required_version = \"~> 1.6\"\n}\n",
		"variable \"x\" {\n  type = object({ a = optional(string, \"b\") })\n  default = { a = \"${upper(\"c\")}\" }\n}\n",
		"output \"o\" {\n  value = [for k, v in var.m : v if k != \"\"]\n  description = <<EOT\nheredoc\nEOT\n}\n",
		"locals {\n  x = a ? b : c ? d : -!-1\n  y = \"%{ for i in [1] }${i}%{ endfor }\"\n}\n",
		"variable \"broken\" {\n  type = [\n",
		"\x00\xff{{{[[[(((",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		got := read(t, File{Name: "main.tf", Data: data})
		if len(got.Inputs)+len(got.Outputs) > DefaultLimits.Entries || len(got.Skipped) > DefaultLimits.Skips {
			t.Fatalf("past the bounds: %d inputs, %d outputs, %d skips", len(got.Inputs), len(got.Outputs), len(got.Skipped))
		}
		check := func(s string, n int) {
			if len(s) > n || !utf8.ValidString(s) || strings.IndexByte(s, 0) >= 0 {
				t.Fatalf("a text kept past its bound or invalid: %q", s)
			}
		}
		for _, in := range got.Inputs {
			check(in.Name, maxNameBytes)
			check(in.Type, maxTypeBytes)
			check(in.Description, maxDescriptionBytes)
			check(ptrText(in.Default), maxDefaultBytes)
		}
		for _, out := range got.Outputs {
			check(out.Name, maxNameBytes)
			check(out.Description, maxDescriptionBytes)
		}
		for _, c := range got.RequiredVersions {
			check(c, maxConstraintBytes)
		}
	})
}

// TestR_TF_022_TheProvisionersOfTheResources: the provisioners of the resources of every file that was read, sorted and once each; one outside a
// resource, one without a type and one of a skipped file are not named. Unit, texts of under 1 KiB.
func TestR_TF_022_TheProvisionersOfTheResources(t *testing.T) {
	resource := func(name, body string) string {
		return "resource \"null_resource\" \"" + name + "\" {\n" + body + "\n}\n"
	}
	const local, remote = "  provisioner \"local-exec\" {\n    command = \"true\"\n  }", "  provisioner \"remote-exec\" {\n    when = destroy\n  }"
	var many strings.Builder
	for i := range 20 {
		fmt.Fprintf(&many, "  provisioner \"p%02d\" {}\n", i)
	}
	for name, c := range map[string]struct {
		files []File
		names []string
	}{
		"two resources": {files: []File{
			{Name: "a.tf", Data: []byte(resource("a", remote+"\n"+local) + resource("b", local))}, {Name: "b.tf", Data: []byte(resource("c", local))},
		}, names: []string{"local-exec", "remote-exec"}},
		"none":                  {files: []File{{Name: "a.tf", Data: []byte(resource("a", "  triggers = {}") + variables)}}},
		"outside a resource":    {files: []File{{Name: "a.tf", Data: []byte("data \"http\" \"a\" {\n" + local + "\n}\n" + resource("a", "  provisioner {}"))}}},
		"in a file not read":    {files: []File{{Name: "a.tf", Data: []byte(resource("a", local) + "resource {")}, {Name: "b.tf", Data: []byte(variables)}}},
		"more than are counted": {files: []File{{Name: "a.tf", Data: []byte(resource("a", many.String()))}}, names: manyNames(maxProvisioners)},
	} {
		if got := read(t, c.files...); !slices.Equal(got.Provisioners, c.names) {
			t.Errorf("%s: %v, want %v", name, got.Provisioners, c.names)
		}
	}
}

func manyNames(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("p%02d", i)
	}
	return out
}
