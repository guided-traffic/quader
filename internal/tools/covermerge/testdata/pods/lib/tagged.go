//go:build integration

package lib

// Tagged is built only with the tag integration: its blocks come from the integration tier alone.
func Tagged(x int) int {
	if x == 0 {
		return 0
	}
	return 7
}
