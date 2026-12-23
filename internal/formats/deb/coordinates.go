package deb

import (
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// CoordinateList validates the list of a replacement of coordinates (R-DEB-009): not empty (a file without coordinates is deleted
// instead), at most 32 pairs of suite and component as the request sends them, counted before the first is looked at, every suite and
// component inside the grammar; a repeated pair is dropped.
func CoordinateList(pairs [][2]string) ([]rows.Coordinate, error) {
	if len(pairs) == 0 {
		return nil, errs.E(errs.Invalid, errs.CodeValidation, "A file is listed in at least one suite; delete the file instead.",
			errs.WithFields(errs.Required("/coordinates", "must name at least one coordinate")))
	}
	if len(pairs) > maxCoordinates {
		return nil, OutOfRange("/coordinates", maxCoordinates, "A file has at most 32 coordinates.")
	}
	var out []rows.Coordinate
	for _, p := range pairs {
		for _, v := range p {
			if !ValidSuite(v) {
				return nil, errs.E(errs.Invalid, errs.CodeDebInvalidCoordinate,
					"The distribution or component "+quote(v)+" is outside the grammar ^[a-z0-9][a-z0-9._+-]{0,63}$.")
			}
		}
		if c := (rows.Coordinate{Suite: p[0], Component: p[1]}); !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, nil
}
