//go:build e2e

package e2e

// The symbol server of a local repository with a debugger's own tool (R-NUGET-021): dotnet-symbol of the clients image asks the
// key of a module's PDB the way debuggers do (the Simple Symbol Query Protocol, its SymbolChecksum header) and writes the PDB it
// gets. The keys, the checksums and the shapes debuggers send are held at the cheaper tiers (the unit tests of
// internal/formats/nuget/symbols and the kit); this case adds what only the client shows: that its request finds the file
// `dotnet pack` put into the .snupkg, and how it meets the repository's Basic challenge.

import (
	"strings"
	"testing"
	"time"
)

func TestNuGetSymbolsDotnetSymbol(t *testing.T) {
	fx := nugetFx(t)
	feed := nugetFeed(t, "localhost", nugetAuthKey)
	server := strings.TrimSuffix(feed, "index.json") + "symbols/"
	id := fx.pkgID("Symbols")
	c := fx.client(t, 0, "dotnet-symbol")

	// A library of one class, packed with its portable PDB into a .snupkg; the project carries the package's ID, so the module is
	// <id>.dll and its PDB <id>.pdb. Packed with no package source, pushed with the credentials of nuget.config; `dotnet nuget
	// push` pushes the .snupkg beside the .nupkg by itself (R-NUGET-020).
	c.write(id+".csproj", []byte(`<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <TargetFramework>net10.0</TargetFramework>
    <Version>1.0.0</Version>
    <Authors>quader end-to-end</Authors>
    <Description>symbols for dotnet-symbol</Description>
    <NuGetAudit>false</NuGetAudit>
    <IncludeSymbols>true</IncludeSymbols>
    <SymbolPackageFormat>snupkg</SymbolPackageFormat>
    <DebugType>portable</DebugType>
  </PropertyGroup>
</Project>
`))
	c.write("Marker.cs", []byte(`namespace E2e { public static class Marker { public const string Id = "`+id+`"; } }`))
	c.write("nuget.config", []byte(`<?xml version="1.0" encoding="utf-8"?><configuration><packageSources><clear /></packageSources></configuration>`))
	if out, err := c.try("dotnet", "pack", id+".csproj", "-c", "Release", "-o", "out", "--nologo"); err != nil {
		t.Fatalf("dotnet pack: %v\n%s", err, out)
	}
	c.config(feed, true)
	out, err := c.dotnetPush("out/"+id+".1.0.0.nupkg", feed, "az")
	if err != nil || len(pushedRE.FindAllString(out, -1)) < 2 {
		t.Fatalf("push of the package and its symbol package: %v\n%s", err, out)
	}
	dll, pdb := "bin/Release/net10.0/"+id+".dll", "bin/Release/net10.0/"+id+".pdb"
	want := c.sha256(pdb)

	// R-NUGET-021: with the token as its PAT the tool sends Basic preemptively and writes the PDB the build made, byte for byte.
	// The key is servable once the job nuget-symbol-index of the push has run (30 s at p99 under load); until then it answers 404.
	t.Run("R-NUGET-021 dotnet-symbol with the token as PAT downloads the PDB of the module", func(t *testing.T) {
		c := c.in(t)
		// The tool's own cache keeps a file it found and nothing of a miss, so an attempt before the indexing leaves nothing behind.
		waitFor(t, "dotnet-symbol to write "+id+".pdb", 2*time.Minute, 2*time.Second, func() bool {
			_, _ = c.try("dotnet-symbol", "--authenticated-server-path", c.token, server, "--cache-directory", "pat-cache", "-o", "pat", dll)
			if _, err := c.try("test", "-s", "pat/"+id+".pdb"); err != nil {
				return false
			}
			if got := c.sha256("pat/" + id + ".pdb"); got != want {
				t.Fatalf("dotnet-symbol wrote a PDB of SHA-256 %s, the build's is %s", got, want)
			}
			return true
		})
	})

	// R-NUGET-012: without a PAT the tool sends no credential and does not answer the challenge; it reports the 401 and writes
	// nothing. A private repository is therefore configured with --authenticated-server-path (the manual's debugging section).
	t.Run("R-NUGET-012 dotnet-symbol without a PAT reports the challenge and writes nothing", func(t *testing.T) {
		c := c.in(t)
		out, _ := c.try("dotnet-symbol", "--server-path", server, "--cache-directory", "anon-cache", "-o", "anon", dll)
		if !strings.Contains(out, "401") {
			t.Fatalf("dotnet-symbol without a PAT: want the 401 in its output, got:\n%s", out)
		}
		if _, err := c.try("test", "-e", "anon/"+id+".pdb"); err == nil {
			t.Fatal("dotnet-symbol without a PAT wrote the PDB of a private repository")
		}
	})
}

// in is the scenario for a subtest: its failures end the subtest, not the parent.
func (c *nugetClient) in(t testing.TB) *nugetClient {
	sub := *c
	sub.t = t
	return &sub
}

// sha256 is the SHA-256 of a file of the scenario's directory, computed in the pod.
func (c *nugetClient) sha256(rel string) string {
	c.t.Helper()
	f := strings.Fields(c.exec("sha256sum", rel))
	if len(f) == 0 {
		c.t.Fatalf("sha256sum %s printed nothing", rel)
	}
	return f[0]
}
