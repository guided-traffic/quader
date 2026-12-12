// Package alone has no tests and no test binary links it: go test reports its blocks itself.
package alone

// Alone is never called.
func Alone(x int) int {
	if x > 0 {
		return x
	}
	return -x
}
