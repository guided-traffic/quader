// Package formats stands for the format contract: the type the check looks for.
package formats

// ConstantAnswer is the answer of a constant route.
type ConstantAnswer struct {
	ContentType string
	Body        string
	Page        string
}

// Route carries it.
type Route struct {
	Constant *ConstantAnswer
}
