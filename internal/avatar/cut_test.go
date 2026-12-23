package avatar

import (
	"encoding/json"
	"image"
	"math"
	"os"
	"slices"
	"testing"
)

// TestR_API_055_TheCutIsTheOneTheBrowserShows runs the cases both implementations of the formula share: testdata/cut-cases.json is read
// here and by the web's test, so the square a person sees in the crop dialog is the square the server stores.
func TestR_API_055_TheCutIsTheOneTheBrowserShows(t *testing.T) {
	raw, err := os.ReadFile("testdata/cut-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []struct {
			Name          string
			Width, Height int
			Zoom, X, Y    float64
			Square        struct{ Left, Top, Side int }
			Cut           Cut
		}
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) == 0 {
		t.Fatal("the file holds no case")
	}
	for _, c := range file.Cases {
		t.Run(c.Name, func(t *testing.T) {
			want := image.Rect(c.Square.Left, c.Square.Top, c.Square.Left+c.Square.Side, c.Square.Top+c.Square.Side)
			square, made := Cut{Zoom: c.Zoom, X: c.X, Y: c.Y}.Place(c.Width, c.Height)
			if square != want || made != c.Cut {
				t.Errorf("the square is %v with the cut %v, want %v with %v", square, made, want, c.Cut)
			}
			if again, same := made.Place(c.Width, c.Height); again != want || same != made {
				t.Errorf("the stored cut gives %v with the cut %v, not the same square again", again, same)
			}
		})
	}
}

func TestR_API_055_ACutOutsideItsRangeIsNamed(t *testing.T) {
	nan := math.NaN()
	for _, c := range []struct {
		cut  Cut
		want []string
	}{
		{CentreCut(), nil},
		{Cut{Zoom: MaxZoom, X: 0, Y: 1}, nil},
		{Cut{Zoom: 0.99, X: 0.5, Y: 0.5}, []string{"zoom"}},
		{Cut{Zoom: 8.01, X: -0.01, Y: 1.01}, []string{"zoom", "x", "y"}},
		{Cut{Zoom: nan, X: nan, Y: nan}, []string{"zoom", "x", "y"}},
		{Cut{Zoom: math.Inf(1), X: 0.5, Y: math.Inf(-1)}, []string{"zoom", "y"}},
	} {
		if got := c.cut.Refused(); !slices.Equal(got, c.want) {
			t.Errorf("%v: refused %v, want %v", c.cut, got, c.want)
		}
	}
}
