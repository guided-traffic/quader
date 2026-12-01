// Package search holds the parts of the NuGet search resource that need no host and no
// database (R-NUGET-010): the query parser, the bounds of the paging parameters and the
// result document. The words of an ID that search_doc is built from are id.Tokens.
//
// The format (internal/formats/nuget) runs the search over its data port; this package
// decides what the request means and renders what comes back. It imports the rows leaf,
// the version and ID libraries and the standard library.
package search
