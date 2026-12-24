// Package bad declares constant answers the check refuses.
package bad

import (
	"os"
	"time"

	f "example.test/fix/internal/formats"
)

var contentType = "text/csv"

// Routes are refused: a variable, the clock, the environment, an unkeyed variable, a page from the environment.
func Routes() []f.Route {
	return []f.Route{
		{Constant: &f.ConstantAnswer{ContentType: contentType}},                             // ContentType
		{Constant: &f.ConstantAnswer{ContentType: "text/plain", Body: time.Now().String()}}, // Body
		{Constant: &f.ConstantAnswer{"text/plain", os.Getenv("X"), ""}},                     // Body
		{Constant: &f.ConstantAnswer{Page: os.Getenv("X")}},                                 // Page
	}
}

// Later changes a declared answer: refused.
func Later(c *f.ConstantAnswer) {
	c.Body = "x" // Body
	var d f.ConstantAnswer
	d.ContentType = "text/csv" // ContentType
	_ = d
}
