// Package good declares constant answers the check accepts.
package good

import f "example.test/fix/internal/formats"

const csv = "text/csv; charset=utf-8"

// Routes are the declarations: a named constant, literals, a constant expression, an unkeyed literal and a page.
var Routes = []f.Route{
	{Constant: &f.ConstantAnswer{ContentType: csv}},
	{Constant: &f.ConstantAnswer{ContentType: "text/plain", Body: "ok" + "\n"}},
	{Constant: &f.ConstantAnswer{csv, "", ""}},
	{Constant: &f.ConstantAnswer{Page: "user-settings/" + "tokens"}},
}
