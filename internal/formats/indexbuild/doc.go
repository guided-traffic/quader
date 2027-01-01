// Package indexbuild holds the rules every format that builds its index shares (repositories-and-proxy.md R-REPO-081, formats/rpm.md
// Q-RPM-13): the time an index is dated with (PickDate), which superseded generations keep their files (Retain), the outcomes a build
// is counted by, the wait list of an index state read (ParseWaitFor), and the order in which a build reads its repository and the claims
// (ReadCurrent). Each format keeps its job, its rows, its units (Debian's
// suites, RPM's roots) and its rendering.
//
// A leaf: the standard library alone, no clock (every function takes the time it decides against), so the rules are tested in
// milliseconds and any format's builder and the management API can use them.
package indexbuild
