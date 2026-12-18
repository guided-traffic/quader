// Package odata reads and writes NuGet's v2 protocol (OData over Atom, formats/nuget.md R-NUGET-040 to R-NUGET-042).
//
// The reader is a parser of exactly the query forms PSResourceGet, PowerShellGet, the Chocolatey CLI and NuGet.Client send
// (Q-NUGET-220): [ParseQuery] turns a request's query into a [Query] whose $filter is a [Filter] the format evaluates on its rows
// ([Filter.Match]); a client's text never reaches a store or an upstream as it was written ([Query.Encode] writes it anew). Every
// other form, and a $filter beyond [MaxFilterBytes] or [MaxDepth], is a 400 with the code nuget_v2_query_unsupported.
//
// The writer renders the service document, the $metadata document, a feed with its m:count and its next link, and an entry
// ([Entry], built from a stored version by [EntryOf]) with exactly the properties of R-NUGET-041, in the prefixes and the shape the
// clients read.
//
// The package is a leaf: it imports internal/errs, the NuGet rule libraries (id, version), the format's row values and the standard
// library, so that the format's handlers and its remote's reader of an upstream feed share one syntax.
package odata
