package quota

// What a quota does to a remote repository's cache fill is the owner's decision O1 of #68, answered on 2026-12-06 with "#68-O1: Wie
// du empfohlen hast", the plan's option (a): a fill is never refused by a quota, and it counts. A client's cache miss is fetched and
// kept as before #68, and a remote's cached bytes count in its project's gross size as every file does (R-STOR-049), so a project can
// hold more than its quota through its own remotes; ProjectQuota.Cached says how much, and the screens say so. What stops at a quota
// is what a team or a CI loop adds on purpose: uploads, publishes, pushes and imports (Admit), and the background additions of a
// remote (mirror passes, syncs, bulk downloads), which end at their bound instead of answering 507.
//
// This file is the one place that holds the answer:
//
//   - [TakesQuota] says which classes take the member storage.quota of their document; the repository document's validation asks it.
//   - The fill paths (proxy/artifact.go and proxy/metadata.go before their spool, proxy/shared.go before its linked commit) ask no
//     admission, by the owner's answer.

// TakesQuota reports whether a repository of the class takes a storage quota of its own: a local repository. A virtual repository's
// only bytes are the indexes it generates, which are the product's; a remote repository's are its cache, which a quota never refuses
// (O1), so a quota of its own would bound nothing.
func TakesQuota(class string) bool { return class == "local" }
