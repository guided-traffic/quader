//go:build integration

// Package helper is a package of the integration run without tests that no test binary links: go test reports its blocks itself.
package helper

// Helper is never called.
func Helper(x int) int {
	if x > 1 {
		return 1
	}
	return x
}
