package version

// Epoch is the version's epoch as decimal digits without leading zeros, "0" for none.
func (v Version) Epoch() string { return number(v.version[0]) }

// Numbers are the leading numbers of the first n components of the main part, after the epoch, as decimal digits without leading
// zeros: "0" for a component that starts with a letter (conda reads "1.a" as "1.0a") and for one the version does not write.
func (v Version) Numbers(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "0"
		if i+1 < len(v.version) {
			out[i] = number(v.version[i+1])
		}
	}
	return out
}

// number is the leading number of a component; every component starts with one (components adds the fill value before a letter).
func number(c []atom) string {
	if len(c) == 0 || c[0].k != kInt || c[0].s == "" {
		return "0"
	}
	return c[0].s
}
