// Package clientstatus is how each client words the HTTP status of a refused request. A test of a client's output looks for these words
// and counts them, never the three digits alone: an output also holds signed addresses with a time in them, durations, names with a
// run's hex digits and paths of the client itself (an error of MSBuild can name that of its SDK, 10.0.403). It has no build tag, so
// that the rule is unit-tested without a cluster.
package clientstatus

import "strconv"

// GoGetter is what go-getter prints, the downloader of Terraform and OpenTofu, once per refused fetch.
func GoGetter(status int) string { return "bad response code: " + strconv.Itoa(status) + "." }

// NuGet is what dotnet and nuget.exe print for a refused restore and a refused push; the status's name follows.
func NuGet(status int) string {
	return "Response status code does not indicate success: " + strconv.Itoa(status) + " ("
}

// NPM is the error code npm ends with ("npm error code E403"). `npm audit` prints no such code.
func NPM(status int) string { return "npm error code E" + strconv.Itoa(status) }

// AnsibleGalaxy is what ansible-galaxy prints for a refused archive; the status's name follows.
func AnsibleGalaxy(status int) string { return "HTTP Error " + strconv.Itoa(status) + ": " }
